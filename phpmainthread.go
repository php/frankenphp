package frankenphp

// #cgo nocallback frankenphp_new_main_thread
// #cgo noescape frankenphp_new_main_thread
// #include "frankenphp.h"
// #include <php_variables.h>
import "C"
import (
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dunglas/frankenphp/internal/memory"
	"github.com/dunglas/frankenphp/internal/phpheaders"
	"github.com/dunglas/frankenphp/internal/state"
)

// represents the main PHP thread
// the thread needs to keep running as long as all other threads are running
type phpMainThread struct {
	state *state.ThreadState
	done  chan struct{}
	// closed later in the shutdown than done, when the background workers are
	// drained in turn: no thread picks a task up anymore
	backgroundDone chan struct{}
	numThreads     int
	maxThreads     int
	phpIni         map[string]string
	isRebooting    atomic.Bool
}

var (
	phpThreads    []*phpThread
	mainThread    *phpMainThread
	commonHeaders map[string]*C.zend_string

	// timeouts to wait for threads to yield before arming force-kill
	shutDownGracePeriod = 30 * time.Second
	rebootGracePeriod   = 6 * time.Second
)

// phpThreadsMu keeps DebugState and Thread from reading phpThreads and the C thread metrics while Init and Shutdown replace or free them
var phpThreadsMu sync.RWMutex

// initPHPThreads starts the main PHP thread,
// a fixed number of inactive PHP threads
// and reserves a fixed number of possible PHP threads
func initPHPThreads(numThreads int, numMaxThreads int, phpIni map[string]string) (*phpMainThread, error) {
	mainThread = &phpMainThread{
		state:          state.NewThreadState(),
		done:           make(chan struct{}),
		backgroundDone: make(chan struct{}),
		numThreads:     numThreads,
		maxThreads:     numMaxThreads,
		phpIni:         phpIni,
	}

	// initialize the first thread
	// this needs to happen before starting the main thread
	// since some extensions access environment variables on startup
	// the threadIndex on the main thread defaults to 0 -> phpThreads[0].Pin(...)
	initialThread := newPHPThread(0)
	phpThreadsMu.Lock()
	phpThreads = []*phpThread{initialThread}
	phpThreadsMu.Unlock()

	if err := mainThread.start(); err != nil {
		return nil, err
	}

	// initialize all other threads
	threads := make([]*phpThread, mainThread.maxThreads)
	threads[0] = initialThread
	for i := 1; i < mainThread.maxThreads; i++ {
		threads[i] = newPHPThread(i)
	}

	phpThreadsMu.Lock()
	// Must follow start(): maxThreads is only final once
	// setAutomaticMaxThreads runs on the main PHP thread (before Ready).
	C.frankenphp_init_thread_metrics(C.int(mainThread.maxThreads))
	phpThreads = threads
	phpThreadsMu.Unlock()

	// a thread only watches its mailbox before sleeping where another core can
	// run what it waits for
	C.frankenphp_init_mailboxes(C.int(mainThread.maxThreads), C.bool(runtime.NumCPU() > 1))

	// start the underlying C threads
	var ready sync.WaitGroup

	bootErrors := make([]error, numThreads)
	for i := range numThreads {
		ready.Go(func() { bootErrors[i] = phpThreads[i].boot() })
	}

	ready.Wait()

	if err := errors.Join(bootErrors...); err != nil {
		return nil, err
	}

	return mainThread, nil
}

func drainPHPThreads() {
	// disallow any scaling or restarting threads while draining
	scalingMu.Lock()
	defer scalingMu.Unlock()

	if mainThread == nil || !mainThread.state.Is(state.Ready) {
		return // mainThread was never initialized
	}

	mainThread.state.Set(state.ShuttingDown)
	close(mainThread.done)

	// the background workers go last: the requests still running may wait for
	// them, or send them tasks
	var requests, background sync.WaitGroup
	var backgroundThreads []*phpThread
	for _, thread := range phpThreads {
		if thread.isBackgroundWorker() {
			backgroundThreads = append(backgroundThreads, thread)
		} else {
			requests.Go(thread.shutdown)
		}
	}
	requestsDone := make(chan struct{})
	go func() {
		requests.Wait()
		close(requestsDone)
	}()
	waitForLastTasks(requestsDone)

	close(mainThread.backgroundDone)
	for _, thread := range backgroundThreads {
		background.Go(thread.shutdown)
	}
	background.Wait()
	<-requestsDone

	// no PHP thread can send a task or read the vars anymore, and the engine is
	// still up
	waitForTaskWatchers()
	freeWorkerVars()
	mainThread.state.Set(state.Done)
	mainThread.state.WaitFor(state.Reserved)
	phpThreadsMu.Lock()
	C.frankenphp_destroy_thread_metrics()
	C.frankenphp_destroy_mailboxes()
	phpThreads = nil
	phpThreadsMu.Unlock()
}

