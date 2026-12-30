package frankenphp

// #include "frankenphp.h"
import "C"
import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dunglas/frankenphp/internal/fastabs"
	"github.com/dunglas/frankenphp/internal/state"
)

// represents a worker script and can have many threads assigned to it
type worker struct {
	mercureContext

	name                   string
	fileName               string
	declaredFileName       string
	matchRequest           func(*http.Request) bool
	num                    int
	maxThreads             int
	requestOptions         []RequestOption
	requestChan            chan *frankenPHPContext
	threads                threadPool
	maxConsecutiveFailures int
	bootTimeout            time.Duration
	// Init() gave up waiting for the ready point: the run is drained and must not start again
	bootTimedOut     atomic.Bool
	onThreadReady    func(int)
	onThreadShutdown func(int)
	queuedRequests   atomic.Int32
	server           *Server
	// closed by the shutdown: no thread is left to take a request
	stopped            chan struct{}
	isBackgroundWorker bool
}

var (
	workers          []*worker
	workersByName    map[string]*worker
	watcherIsEnabled bool
	startupFailChan  chan error
	// the only window where a boot failure reaches startupFailChan: past it, the handlers log and keep restarting
	startupPhase atomic.Bool
	// accepting a boot failure and ending the startup phase exclude each other,
	// see reportStartupFailure()
	startupFailMu sync.Mutex
	// closed by the first boot failure of the startup, so the boots still in
	// progress end too, see waitForBoot()
	startupFailed     chan struct{}
	startupFailedOnce *sync.Once
)

// defaultWorkerBootTimeout is how long a background worker may take to reach
// BackgroundWorker::ready() before Init() fails, on every build: it matches
// the default of max_execution_time, which also bounds the bootstrap where
// Zend max execution timers enforce it, and still holds where they don't, or
// with max_execution_time 0
const defaultWorkerBootTimeout = 30 * time.Second

func initWorkers(opts []workerOpt, fallback *Server) error {
	if len(opts) == 0 {
		return nil
	}

	var (
		workersReady        sync.WaitGroup
		totalThreadsToStart int
	)

	workers = make([]*worker, 0, len(opts))
	workersByName = make(map[string]*worker, len(opts))

	for _, o := range opts {
		w, err := newWorker(o, fallback)
		if err != nil {
			return err
		}

		totalThreadsToStart += w.num
		workers = append(workers, w)
		workersByName[w.name] = w
		if w.isBackgroundWorker {
			// background workers never serve requests, so they are not matched at all
			continue
		}

		s := w.server
		if w.matchRequest != nil {
			s.workersWithRequestMatcher = append(s.workersWithRequestMatcher, w)
		} else {
			// Match both resolved paths and document roots that keep symlinks.
			s.registerWorkerPath(w.fileName, w)
			s.registerWorkerPath(w.declaredFileName, w)
		}
	}

	startupFailChan = make(chan error, totalThreadsToStart)
	startupFailed, startupFailedOnce = make(chan struct{}), &sync.Once{}
	startupPhase.Store(true)

	for _, w := range workers {
		for range w.num {
			thread := getInactivePHPThread()
			if w.isBackgroundWorker {
				convertToBackgroundWorkerThread(thread, w, false)
			} else {
				convertToWorkerThread(thread, w)
			}

			workersReady.Go(func() { waitForBoot(thread, w) })
		}
	}

	workersReady.Wait()
	startupFailMu.Lock()
	startupPhase.Store(false)
	startupFailMu.Unlock()

	select {
	case err := <-startupFailChan:
		// at least 1 worker has failed, return an error
		return fmt.Errorf("failed to initialize workers: %w", err)
	default:
		// all workers started successfully
	}

	return nil
}

// reportStartupFailure hands a boot failure to initWorkers() while it waits,
// so Init() fails, and reports whether it did: past the startup phase the
// handler logs it and keeps restarting. It never blocks.
func reportStartupFailure(err error) bool {
	startupFailMu.Lock()
	defer startupFailMu.Unlock()
	if !startupPhase.Load() {
		return false
	}

	select {
	case startupFailChan <- err:
	default:
	}
	startupFailedOnce.Do(func() { close(startupFailed) })

	return true
}

