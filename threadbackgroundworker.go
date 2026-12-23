package frankenphp

// /* closesocket() lives in ws2_32: the PHP dll links it, a cgo build does not by itself */
// #cgo windows LDFLAGS: -lws2_32
// #include "frankenphp.h"
import "C"
import (
	"fmt"
	"log/slog"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/dunglas/frankenphp/internal/state"
)

// backgroundWorkerThread is the threadHandler of background worker scripts:
// boot the script, re-run it when it exits, restart it with a quadratic
// backoff when it crashes. The script declares itself ready with
// BackgroundWorker::ready(), and the drain makes isRunning() and wait()
// return false, so it exits on shutdown, reboot or handler transition; the
// worker also becomes readable for each task sent to it, see SentTask.
type backgroundWorkerThread struct {
	workerLifecycle

	// context of the current run, a background worker serves no request
	context      *frankenPHPContext
	failureCount int // number of consecutive failed runs

	// consecutive runs past the ready point that crashed or ended too
	// fast, pacing the restarts; a clean exit after minHealthyRun resets it
	crashCount   int
	runStartedAt time.Time

	// true until the run calls BackgroundWorker::ready(), the background
	// analog of an HTTP worker reaching frankenphp_handle_request()
	isBootingScript bool
	// the thread was given back after a failed reboot: nothing waits for its
	// ready point, see setupScript()
	restored  bool
	bootTimer *time.Timer
	// the vars namespaces this run published, all of them due by ready()
	publishedVars map[string]bool

	// tasks picked up and not closed yet: the thread is busy rather than
	// waiting on the threads endpoint meanwhile. Only touched on the PHP
	// thread, pickup and close both happen there
	openTasks int

	// the Go side's end of this thread's stop socket pair, the script holding
	// the other end; one per thread so pool workers drain independently. Wide
	// enough for a Windows SOCKET, -1 when not held. Guarded by
	// worker.tasks.mu, senders write their wake-up line to it
	stopSock int64

	// set when no task is queued, by ready() and a receive() returning null as
	// the script is about to wait on its handle: senders wake one parked thread
	// per task. onMailbox says the thread waits in BackgroundWorker::wait()
	// instead, on its mailbox, where the wake-up then goes. takesTasks says the
	// run reached its ready point: no wake-up goes to a thread before it.
	// Guarded by worker.tasks.mu
	parked, onMailbox, takesTasks bool

	// senders waking the thread outside of worker.tasks.mu, on stopSock or on
	// its mailbox, so the socket is only closed, and the mailboxes freed, once
	// they are done: holding the mutex across that syscall would park every
	// contending thread, and a thread inside a cgo callback parks at the price
	// of a scheduler hand-off
	signaling atomic.Int32
}

// backgroundBootWarnDelay is how long a run may go without calling
// BackgroundWorker::ready() before a warning: until then the worker is not ready,
// and Init() waits for that point unless a boot timeout bounds the wait
const backgroundBootWarnDelay = 10 * time.Second

// bootTimeoutKillDelay is how long a run past its boot timeout, or booting when
// the start failed, gets to end before the force-kill, then between two of them:
// a script waiting on its handle ends at once, one stuck in a blocking call never
// would
const bootTimeoutKillDelay = time.Second

func convertToBackgroundWorkerThread(thread *phpThread, worker *worker, restored bool) {
	handler := &backgroundWorkerThread{
		workerLifecycle: newWorkerLifecycle(thread, worker),
		stopSock:        -1,
		restored:        restored,
	}
	thread.setHandler(handler, &worker.threads)
}

// addBackgroundWorkerThread brings a pool back to size after a failed reboot,
// without waiting for its ready point: a slow boot would hold scalingMu
func addBackgroundWorkerThread(worker *worker) (*phpThread, error) {
	thread, err := inactivePHPThread()
	if err != nil {
		return nil, err
	}
	convertToBackgroundWorkerThread(thread, worker, true)

	return thread, nil
}

// named after the worker rather than the script, which several workers may share
func (handler *backgroundWorkerThread) name() string {
	return "Background Worker PHP Thread - " + handler.worker.name
}

func (handler *backgroundWorkerThread) frankenPHPContext() *frankenPHPContext {
	return handler.context
}