func (mainThread *phpMainThread) start() error {
	if C.frankenphp_new_main_thread(C.int(mainThread.numThreads)) != 0 {
		return ErrMainThreadCreation
	}

	mainThread.state.WaitFor(state.Ready)

	// cache common request headers as zend_strings (HTTP_ACCEPT, HTTP_USER_AGENT, etc.)
	if commonHeaders == nil {
		commonHeaders = make(map[string]*C.zend_string, len(phpheaders.CommonRequestHeaders))
		for key, phpKey := range phpheaders.CommonRequestHeaders {
			commonHeaders[key] = newPersistentZendString(phpKey)
		}
	}

	return nil
}

// rebootAllThreads reboots all underlying C threads, but keeps the go side alive
func (mainThread *phpMainThread) rebootAllThreads() bool {
	if !mainThread.isRebooting.CompareAndSwap(false, true) {
		// if already rebooting, ignore the call
		return false
	}

	defer mainThread.isRebooting.Store(false)

	// allow no scaling or shutdown while rebooting
	scalingMu.Lock()
	defer scalingMu.Unlock()

	if !mainThread.state.Is(state.Ready) {
		// mainThread has shut down in the meantime, no need to reboot
		return false
	}

	rebootStart := time.Now()
	rebootWg := sync.WaitGroup{}
	rebootingThreads := []*phpThread{}

	globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "rebooting all PHP threads")

	for _, thread := range phpThreads {
		if thread.forceReboot() {
			rebootingThreads = append(rebootingThreads, thread)
		}
	}

	for _, thread := range rebootingThreads {
		rebootWg.Go(func() {
			thread.drain()
			if thread.state.WaitForStateWithTimeout(rebootGracePeriod, state.YieldingForReboot) {
				return
			}

			// thread has not shut down in time, force kill the thread on the PHP side
			globalLogger.LogAttrs(
				globalCtx,
				slog.LevelWarn,
				"force-killing thread on reboot timeout",
				slog.String("name", thread.name()),
				slog.String("state", thread.state.Name()),
				slog.String("timeout", rebootGracePeriod.String()),
			)
			thread.sendKillSignal()
			// This wait is intentionally unbounded. force_kill_thread only
			// interrupts the Zend VM at the next opcode boundary or wakes a
			// real blocking syscall via EINTR (see frankenphp_force_kill_thread);
			// a thread parked in a blocking Go/cgo call (e.g. go_ub_write to a
			// stalled client) can't be reached by either and may never yield.
			// It's tempting to bound this wait and give up on the thread
			// instead of blocking the whole reboot forever, but that's unsafe:
			// php_main() in frankenphp.c runs this same teardown on every
			// reboot, not just final shutdown, and calls tsrm_shutdown() as
			// soon as mainThread.state becomes Rebooting. tsrm_shutdown()
			// requires every PHP thread to have already exited - giving up on
			// one while its OS thread is still alive and registered in TSRM
			// tears down global engine state out from under a thread that's
			// still using it, a use-after-free confirmed by CI when this was
			// tried (see the discussion on php/frankenphp#2573). The safe
			// mitigations are reducing how often a thread ever gets stuck like
			// this in the first place (see WithResponseWriteTimeout and the
			// opcache_reset throttle), not recovering from it after the fact.
			thread.state.WaitFor(state.YieldingForReboot)
		})
	}

	rebootWg.Wait()

	mainThread.state.Set(state.Rebooting)
	mainThread.state.WaitFor(state.YieldingForReboot)
	if !retryThreadCreation(func() bool { return C.frankenphp_new_main_thread(C.int(mainThread.numThreads)) == 0 }) {
		panic("unable to recreate main thread after reboot")
	}
	mainThread.state.WaitFor(state.Ready)

	for _, thread := range rebootingThreads {
		thread.drainChan = make(chan struct{})
		if thread.state.CompareAndSwap(state.YieldingForReboot, state.RebootReady) {
			// wait for any of the stable states
			thread.state.WaitFor(state.Ready, state.Inactive, state.Reserved)
		} else {
			panic("unexpected state on reboot: " + thread.state.Name() + " for thread " + thread.name())
		}
	}

	globalLogger.LogAttrs(
		globalCtx,
		slog.LevelInfo,
		"thread reboot finished",
		slog.String("duration", time.Since(rebootStart).String()),
		slog.Int("num_threads", len(rebootingThreads)),
	)

	return true
}