// startupHasFailed reports whether a boot failure already failed the start in
// progress: Init() then only waits for the threads still booting to stop, so
// their runs are not retried, whatever their worker's cap on failures says
func startupHasFailed() bool {
	if !startupPhase.Load() {
		return false
	}

	select {
	case <-startupFailed:
		return true
	default:
		return false
	}
}

// waitForBoot waits for a thread of a worker to reach its ready point. The boot
// ends without it once its boot timeout passes, which only background workers
// have and which fails the start, or once another boot failed the start: the
// thread is then stopped, so no run starts after this one. It ends at once when
// a background worker waits on its handle, at frankenphp_handle_request() in an
// HTTP worker, and through the force-kill otherwise. Init() returns the first
// failure only once these threads are gone: TSRM can't be torn down under them
func waitForBoot(thread *phpThread, w *worker) {
	booted := make(chan struct{})
	go func() {
		thread.state.WaitFor(state.Ready, state.ShuttingDown, state.Done)
		close(booted)
	}()

	var timeout <-chan time.Time
	if w.bootTimeout > 0 {
		timer := time.NewTimer(w.bootTimeout)
		defer timer.Stop()
		timeout = timer.C
	}

	timedOut := false
	select {
	case <-booted:
		return
	case <-startupFailed:
	case <-timeout:
		timedOut = true
	}

	if !thread.state.CompareAndSwap(state.TransitionComplete, state.ShuttingDown) {
		return
	}
	if timedOut {
		w.bootTimedOut.Store(true)
		reportStartupFailure(fmt.Errorf("background worker %q did not call BackgroundWorker::ready() within %s", w.name, w.bootTimeout))
	}
	// drained once: neither a handler change nor the shutdown drains a thread
	// that is stopping already
	thread.drain()
	// one may not be enough: PHP forgets a kill whenever it sets or unsets its
	// time limit, as set_time_limit() and frankenphp_handle_request() do
	for !thread.state.WaitForStateWithTimeout(bootTimeoutKillDelay, state.Done) {
		thread.sendKillSignal()
	}
}

// resolveWorkerFile turns a declared filename into the path a worker runs,
// and names the worker after it when the declaration left the name out.
//
// Order is important!
// This order ensures that FrankenPHP started from inside a symlinked directory will properly resolve any paths.
// If it is started from outside a symlinked directory, it is resolved to the same path that we use in the Caddy module.
func resolveWorkerFile(o workerOpt) (workerOpt, error) {
	declaredFileName, err := fastabs.FastAbs(filepath.FromSlash(o.fileName))
	if err != nil {
		return o, fmt.Errorf("worker filename is invalid %q: %w", o.fileName, err)
	}

	absFileName, err := filepath.EvalSymlinks(filepath.FromSlash(o.fileName))
	if err != nil {
		return o, fmt.Errorf("worker filename is invalid %q: %w", o.fileName, err)
	}

	absFileName, err = fastabs.FastAbs(absFileName)
	if err != nil {
		return o, fmt.Errorf("worker filename is invalid %q: %w", o.fileName, err)
	}

	if _, err := os.Stat(absFileName); err != nil {
		return o, fmt.Errorf("worker file not found %q: %w", absFileName, err)
	}

	o.declaredFileName = declaredFileName
	o.fileName = absFileName
	if o.name == "" {
		o.name = absFileName
	}

	return o, nil
}

