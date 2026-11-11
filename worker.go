package frankenphp

// #include "frankenphp.h"
import "C"
import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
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
	threads                []*phpThread
	threadMutex            sync.RWMutex
	maxConsecutiveFailures int
	bootTimeout            time.Duration
	// Init() gave up waiting for the ready point: the run is drained and must not start again
	bootTimedOut       atomic.Bool
	onThreadReady      func(int)
	onThreadShutdown   func(int)
	queuedRequests     atomic.Int32
	server             *Server
	stopped            atomic.Bool
	isBackgroundWorker bool
	// readyOnce is closed the first time a thread of a background worker
	// reaches its ready point; frankenphp_get_vars() readers wait on it
	readyOnce  chan struct{}
	readyClose sync.Once
	// the vars namespaces the worker publishes, in declaration order, and
	// the snapshot of each, see BackgroundWorker::setVars()
	varsNamespaces []string
	vars           map[string]*varsSlot
	// the task namespaces the worker receives, in declaration order
	taskNamespaces []string
	// tasks holds the tasks sent with SentTaskHandle until a thread
	// picks them up
	tasks taskQueue
}

// markReady records that the background worker reached its ready point once
func (worker *worker) markReady() {
	worker.readyClose.Do(func() { close(worker.readyOnce) })
}

var (
	workers             []*worker
	workersByName       map[string]*worker
	globalWorkersByPath map[string]*worker
	watcherIsEnabled    bool
	startupFailChan     chan error
	// the only window where a boot failure reaches startupFailChan: past it, the handlers log and keep restarting
	startupPhase atomic.Bool
	// accepting a boot failure and ending the startup phase exclude each other,
	// see reportStartupFailure()
	startupFailMu sync.Mutex
	// closed by the first boot failure of the startup, so the boots still in
	// progress end too, see waitForBackgroundBoot(), and the threads waiting on
	// the ready point of another worker give up, see waitVarsReady()
	startupFailed     chan struct{}
	startupFailedOnce *sync.Once
)

// defaultWorkerBootTimeout is how long a background worker may take to reach
// BackgroundWorker::ready() before Init() fails, on every build: it matches
// the default of max_execution_time, which also bounds the bootstrap where
// Zend max execution timers enforce it, and still holds where they don't, or
// with max_execution_time 0
const defaultWorkerBootTimeout = 30 * time.Second