func getInactivePHPThread() *phpThread {
	thread, _ := inactivePHPThread()

	return thread
}

func inactivePHPThread() (*phpThread, error) {
	for _, thread := range phpThreads {
		if thread.state.Is(state.Inactive) {
			return thread, nil
		}
	}

	for _, thread := range phpThreads {
		if thread.state.CompareAndSwap(state.Reserved, state.BootRequested) {
			if err := thread.boot(); err != nil {
				return nil, err
			}

			return thread, nil
		}
	}

	return nil, ErrMaxThreadsReached
}

//export go_frankenphp_main_thread_is_ready
func go_frankenphp_main_thread_is_ready() {
	mainThread.setAutomaticMaxThreads()
	if mainThread.maxThreads < mainThread.numThreads {
		mainThread.maxThreads = mainThread.numThreads
	}

	mainThread.state.Set(state.Ready)
	mainThread.state.WaitFor(state.Done, state.Rebooting)
}

// max_threads = auto
// setAutomaticMaxThreads divides the available memory by the memory_limit of php.ini, or doubles num_threads if either is unknown
func (mainThread *phpMainThread) setAutomaticMaxThreads() {
	if mainThread.maxThreads >= 0 {
		return
	}
	perThreadMemoryLimit := int64(C.frankenphp_get_current_memory_limit())
	availableMemory := memory.Available()
	if perThreadMemoryLimit <= 0 || availableMemory == 0 {
		mainThread.maxThreads = mainThread.numThreads * 2
		return
	}
	mainThread.maxThreads = max(int(availableMemory/uint64(perThreadMemoryLimit)), mainThread.numThreads)

	if globalLogger.Enabled(globalCtx, slog.LevelDebug) {
		globalLogger.LogAttrs(globalCtx, slog.LevelDebug, "Automatic thread limit", slog.Int("perThreadMemoryLimitMB", int(perThreadMemoryLimit/1024/1024)), slog.Int("availableMemoryMB", int(availableMemory/1024/1024)), slog.Int("maxThreads", mainThread.maxThreads))
	}
}

//export go_frankenphp_shutdown_main_thread
func go_frankenphp_shutdown_main_thread() {
	if mainThread.state.CompareAndSwap(state.Rebooting, state.YieldingForReboot) {
		return
	}
	mainThread.state.Set(state.Reserved)
}

//export go_is_hot_reload_enabled
func go_is_hot_reload_enabled() C.bool {
	return C.bool(hotReloadEnabled)
}

//export go_get_custom_php_ini
func go_get_custom_php_ini(disableTimeouts C.bool) *C.char {
	if mainThread.phpIni == nil {
		mainThread.phpIni = make(map[string]string)
	}

	// Timeouts are currently fundamentally broken
	// with ZTS except on Linux and FreeBSD: https://bugs.php.net/bug.php?id=79464
	// Disable timeouts if ZEND_MAX_EXECUTION_TIMERS is not supported
	if disableTimeouts {
		mainThread.phpIni["max_execution_time"] = "0"
		mainThread.phpIni["max_input_time"] = "-1"
	}

	// Pass the php.ini overrides to PHP before startup
	// TODO: if needed this would also be possible on a per-thread basis
	var overrides strings.Builder

	// 32 is an over-estimate for php.ini settings
	overrides.Grow(len(mainThread.phpIni) * 32)
	for k, v := range mainThread.phpIni {
		overrides.WriteString(k)
		overrides.WriteByte('=')
		overrides.WriteString(v)
		overrides.WriteByte('\n')
	}

	return C.CString(overrides.String())
}