// checkWorkerDeclaration holds the rules a set of workers must follow, so
// Validate() and newWorker() answer the same way.
func checkWorkerDeclaration(o workerOpt, nameTaken, pathTaken bool) error {
	if o.isBackgroundWorker {
		// never matched against requests, so several may share a script
		if o.matchRequest != nil {
			return fmt.Errorf("background worker %q cannot match requests", o.name)
		}
		if o.maxThreads > 0 {
			return fmt.Errorf("background worker %q cannot set max_threads, it does not autoscale", o.name)
		}
		// Workers.SendRequest() and SendMessage() dispatch on requestChan,
		// which no background thread reads
		if o.extensionWorkers != nil {
			return fmt.Errorf("background worker %q cannot be an extension worker, those handle requests", o.name)
		}
	} else if o.bootTimeoutIsSet {
		// the ready point of an HTTP worker is its first request, which no
		// timeout bounds
		return fmt.Errorf("worker %q sets a boot timeout, only background workers have one", o.name)
	} else if o.server == nil {
		if pathTaken {
			return fmt.Errorf("two global workers cannot have the same filename: %q", o.fileName)
		}

		// no server means no set of requests to match against, the matcher would never run
		if o.matchRequest != nil {
			return fmt.Errorf("worker %q has a request matcher but no server scope, use WithWorkerServerScope()", o.name)
		}
	} else if o.matchRequest == nil && pathTaken {
		// a matcher tells the workers of a server sharing a file apart
		return fmt.Errorf("two workers in a server cannot have the same filename: %q", o.fileName)
	}

	if nameTaken {
		return fmt.Errorf("two workers cannot have the same name: %q", o.name)
	}

	return nil
}

func newWorker(o workerOpt, fallback *Server) (*worker, error) {
	o, err := resolveWorkerFile(o)
	if err != nil {
		return nil, err
	}

	server := cmp.Or(o.server, fallback)
	if err := checkWorkerDeclaration(o, workersByName[o.name] != nil, server.workersByPath[o.fileName] != nil); err != nil {
		return nil, err
	}

	// env should always contain FRANKENPHP_WORKER and the parent php_server env
	if o.env == nil {
		o.env = make(PreparedEnv, 1)
	}

	// Worker settings take precedence over the server environment.
	for k, v := range server.env {
		if _, exists := o.env[k]; !exists {
			o.env[k] = v
		}
	}

	// FrankenPHP alone sets the variables that tell a worker what it is: a
	// script serving both roles tests which of the two flags is set, and
	// Symfony Runtime calls frankenphp_handle_request() where it finds
	// FRANKENPHP_WORKER
	deleteReservedEnv(o.env)
	if o.isBackgroundWorker {
		o.env["FRANKENPHP_WORKER_BACKGROUND\x00"] = "1"
	} else {
		o.env["FRANKENPHP_WORKER\x00"] = "1"
	}
	o.env["FRANKENPHP_WORKER_NAME\x00"] = o.name

	// a background worker that never reaches its ready point would keep Init()
	// waiting for ever, see initWorkers()
	// none for an HTTP worker, whose start waits for as long as its bootstrap
	// takes
	bootTimeout := time.Duration(0)
	if o.bootTimeoutIsSet {
		bootTimeout = o.bootTimeout
	} else if o.isBackgroundWorker {
		bootTimeout = defaultWorkerBootTimeout
	}

	w := &worker{
		name:                   o.name,
		fileName:               o.fileName,
		declaredFileName:       o.declaredFileName,
		matchRequest:           o.matchRequest,
		requestOptions:         o.requestOptions,
		num:                    o.num,
		maxThreads:             o.maxThreads,
		requestChan:            make(chan *frankenPHPContext),
		stopped:                make(chan struct{}),
		maxConsecutiveFailures: o.maxConsecutiveFailures,
		bootTimeout:            bootTimeout,
		onThreadReady:          o.onThreadReady,
		onThreadShutdown:       o.onThreadShutdown,
		server:                 server,
		isBackgroundWorker:     o.isBackgroundWorker,
	}

	w.threads.reset(o.num)
	w.configureMercure(&o)

	w.requestOptions = append(
		w.requestOptions,
		WithRequestDocumentRoot(filepath.Dir(o.fileName), false),
		withWorkerEnv(o.env),
	)

	if o.extensionWorkers != nil {
		o.extensionWorkers.internalWorker.Store(w)
	}

	return w, nil
}

// restartWorkers is set when a watched file changed since the threads booted.
var restartWorkers atomic.Bool