func initWorkers(opts []workerOpt) error {
	varsOwners, taskOwners = namespaceOwners{}, namespaceOwners{}
	if len(opts) == 0 {
		return nil
	}

	var (
		workersReady        sync.WaitGroup
		totalThreadsToStart int
	)

	workers = make([]*worker, 0, len(opts))
	workersByName = make(map[string]*worker, len(opts))
	globalWorkersByPath = make(map[string]*worker, len(opts))

	for _, o := range opts {
		w, err := newWorker(o)
		if err != nil {
			return err
		}

		totalThreadsToStart += w.num
		workers = append(workers, w)
		workersByName[w.name] = w
		varsOwners.add(w, w.varsNamespaces)
		taskOwners.add(w, w.taskNamespaces)
		if w.server != nil {
			if err := w.server.addWorker(w); err != nil {
				return err
			}
		} else if !w.isBackgroundWorker {
			// background workers are never matched against requests
			globalWorkersByPath[w.fileName] = w
			globalWorkersByPath[w.declaredFileName] = w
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

			workersReady.Go(func() {
				if w.isBackgroundWorker {
					waitForBackgroundBoot(thread, w)

					return
				}
				thread.state.WaitFor(state.Ready, state.ShuttingDown, state.Done)
			})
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

// waitForBackgroundBoot waits for a thread of a background worker to reach its
// ready point. The boot ends without it once its boot timeout passes, which
// fails the start, or once another boot failed the start: the thread is then
// stopped, so no run starts after this one, which ends at once if it waits on
// its handle and through the force-kill otherwise. Init() returns the first
// failure without waiting for the boots still in progress
func waitForBackgroundBoot(thread *phpThread, w *worker) {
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
	if handler, ok := thread.handler.(*backgroundWorkerThread); ok {
		handler.drain()
	}
	if !thread.state.WaitForStateWithTimeout(bootTimeoutKillDelay, state.Done) {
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

// declarationIndex tells what the workers declared before took: names are
// global, paths and namespaces belong to a scope, a nil server standing for
// the global workers
type declarationIndex struct {
	names func(name string) bool
	paths func(server *Server, path string) bool
	// the name of the worker publishing a vars namespace, or receiving a task
	// namespace, empty when none does
	vars, tasks func(server *Server, ns string) string
}

// scopeSet records keys per scope, with the name of the worker that took
// each, a nil server for the global workers
type scopeSet map[*Server]map[string]string

func (s scopeSet) has(server *Server, key string) bool { return s[server][key] != "" }

func (s scopeSet) owner(server *Server, key string) string { return s[server][key] }

func (s scopeSet) add(server *Server, key, owner string) {
	if s[server] == nil {
		s[server] = make(map[string]string)
	}
	s[server][key] = owner
}

// namespaceOwners maps the namespaces declared in a scope to the worker that
// owns them, a nil server standing for the global workers
type namespaceOwners map[*Server]map[string]*worker

func (o namespaceOwners) add(w *worker, namespaces []string) {
	for _, ns := range namespaces {
		if o[w.server] == nil {
			o[w.server] = make(map[string]*worker)
		}
		o[w.server][ns] = w
	}
}

// resolve finds the owner of a namespace within a server first, then among
// the global workers
func (o namespaceOwners) resolve(server *Server, ns string) *worker {
	if w := o[server][ns]; w != nil {
		return w
	}

	return o[nil][ns]
}

// quoteNamespace quotes a namespace nobody declares for an error message, cut
// short: the name may come from a request, and the message is copied twice on
// its way into the memory of that request
func quoteNamespace(ns string) string {
	const shown = 64
	if len(ns) > shown {
		return strconv.Quote(ns[:shown]) + "..."
	}

	return strconv.Quote(ns)
}

// namespaceScope is the server a thread resolves its namespaces in first: the
// one of the request it serves. In a worker script, what runs between two
// requests still belongs to the one before, like its superglobals: the work
// a script does once the response is sent. What runs before the first
// request belongs to the worker.
func namespaceScope(thread *phpThread) *Server {
	if handler, ok := thread.handler.(*workerThread); ok {
		return handler.scope
	}
	if fc := thread.handler.frankenPHPContext(); fc != nil {
		return fc.server
	}

	return nil
}

// checkWorkerDeclaration holds the rules a set of workers must follow, so
// Validate() and newWorker() answer the same way; the paths and namespaces of
// the global workers are asked for with a nil server.
func checkWorkerDeclaration(o workerOpt, taken declarationIndex) error {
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
		if taken.paths(nil, o.fileName) {
			return fmt.Errorf("two global workers cannot have the same filename: %q", o.fileName)
		}

		// no server means no set of requests to match against, the matcher would never run
		if o.matchRequest != nil {
			return fmt.Errorf("worker %q has a request matcher but no server scope, use WithWorkerServerScope()", o.name)
		}
	} else if o.matchRequest == nil && taken.paths(o.server, o.fileName) {
		// a matcher tells the workers of a server sharing a file apart
		return fmt.Errorf("two workers in a server cannot have the same filename: %q", o.fileName)
	}

	if taken.names(o.name) {
		return fmt.Errorf("two workers cannot have the same name: %q", o.name)
	}

	scope := "two global workers"
	if o.server != nil {
		scope = "two workers in a server"
	}

	if len(o.vars) > 0 {
		if !o.isBackgroundWorker {
			return fmt.Errorf("worker %q declares vars, only background workers publish them", o.name)
		}
		// one thread, so a snapshot has a single writer
		if o.num > 1 {
			return fmt.Errorf("background worker %q publishes vars, so it runs a single thread, got num %d", o.name, o.num)
		}
	}
	for i, ns := range o.vars {
		if slices.Contains(o.vars[:i], ns) {
			return fmt.Errorf("worker %q declares the vars namespace %q twice", o.name, ns)
		}
		if owner := taken.vars(o.server, ns); owner != "" {
			return fmt.Errorf("%s cannot publish the same vars namespace: %q, declared by %q and %q", scope, ns, owner, o.name)
		}
	}

	if len(o.tasks) > 0 && !o.isBackgroundWorker {
		return fmt.Errorf("worker %q declares tasks, only background workers receive them", o.name)
	}
	for i, ns := range o.tasks {
		if slices.Contains(o.tasks[:i], ns) {
			return fmt.Errorf("worker %q declares the task namespace %q twice", o.name, ns)
		}
		if owner := taken.tasks(o.server, ns); owner != "" {
			return fmt.Errorf("%s cannot receive the same task namespace: %q, declared by %q and %q", scope, ns, owner, o.name)
		}
	}

	return nil
}

func newWorker(o workerOpt) (*worker, error) {
	o, err := resolveWorkerFile(o)
	if err != nil {
		return nil, err
	}

	taken := declarationIndex{
		names: func(name string) bool { return workersByName[name] != nil },
		paths: func(server *Server, path string) bool {
			if server == nil {
				return globalWorkersByPath[path] != nil
			}

			return server.workersByPath[path] != nil
		},
		vars: func(server *Server, ns string) string {
			if w := varsOwners[server][ns]; w != nil {
				return w.name
			}

			return ""
		},
		tasks: func(server *Server, ns string) string {
			if w := taskOwners[server][ns]; w != nil {
				return w.name
			}

			return ""
		},
	}

	if err := checkWorkerDeclaration(o, taken); err != nil {
		return nil, err
	}

	absFileName := o.fileName

	// env should always contain FRANKENPHP_WORKER and the parent php_server env
	if o.env == nil {
		o.env = make(PreparedEnv, 1)
	}

	// if the worker is scoped to a server, inherit the server env
	if o.server != nil && len(o.server.env) > 0 {
		for k, v := range o.server.env {
			if _, exists := o.env[k]; !exists {
				o.env[k] = v
			}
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
	bootTimeout := defaultWorkerBootTimeout
	if o.bootTimeoutIsSet {
		bootTimeout = o.bootTimeout
	}

	w := &worker{
		name:                   o.name,
		fileName:               absFileName,
		declaredFileName:       o.declaredFileName,
		matchRequest:           o.matchRequest,
		requestOptions:         o.requestOptions,
		num:                    o.num,
		maxThreads:             o.maxThreads,
		requestChan:            make(chan *frankenPHPContext),
		threads:                make([]*phpThread, 0, o.num),
		maxConsecutiveFailures: o.maxConsecutiveFailures,
		bootTimeout:            bootTimeout,
		onThreadReady:          o.onThreadReady,
		onThreadShutdown:       o.onThreadShutdown,
		server:                 o.server,
		isBackgroundWorker:     o.isBackgroundWorker,
		readyOnce:              make(chan struct{}),
		varsNamespaces:         o.vars,
		taskNamespaces:         o.tasks,
		vars:                   make(map[string]*varsSlot, len(o.vars)),
	}
	for _, ns := range o.vars {
		w.vars[ns] = &varsSlot{}
	}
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

func (worker *worker) attachThread(thread *phpThread) {
	worker.threadMutex.Lock()
	worker.threads = append(worker.threads, thread)
	worker.threadMutex.Unlock()
}

func (worker *worker) detachThread(thread *phpThread) {
	worker.threadMutex.Lock()
	for i, t := range worker.threads {
		if t == thread {
			worker.threads = append(worker.threads[:i], worker.threads[i+1:]...)
			break
		}
	}
	worker.threadMutex.Unlock()
}

func (worker *worker) threadsSnapshot() []*phpThread {
	worker.threadMutex.RLock()
	defer worker.threadMutex.RUnlock()

	return slices.Clone(worker.threads)
}

func (worker *worker) countThreads() int {
	worker.threadMutex.RLock()
	l := len(worker.threads)
	worker.threadMutex.RUnlock()

	return l
}

// check if max_threads has been reached
func (worker *worker) isAtThreadLimit() bool {
	if worker.maxThreads <= 0 {
		return false
	}

	worker.threadMutex.RLock()
	atMaxThreads := len(worker.threads) >= worker.maxThreads
	worker.threadMutex.RUnlock()

	return atMaxThreads
}

func (worker *worker) handleRequest(fc *frankenPHPContext) error {
	metrics.StartWorkerRequest(worker.name)

	runtime.Gosched()

	if worker.queuedRequests.Load() == 0 {
		// dispatch requests to all worker threads in order
		worker.threadMutex.RLock()
		for _, thread := range worker.threads {
			select {
			case thread.requestChan <- fc:
				worker.threadMutex.RUnlock()
				<-fc.done
				metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

				return nil
			default:
				// thread is busy, continue
			}
		}
		worker.threadMutex.RUnlock()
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
			// the scaler may belong to the instance that replaced this worker
			if worker.stopped.Load() {
				worker.queuedRequests.Add(-1)
				metrics.DequeuedWorkerRequest(worker.name)
				metrics.StopWorkerRequest(worker.name, time.Since(fc.startedAt))

				return ErrNotRunning
			}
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