// drain closes the Go side's end of the stop socket pair, so a script parked
// on the other end wakes up with EOF. Called right before drainChan is closed
// on shutdown and reboot, and on the other exit paths to release the socket.
func (handler *backgroundWorkerThread) drain() {
	// held until the socket is closed: once wait() or isRunning(), which take it,
	// tell the script about the drain, its handle is readable too
	q := &handler.worker.tasks
	q.mu.Lock()
	s := handler.stopSock
	handler.stopSock = -1
	handler.parked, handler.onMailbox = false, false
	// senders that claimed the thread before it was withdrawn finish waking it
	// first, which takes no lock: its socket is closed next, and the mailboxes
	// go with the last thread drained
	for handler.signaling.Load() > 0 {
		runtime.Gosched()
	}
	if s >= 0 {
		C.frankenphp_worker_close_stop_sock(C.intptr_t(s))
	}
	q.mu.Unlock()

	// a thread asleep in wait() learns the drain there
	C.frankenphp_mailbox_wake(C.uintptr_t(handler.thread.threadIndex))
}

func (handler *backgroundWorkerThread) beforeScriptExecution() string {
	return handler.workerLifecycle.beforeScriptExecution(handler.startScript)
}

// startScript keeps trying to start the script: unlike an HTTP worker, whose
// setup cannot fail, a background worker needs a socket pair per run
func (handler *backgroundWorkerThread) startScript() string {
	for {
		err := handler.setupScript()
		if err == nil {
			return handler.worker.fileName
		}

		if globalLogger.Enabled(globalCtx, slog.LevelError) {
			globalLogger.LogAttrs(globalCtx, slog.LevelError, "failed to start background worker", slog.String("worker", handler.worker.name), slog.Int("thread", handler.thread.threadIndex), slog.Any("error", err))
		}

		// fail fast during startup so Init() surfaces the error to the
		// operator; past startup, back off and retry like a crash
		if reportStartupFailure(err) {
			handler.thread.state.Set(state.ShuttingDown)

			return handler.beforeScriptExecution()
		}

		handler.backoff()
		if !handler.state.Is(state.Ready) && !handler.state.Is(state.TransitionComplete) {
			// drained during the backoff (shutdown, reboot, transition)
			return handler.beforeScriptExecution()
		}
	}
}

// setupScript marks the thread as a background worker on the C side and takes
// ownership of the Go side's end of its stop socket pair.
func (handler *backgroundWorkerThread) setupScript() error {
	// only Init() waits for the ready point: a thread given back after a failed
	// reboot is stable from its first run, or the next reboot and Shutdown(),
	// which wait for a stable state, would wait for good on a script that never
	// gets ready, or on a run that cannot even get its socket pair. Published
	// here, on the PHP thread, which saw the handoff complete
	if handler.restored {
		handler.state.CompareAndSwap(state.TransitionComplete, state.Ready)
	}

	s := int64(C.frankenphp_set_background_worker_and_get_stop_sock())
	if s < 0 {
		return fmt.Errorf("failed to create the stop socket pair of background worker %q", handler.worker.name)
	}
	// tasks queued meanwhile reach the new run when it parks, see
	// go_frankenphp_background_worker_park
	q := &handler.worker.tasks
	q.mu.Lock()
	handler.stopSock = s
	handler.parked, handler.onMailbox, handler.takesTasks = false, false, false
	q.mu.Unlock()

	switch handler.state.Get() {
	case state.ShuttingDown, state.Rebooting, state.ForceRebooting, state.TransitionRequested:
		// a concurrent drain may have run before the socket was published;
		// close it now so the script observes EOF immediately
		handler.drain()
	}

	fc, err := newWorkerDummyContext(handler.worker)
	if err != nil {
		handler.drain()
		return err
	}
	handler.thread.contextMu.Lock()
	handler.context = fc
	handler.thread.contextMu.Unlock()

	handler.isBootingScript = true
	handler.publishedVars = make(map[string]bool, len(handler.worker.varsNamespaces))
	handler.runStartedAt = time.Now()
	handler.openTasks = 0
	metrics.StartWorker(handler.worker.name)
	// the run's logger and context, not the globals: a shutdown finishing
	// meanwhile resets those, and Stop() does not wait for this callback
	logger, ctx, name, threadIndex := fc.logger, fc.ctx, handler.worker.name, handler.thread.threadIndex
	handler.bootTimer = time.AfterFunc(backgroundBootWarnDelay, func() {
		if logger.Enabled(ctx, slog.LevelWarn) {
			logger.LogAttrs(ctx, slog.LevelWarn, "background worker has not called BackgroundWorker::ready() yet, it is not ready", slog.String("worker", name), slog.Int("thread", threadIndex))
		}
	})

	if fc.logger.Enabled(fc.ctx, slog.LevelDebug) {
		fc.logger.LogAttrs(fc.ctx, slog.LevelDebug, "starting background worker", slog.String("worker", handler.worker.name), slog.Int("thread", handler.thread.threadIndex))
	}

	// the thread stays in TransitionComplete until the script calls
	// BackgroundWorker::ready(), see go_frankenphp_background_worker_ready

	return nil
}