// RestartWorkers attempts to restart all workers gracefully.
// All workers must be restarted at the same time to prevent issues with
// opcache resetting. Blocks until every worker thread has yielded;
// force-kill is armed after a grace period to wake threads parked in
// blocking syscalls so a stuck sleep doesn't make this hang for the
// full duration of the syscall.
// It reports whether the threads were rebooted: it skips the restart while
// FrankenPHP isn't running, Init() or Shutdown() runs, or another restart is
// in progress.
func RestartWorkers() bool {
	// never wait for the lock: Shutdown() holds it while it waits for the
	// watcher, whose callback may be the caller
	if !startupMu.TryLock() {
		return false
	}

	restarted := rebootThreads()
	unlockStartup()

	return restarted
}

// rebootThreads must be called with startupMu held.
func rebootThreads() bool {
	// the reboot loads every file changed so far
	restartWorkers.Store(false)

	return mainThread != nil && mainThread.rebootAllThreads()
}

// unlockStartup releases startupMu, then runs the file watcher restart
// skipped while it was held.
func unlockStartup() {
	startupMu.Unlock()

	for restartWorkers.Load() && startupMu.TryLock() {
		rebootThreads()
		startupMu.Unlock()
	}
}

func (worker *worker) countThreads() int {
	return len(worker.threads.channels())
}

// check if max_threads has been reached
func (worker *worker) isAtThreadLimit() bool {
	if worker.maxThreads <= 0 {
		return false
	}

	return worker.countThreads() >= worker.maxThreads
}

func (worker *worker) isStopped() bool {
	select {
	case <-worker.stopped:
		return true
	default:
		return false
	}
}

func (worker *worker) handleRequest(fc *frankenPHPContext) error {
	metrics.StartWorkerRequest(worker.name)

	runtime.Gosched()

	if worker.queuedRequests.Load() == 0 && worker.threads.tryDispatch(fc) {
		<-fc.done
		metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

		return nil
	}

	// if no thread was available, mark the request as queued and apply the scaling strategy
	worker.queuedRequests.Add(1)
	metrics.QueuedWorkerRequest(worker.name)

	for {
		workerScaleChan := scaleChan
		if worker.isAtThreadLimit() {
			workerScaleChan = nil // max_threads for this worker reached, do not attempt scaling
		}

		select {
		case worker.requestChan <- fc:
			worker.queuedRequests.Add(-1)
			metrics.DequeuedWorkerRequest(worker.name)
			<-fc.done
			metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

			return nil
		case workerScaleChan <- fc:
			// the request has triggered scaling, continue to wait for a thread
		case <-worker.stopped:
			worker.queuedRequests.Add(-1)
			metrics.DequeuedWorkerRequest(worker.name)
			metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

			return ErrNotRunning
		case <-fc.ctx.Done():
			worker.queuedRequests.Add(-1)
			metrics.DequeuedWorkerRequest(worker.name)
			metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

			return nil
		case <-timeoutChan(time.Duration(maxWaitTime.Load())):
			// the request has timed out stalling
			worker.queuedRequests.Add(-1)
			metrics.DequeuedWorkerRequest(worker.name)
			metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

			fc.reject(ErrMaxWaitTimeExceeded)

			return ErrMaxWaitTimeExceeded
		}
	}
}

// the variables FrankenPHP sets to tell a worker what it is, as prepared env
// keys: no env given by the configuration or the process may set them
var reservedEnv = [...]string{"FRANKENPHP_WORKER\x00", "FRANKENPHP_WORKER_BACKGROUND\x00", "FRANKENPHP_WORKER_NAME\x00"}

// deleteReservedEnv removes the reserved variables from a prepared env
func deleteReservedEnv(env PreparedEnv) {
	for _, k := range reservedEnv {
		delete(env, k)
	}
}

// withWorkerEnv sets the env of a worker's script, reserved variables
// included, where WithRequestPreparedEnv() drops them
func withWorkerEnv(env PreparedEnv) RequestOption {
	env = ensurePreparedEnv(env)

	return func(o *frankenPHPContext) error {
		o.env = env

		return nil
	}
}