func (handler *backgroundWorkerThread) afterScriptExecution(exitStatus int) {
	// FrankenPHP drained the run before it ended: a restart, the shutdown, a
	// boot timeout or a failed start
	q := &handler.worker.tasks
	q.mu.Lock()
	drained := handler.stopSock < 0
	q.mu.Unlock()
	// release the socket on every exit path so the next run gets a fresh
	// pair; drain() already took it when the exit was drain-triggered
	handler.drain()
	worker := handler.worker
	handler.thread.contextMu.Lock()
	handler.context = nil
	handler.thread.contextMu.Unlock()

	handler.stopBootTimer()
	handler.state.MarkAsWaiting(false)

	// exit past the ready point, cooperative or a crash: re-run the script
	// without counting toward max_consecutive_failures, that cap is about a
	// script that never boots. An HTTP worker is paced by traffic, a
	// background one reaches its ready point on its own, so pace it here
	if !handler.isBootingScript {
		if exitStatus == 0 {
			metrics.StopWorker(worker.name, StopReasonRestart)

			if globalLogger.Enabled(globalCtx, slog.LevelDebug) {
				globalLogger.LogAttrs(globalCtx, slog.LevelDebug, "restarting background worker", slog.String("worker", worker.name), slog.Int("thread", handler.thread.threadIndex))
			}
		} else {
			metrics.StopWorker(worker.name, StopReasonCrash)

			if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
				globalLogger.LogAttrs(globalCtx, slog.LevelWarn, "background worker crashed, restarting", slog.String("worker", worker.name), slog.Int("thread", handler.thread.threadIndex), slog.Int("exit_status", exitStatus), slog.Int("crashes", handler.crashCount))
			}
		}

		// a worker processing a batch and returning is not a worker spinning
		// on an immediate exit; a crash never resets the count, however long
		// the run lasted
		if exitStatus == 0 && time.Since(handler.runStartedAt) > minHealthyRun {
			handler.crashCount = 0
		}
		handler.wait(restartBackoff(handler.crashCount))
		handler.crashCount++

		return
	}

	// a bootstrap that leaves on the drain, as one that waits or retries does,
	// stops cleanly: neither a failure nor a restart. Its next run, if any,
	// comes from the state the drain set
	if drained && exitStatus == 0 {
		metrics.StopWorker(worker.name, StopReasonBootInterrupted)

		if globalLogger.Enabled(globalCtx, slog.LevelDebug) {
			globalLogger.LogAttrs(globalCtx, slog.LevelDebug, "background worker drained before it was ready", slog.String("worker", worker.name), slog.Int("thread", handler.thread.threadIndex))
		}

		return
	}

	// the script exited before calling BackgroundWorker::ready(), a clean exit
	// included; StopReasonBootFailure skips the ready-gauge decrement,
	// matching the ReadyWorker call that never happened
	metrics.StopWorker(worker.name, StopReasonBootFailure)

	// max_consecutive_failures only fails hard during startup, through
	// startupFailChan; past it a failing worker keeps restarting with a
	// louder log line rather than leave the server in a broken half-state.
	// A worker Init() gave up on stops here whatever the cap says, its
	// timeout already reported it, and so does any worker once the start
	// failed
	pastCap := worker.maxConsecutiveFailures >= 0 && handler.failureCount >= worker.maxConsecutiveFailures
	if worker.bootTimedOut.Load() || startupHasFailed() {
		handler.thread.state.Set(state.ShuttingDown)

		return
	}

	// no watcher check: the start is over before initWatchers() sets it, and
	// reportStartupFailure() only takes a failure while the start runs
	if pastCap {
		var err error
		if exitStatus == 0 {
			err = fmt.Errorf("background worker %s exits without calling BackgroundWorker::ready()", worker.fileName)
		} else {
			err = fmt.Errorf("too many consecutive failures: background worker %s keeps crashing", worker.fileName)
		}
		if reportStartupFailure(err) {
			handler.thread.state.Set(state.ShuttingDown)
			return
		}
	}

	logLevel := slog.LevelWarn
	logMsg := "background worker failed before calling BackgroundWorker::ready(), restarting"
	if exitStatus == 0 {
		logMsg = "background worker exited without calling BackgroundWorker::ready(), restarting"
	}
	if pastCap {
		logLevel = slog.LevelError
		logMsg = "background worker exceeded max_consecutive_failures, still restarting"
	}
	if globalLogger.Enabled(globalCtx, logLevel) {
		globalLogger.LogAttrs(globalCtx, logLevel, logMsg, slog.String("worker", worker.name), slog.Int("thread", handler.thread.threadIndex), slog.Int("failures", handler.failureCount), slog.Int("exit_status", exitStatus))
	}

	handler.backoff()
}

func (handler *backgroundWorkerThread) stopBootTimer() {
	if handler.bootTimer != nil {
		handler.bootTimer.Stop()
		handler.bootTimer = nil
	}
}

// go_frankenphp_worker_name hands BackgroundWorker::getName() the name of the
// calling worker, in C memory for the C side to copy and free; the C side
// refuses the other threads
//
//export go_frankenphp_worker_name
func go_frankenphp_worker_name(threadIndex C.uintptr_t) (*C.char, C.size_t) {
	name := phpThreads[threadIndex].handler.(*backgroundWorkerThread).worker.name

	return C.CString(name), C.size_t(len(name))
}

// go_frankenphp_background_worker_running answers BackgroundWorker::isRunning()
// and wait(): false once the thread is drained, which takes its socket; the C
// side refuses the other threads
//
//export go_frankenphp_background_worker_running
func go_frankenphp_background_worker_running(threadIndex C.uintptr_t) C.bool {
	handler := phpThreads[threadIndex].handler.(*backgroundWorkerThread)
	q := &handler.worker.tasks
	q.mu.Lock()
	defer q.mu.Unlock()

	return C.bool(handler.stopSock >= 0)
}

//export go_frankenphp_background_worker_ready
func go_frankenphp_background_worker_ready(threadIndex C.uintptr_t) *C.char {
	// called on the PHP thread by the first BackgroundWorker::ready() of a run;
	// that function throws on every other thread kind
	handler, ok := phpThreads[threadIndex].handler.(*backgroundWorkerThread)
	if !ok {
		panic("BackgroundWorker::ready() called on a thread that is not a background worker")
	}

	if handler.isBootingScript {
		// readers never wait for a snapshot past the ready point
		for _, ns := range handler.worker.varsNamespaces {
			if !handler.publishedVars[ns] {
				return C.CString("FrankenPHP\\BackgroundWorker::ready(): publish the vars namespace " + strconv.Quote(ns) + " with setVars() first")
			}
		}

		handler.isBootingScript = false
		// the boot succeeded, only consecutive boot failures count
		handler.failureCount = 0
		handler.stopBootTimer()
		handler.worker.markReady()
		metrics.ReadyWorker(handler.worker.name)
		// parked from now on as far as the threads state endpoint is concerned
		handler.state.MarkAsWaiting(true)

		// initWorkers() waits for this state, so a script that fails before
		// its ready point still fails Init()
		// a CAS, so a boot timeout that won the race keeps its ShuttingDown
		handler.state.CompareAndSwap(state.TransitionComplete, state.Ready)
	}

	return nil
}

// backoff waits before the next run of a crashed script, see restartBackoff
func (handler *backgroundWorkerThread) backoff() {
	handler.wait(restartBackoff(handler.failureCount))
	handler.failureCount++
}

// wait sleeps between two runs, cut short by a drain, which the next
// beforeScriptExecution() picks up from the state
func (handler *backgroundWorkerThread) wait(d time.Duration) {
	select {
	case <-handler.thread.drainChan:
	case <-time.After(d):
	}
}
