package frankenphp

// #include "frankenphp.h"
import "C"
import (
	"log/slog"
	"math"
	"runtime/cgo"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// taskLinger is how often the watcher of a queue looks at what waits in it,
// see watchTasks(): a pickup takes microseconds
const taskLinger = 10 * time.Millisecond

// workerTask is a unit of work handed by a PHP thread to a thread of a
// background worker, see SentTask. The payload and the updates flowing
// back are persistent HashTables, copied into request memory on arrival. Each
// side waits on the mailbox of its thread, or on its descriptor of the task's
// channel once it asked for one, and is woken there by the other.
type workerTask struct {
	handle cgo.Handle
	worker *worker
	// the thread of the sender, woken through its mailbox while it waits without
	// a descriptor
	sender    C.uintptr_t
	namespace string
	payload   *C.HashTable // owned by the task until a thread picks it up
	pickedUp  atomic.Bool  // a thread picked the task up
	// the sender let the task run without it, see detach(): no pickup timeout,
	// no update kept. Set with the mutex of the queue and mu both held, so it
	// holds still under either; the watcher of the queue peeks without them
	detached atomic.Bool
	// what the watcher of the queue refuses a waiting task on, see
	// watchTasks(): the time its sender gave a thread to pick it up, none when
	// zero, the drain of the sender's thread and the shutdown, both read on that
	// thread at send time
	deadline   time.Time
	drainChan  <-chan struct{}
	mainThread *phpMainThread
	// the watcher of the queue found the task waiting already, then why it
	// refuses it, if it does; only touched by it
	lingers bool
	refusal *taskRefusal
	// set by the thread that picked the task up, read by its close
	receiver   *backgroundWorkerThread
	pickedUpAt time.Time

	mu sync.Mutex
	// why the task ended without being completed, for the sender's read() to
	// throw: no thread will pick it up, see refuseTasks(), or the worker let go
	// of it. The outcome tells which, and the class of the exception
	failure, failureOutcome string
	// the worker let go of the task without a word: neither complete() nor
	// abort(), see go_frankenphp_task_receiver_close()
	letGo bool
	// the sender sleeps in read(), on its mailbox, or is about to: the next
	// event wakes it there, once
	senderParked bool
	// the sender's descriptor is readable, once it took it: nothing tells when
	// it waits there, a poller may keep it for good, so it is readable for as
	// long as read() has something to take, see senderReadableLocked()
	senderReadable bool
	// fds[0] is the sender's descriptor, fds[1] the receiver's: the pair is made
	// when a side first hands its own to a stream_select() or a poll context,
	// and that side is signaled there from then on. The task owns the pair and
	// closes it once both sides are done, never before: a poller may still
	// hold a descriptor of a task its side ended, and the kernel only takes it
	// off that poller when it is closed
	fds                      [2]int64
	chanOpen                 bool
	senderOnFd, receiverOnFd bool
	updates                  []*C.HashTable
	closed                   bool // the task is over for the sender to read: completed, or failed
	senderGone               bool // the sender closed its stream
	retired                  int  // sides done with the task, freed at 2
}

// taskRefusal is why no thread should pick a waiting task up anymore, decided on
// a task that was detached or not, see refuseTasks()
type taskRefusal struct {
	reason, outcome string
	detached        bool
}

// taskExceptionOf tells the C side what a task that failed that way throws
func taskExceptionOf(outcome string) C.int {
	switch outcome {
	case taskTimeout:
		return C.FRANKENPHP_TASK_THROW_PICKUP_TIMEOUT
	case taskCancelled:
		return C.FRANKENPHP_TASK_THROW_CANCELLED
	default:
		return C.FRANKENPHP_TASK_THROW_ABORTED
	}
}

// logLost warns about a detached task the worker let go of: nothing else tells,
// its sender is gone. The payload stays out of the logs
func (t *workerTask) logLost() {
	if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
		globalLogger.LogAttrs(globalCtx, slog.LevelWarn, "detached task lost, the background worker let go of it without completing it", slog.String("worker", t.worker.name), slog.String("namespace", t.namespace))
	}
}

// defaultMaxQueuedTasks is how many tasks wait for the threads of a background
// worker at most by default: they live in the memory of the server, outside of
// memory_limit, and a detached one waits for as long as it takes
const defaultMaxQueuedTasks = 1000

// taskQueue holds the tasks sent to a background worker until a thread picks
// them up: those their senders hold handles on and the detached ones, up to
// the maxQueuedTasks of the worker.
// Its mutex also guards the stop sockets of the worker's threads: senders
// write the wake-up line to them, so they must not be closed meanwhile.
type taskQueue struct {
	mu      sync.Mutex
	pending []*workerTask
	next    int // thread to signal first, spreads tasks over a pool
	// the watcher runs, see watchTasks()
	watching bool
	watcher  sync.WaitGroup
}

// waitForLastTasks returns once the requests are done and threads picked up the
// tasks they left in the queues, or at the end of the grace period
func waitForLastTasks(requestsDone <-chan struct{}) {
	// a worker that never got ready takes no task
	if isClosed(startupFailed) {
		return
	}

	deadline := time.After(shutDownGracePeriod)
	select {
	case <-requestsDone:
	case <-deadline:
		return
	}
	for slices.ContainsFunc(workers, (*worker).hasQueuedTasks) {
		select {
		case <-time.After(taskLinger):
		case <-deadline:
			return
		}
	}
}

func (worker *worker) hasQueuedTasks() bool {
	worker.tasks.mu.Lock()
	defer worker.tasks.mu.Unlock()

	return len(worker.tasks.pending) > 0
}

// waitForTaskWatchers returns once the queues are empty and nothing looks
// after them anymore: the shutdown refuses the tasks still queued, which the
// detached ones are without a sender to wait for it. Called when no PHP thread
// can send a task anymore, with the shutdown under way
func waitForTaskWatchers() {
	for _, w := range workers {
		w.tasks.watcher.Wait()
	}
}

// claimParkedThread picks one parked thread of the worker, round-robin over
// the pool, and returns its stop socket to write the wake-up line to, -1 for a
// thread to wake through its mailbox, or no thread when none is parked: the
// task then waits in the queue for a thread to drain it or to park, see
// go_frankenphp_background_worker_park. Called with tasks.mu held, the caller
// wakes the thread after releasing it, see signalThreads
func (worker *worker) claimParkedThread() (*backgroundWorkerThread, int64) {
	pool := &worker.threads
	pool.mu.Lock()
	defer pool.mu.Unlock()

	n := len(pool.items)
	for i := range n {
		thread := pool.items[(worker.tasks.next+i)%n]
		if handler, ok := thread.handler.(*backgroundWorkerThread); ok && handler.parked && handler.stopSock >= 0 {
			handler.parked = false
			worker.tasks.next = (worker.tasks.next + i + 1) % n
			// drain() waits for the wake-up, whichever way it goes
			handler.signaling.Add(1)
			if handler.onMailbox {
				handler.onMailbox = false

				return handler, -1
			}

			return handler, handler.stopSock
		}
	}

	return nil, -1
}

// claimAllThreads is the fallback of watchTasks(): every thread of the worker
// past its ready point gets the line, parked or not, or a wake-up on its
// mailbox when it sleeps there. Called with tasks.mu held, the caller wakes the
// threads after releasing it
func (worker *worker) claimAllThreads() (handlers []*backgroundWorkerThread, socks []int64) {
	pool := &worker.threads
	pool.mu.Lock()
	for _, thread := range pool.items {
		if handler, ok := thread.handler.(*backgroundWorkerThread); ok && handler.stopSock >= 0 && handler.takesTasks {
			handlers = append(handlers, handler)
			handler.signaling.Add(1)
			if handler.parked && handler.onMailbox {
				socks = append(socks, -1)
			} else {
				socks = append(socks, handler.stopSock)
			}
			handler.parked, handler.onMailbox = false, false
		}
	}
	pool.mu.Unlock()

	return handlers, socks
}

// signalThreads wakes the threads claimed under tasks.mu, after it was
// released: the wake-up is a syscall, and a thread contending for the mutex
// meanwhile would park at the price of a scheduler hand-off
func signalThreads(handlers []*backgroundWorkerThread, socks []int64) {
	for i, s := range socks {
		if s < 0 {
			C.frankenphp_mailbox_wake(C.uintptr_t(handlers[i].thread.threadIndex))
		} else {
			C.frankenphp_worker_signal_task(C.intptr_t(s))
		}
		handlers[i].signaling.Add(-1)
	}
}

// notifySenderLocked tells the sender that read() has something for it: an
// update, or the end of the task. On its descriptor once it took it; true
// when it sleeps on its mailbox instead, for the caller to wake it there.
// Called with mu held
func (t *workerTask) notifySenderLocked() bool {
	if t.senderOnFd {
		t.senderReadableLocked(true)

		return false
	}
	parked := t.senderParked
	t.senderParked = false

	return parked
}

// senderReadableLocked makes the sender's descriptor readable, or no longer.
// With mu held from the change of what read() has to take to the write or
// the read on the descriptor, so the two never part
func (t *workerTask) senderReadableLocked(readable bool) {
	if !t.senderOnFd || t.senderReadable == readable {
		return
	}
	t.senderReadable = readable
	if readable {
		C.frankenphp_task_chan_signal(C.intptr_t(t.fds[0]), C.intptr_t(t.fds[1]), 0)
	} else {
		C.frankenphp_task_chan_consume(C.intptr_t(t.fds[0]))
	}
}

// signalReceiver wakes the receiver's stream_select(): the sender is gone
func (t *workerTask) signalReceiver() {
	C.frankenphp_task_chan_signal(C.intptr_t(t.fds[0]), C.intptr_t(t.fds[1]), 1)
}

// retire counts a side done with the task; the last one frees it
func (t *workerTask) retire() {
	t.mu.Lock()
	t.retired++
	last := t.retired == 2
	t.mu.Unlock()

	if last {
		t.free()
	}
}

// free releases what the task still holds once both sides are done with it:
// its payload went to the thread that picked it up, or was freed when it left
// the queue, and the updates nobody read went with the sender
func (t *workerTask) free() {
	if t.chanOpen {
		C.frankenphp_close_sock(C.intptr_t(t.fds[0]))
		C.frankenphp_close_sock(C.intptr_t(t.fds[1]))
	}
	t.handle.Delete()
}

// the receiver of each task namespace, per scope
var taskOwners namespaceOwners

// taskOwner resolves the receiver of a task namespace: within the sender's
// server first, then among global workers
func taskOwner(thread *phpThread, ns string) *worker {
	return taskOwners.resolve(namespaceScope(thread), ns)
}

//export go_frankenphp_send_task
func go_frankenphp_send_task(threadIndex C.uintptr_t, namespace *C.char, namespaceLen C.size_t, payload *C.HashTable, pickupMs C.int64_t) (C.uintptr_t, *C.char, C.int) {
	thread := phpThreads[threadIndex]
	// looked up first, and only kept once it is known
	ns := unsafe.String((*byte)(unsafe.Pointer(namespace)), int(namespaceLen))
	w := taskOwner(thread, ns)
	if w == nil {
		C.frankenphp_vars_free(payload)

		// what the configuration lacks, not a misuse: see varsOwner
		return 0, C.CString("FrankenPHP\\send_task(): no background worker receives the task namespace " + quoteNamespace(ns)), C.FRANKENPHP_TASK_THROW_NO_RECEIVER
	}
	ns = strings.Clone(ns)
	if handler, ok := thread.handler.(*backgroundWorkerThread); ok && handler.worker == w && w.countThreads() == 1 {
		C.frankenphp_vars_free(payload)

		return 0, C.CString("FrankenPHP\\send_task(): the task namespace " + strconv.Quote(ns) + " is received by this very worker, which has a single thread"), C.FRANKENPHP_TASK_THROW_MISUSE
	}

	t := &workerTask{
		worker:    w,
		sender:    threadIndex,
		namespace: ns,
		payload:   payload,
		fds:       [2]int64{-1, -1},
		// a restart drains the target's threads too, nobody would pick the task up.
		// Read here, on the PHP thread: a goroutine may only get to run after
		// Shutdown() replaced them
		drainChan:  thread.drainChan,
		mainThread: mainThread,
	}
	// past what a time.Duration holds, some 292 years, the wait has no limit
	if pickupMs >= 0 && int64(pickupMs) < int64(math.MaxInt64/time.Millisecond) {
		t.deadline = time.Now().Add(time.Duration(pickupMs) * time.Millisecond)
	}
	t.handle = cgo.NewHandle(t)

	// queued like a request would be: a background worker has no other queue
	metrics.QueuedWorkerRequest(w.name)
	q := &w.tasks
	q.mu.Lock()
	// a task handed to a waiting thread does not wait for one, however many the
	// threads are still to pick up
	handler, sock := w.claimParkedThread()
	if handler == nil && w.maxQueuedTasks > 0 && len(q.pending) >= w.maxQueuedTasks {
		q.mu.Unlock()
		// refused rather than waited for: the worker is behind, its senders
		// would pile up on it too
		metrics.DequeuedWorkerRequest(w.name)
		t.handle.Delete()
		C.frankenphp_vars_free(payload)

		return 0, C.CString("FrankenPHP\\send_task(): the queue of the background worker " + strconv.Quote(w.name) + " is full, " + strconv.Itoa(w.maxQueuedTasks) + " tasks wait for a thread already, see max_queued_tasks"), C.FRANKENPHP_TASK_THROW_QUEUE_FULL
	}
	q.pending = append(q.pending, t)
	watch := !q.watching
	if watch {
		q.watching = true
		q.watcher.Add(1)
	}
	q.mu.Unlock()
	if handler != nil {
		signalThreads([]*backgroundWorkerThread{handler}, []int64{sock})
	}
	if watch {
		go w.watchTasks()
	}

	// the sender goes on: its read() waits for the pickup along with the first
	// update, on the mailbox of its thread rather than in a Go select, since
	// waking a thread parked inside a Go callback costs the scheduler a
	// hand-off and a wake-up in the kernel does not

	return C.uintptr_t(t.handle), nil, 0
}

// watchTasks looks after the tasks that wait in the queue of the worker, every
// taskLinger for as long as some do: nothing else watches a waiting task, its
// sender only sleeps, and a pickup within microseconds costs neither a thing.
// A task found waiting gets every thread of the worker woken, once, parked or
// not: the one its sender woke may be busy with something else. And a task is
// refused once no thread should pick it up anymore: the time its sender gave
// has passed, or, a look later so that a pickup on its way gets through,
// FrankenPHP shuts down or the thread of its sender is drained. A detached task
// has no sender to answer to, only the shutdown refuses it: those lost that way
// are told in the logs, in one line however many they are
func (worker *worker) watchTasks() {
	q := &worker.tasks
	defer q.watcher.Done()
	var tasks []*workerTask
	lost := 0
	for {
		time.Sleep(taskLinger)

		q.mu.Lock()
		if len(q.pending) == 0 {
			q.watching = false
			q.mu.Unlock()
			if lost > 0 && globalLogger.Enabled(globalCtx, slog.LevelWarn) {
				globalLogger.LogAttrs(globalCtx, slog.LevelWarn, "detached tasks lost, FrankenPHP shut down before a thread picked them up", slog.String("worker", worker.name), slog.Int("tasks", lost))
			}

			return
		}
		// looked at once the mutex is released: the queue may be long
		tasks = append(tasks[:0], q.pending...)
		q.mu.Unlock()

		now, lingering, refusing := time.Now(), false, false
		for _, t := range tasks {
			t.refusal = nil
			detached := t.detached.Load()
			switch {
			case !detached && !t.deadline.IsZero() && !now.Before(t.deadline):
				t.refusal = &taskRefusal{"FrankenPHP\\SentTask: no thread picked up the task sent to " + strconv.Quote(t.namespace) + " in time", taskTimeout, detached}
			case !t.lingers:
				t.lingers, lingering = true, true
			case isClosed(t.mainThread.backgroundDone):
				t.refusal = &taskRefusal{"FrankenPHP\\SentTask: FrankenPHP is shutting down", taskCancelled, detached}
			// a restart drains the worker too, while the shutdown keeps it up for
			// the threads it drains first
			case !detached && isClosed(t.drainChan) && !isClosed(t.mainThread.done):
				t.refusal = &taskRefusal{"FrankenPHP\\SentTask: the calling thread is restarting or shutting down", taskCancelled, detached}
			}
			refusing = refusing || t.refusal != nil
		}
		if refusing {
			lost += worker.refuseTasks()
		}

		if lingering {
			q.mu.Lock()
			handlers, socks := worker.claimAllThreads()
			q.mu.Unlock()
			signalThreads(handlers, socks)
		}
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// refuseTasks takes the tasks the watcher refuses out of the queue, in one pass
// however many they are, and returns how many were detached: no thread takes them
// from there on, so what their senders are told stands. Woken wherever it waits,
// a sender finds a task that failed for that reason. A thread that took the task
// first wins, and so does a sender that left, or that detached it since: what
// refuses a task somebody waits for may not refuse that one
func (worker *worker) refuseTasks() (lost int) {
	q := &worker.tasks
	var refused []*workerTask
	q.mu.Lock()
	q.pending = slices.DeleteFunc(q.pending, func(t *workerTask) bool {
		if t.refusal == nil || t.refusal.detached != t.detached.Load() {
			return false
		}
		t.endQueued(t.refusal.outcome, t.refusal.reason)
		refused = append(refused, t)

		return true
	})
	q.mu.Unlock()

	for _, t := range refused {
		t.leftQueue()
		if t.refusal.detached {
			lost++

			continue
		}

		t.mu.Lock()
		// under the mutex, which the sender's close takes: its thread, and the
		// mailbox with it, are there for the wake-up
		if !t.senderGone && t.notifySenderLocked() {
			C.frankenphp_mailbox_wake(t.sender)
		}
		t.mu.Unlock()
	}

	return lost
}

// withdraw takes a task out of the queue as its sender leaves, unless a thread
// got it first or it was refused already
func (t *workerTask) withdraw() {
	q := &t.worker.tasks
	q.mu.Lock()
	i := slices.Index(q.pending, t)
	if i < 0 {
		q.mu.Unlock()

		return
	}
	q.pending = slices.Delete(q.pending, i, i+1)
	t.endQueued(taskAbandoned, "")
	q.mu.Unlock()
	t.leftQueue()
}

// endQueued ends a task leaving the queue without a thread to run it. Called
// before the queue is released: detach() finds a task either still queued or
// ended, never in between. reason is why, for a sender that did not ask
func (t *workerTask) endQueued(outcome, reason string) {
	t.mu.Lock()
	// set along with the end of the task: read() tells a refusal from a
	// completion
	t.failure, t.failureOutcome = reason, outcome
	// nothing for the sender's close to settle
	t.closed = true
	t.mu.Unlock()
}

// leftQueue releases the receiver's side of a task no thread will run, the
// sender's close releases the rest
func (t *workerTask) leftQueue() {
	metrics.DequeuedWorkerRequest(t.worker.name)
	taskMetrics().WorkerTaskOutcome(t.worker.name, t.failureOutcome)

	C.frankenphp_vars_free(t.payload)
	t.payload = nil
	t.retire()
}

// go_frankenphp_task_fd hands a side its descriptor of the task's channel, as
// it is about to wait on it through stream_select() or a poll context: the
// pair is made then, and what the side would have found on it is signaled.
// -1 when the pair could not be made
//
//export go_frankenphp_task_fd
func go_frankenphp_task_fd(handle C.uintptr_t, sender C.bool) C.intptr_t {
	t := cgo.Handle(handle).Value().(*workerTask)

	t.mu.Lock()
	if !t.chanOpen {
		var fds [2]C.intptr_t
		if C.frankenphp_task_chan_open(&fds[0]) != 0 {
			t.mu.Unlock()

			return -1
		}
		t.fds, t.chanOpen = [2]int64{int64(fds[0]), int64(fds[1])}, true
	}
	side := 0
	if bool(sender) {
		// what is already there to read is on the descriptor from the start
		t.senderOnFd = true
		t.senderReadableLocked(t.eventLocked())
	} else {
		side = 1
		// a sender gone already is what the descriptor is there to tell
		if !t.receiverOnFd && t.senderGone && !t.closed {
			t.signalReceiver()
		}
		t.receiverOnFd = true
	}
	fd := t.fds[side]
	t.mu.Unlock()

	return C.intptr_t(fd)
}

// go_frankenphp_task_side_gone tells a stream whether the other side closed
// its own: what feof() reports on the task streams
//
//export go_frankenphp_task_side_gone
func go_frankenphp_task_side_gone(handle C.uintptr_t, sender C.bool) C.bool {
	t := cgo.Handle(handle).Value().(*workerTask)

	t.mu.Lock()
	defer t.mu.Unlock()
	if bool(sender) {
		// the end comes behind the updates still to read
		return C.bool(t.closed && len(t.updates) == 0)
	}

	return C.bool(t.senderGone)
}

// go_frankenphp_background_worker_park is called as the thread is about to
// wait, where says on what: its handle, by ready() and a receive() returning
// null, or its mailbox, when BackgroundWorker::wait() waits itself. The thread
// parks unless tasks are queued: a wait in wait() is over then, and a script
// about to wait on its handle gets a wake-up written there, so that its wait
// returns at once. Under tasks.mu, so a task queued after the check finds the
// thread parked and wakes it: no wake-up is lost either way. A drained thread
// is told so, ahead of the end of its handle's stream.
//
//export go_frankenphp_background_worker_park
func go_frankenphp_background_worker_park(threadIndex C.uintptr_t, where C.int) C.int {
	handler, ok := phpThreads[threadIndex].handler.(*backgroundWorkerThread)
	if !ok {
		// refused on the C side already
		return C.FRANKENPHP_PARK_READY
	}

	q := &handler.worker.tasks
	q.mu.Lock()
	s := handler.stopSock
	if s < 0 {
		q.mu.Unlock()

		return C.FRANKENPHP_PARK_DRAINED
	}
	// only called past the ready point
	handler.takesTasks = true
	if len(q.pending) == 0 {
		handler.parked, handler.onMailbox = true, where == C.FRANKENPHP_PARK_ON_MAILBOX
		q.mu.Unlock()

		return C.FRANKENPHP_PARK_PARKED
	}
	if where == C.FRANKENPHP_PARK_ON_MAILBOX {
		// awake, whatever the thread was parked on before
		handler.parked, handler.onMailbox = false, false
		q.mu.Unlock()

		return C.FRANKENPHP_PARK_READY
	}
	// drain() waits for the write before closing the socket
	handler.signaling.Add(1)
	q.mu.Unlock()

	// the syscall happens outside of the mutex, see signalThreads
	C.frankenphp_worker_signal_task(C.intptr_t(s))
	handler.signaling.Add(-1)

	return C.FRANKENPHP_PARK_READY
}

// go_frankenphp_receive_task dequeues a task for the calling thread, none when
// the queue is empty or the thread drained. It never waits, wait() does, or the
// script on its handle, where the C side parks the thread again on a null
//
//export go_frankenphp_receive_task
func go_frankenphp_receive_task(threadIndex C.uintptr_t) (C.uintptr_t, *C.HashTable, *C.char, C.size_t) {
	handler, ok := phpThreads[threadIndex].handler.(*backgroundWorkerThread)
	if !ok {
		// refused on the C side already
		return 0, nil, nil, 0
	}

	q := &handler.worker.tasks
	q.mu.Lock()
	// a drained thread takes no more task: those still queued wait for the next
	// run or another thread, and a loop draining the queue ends at once rather
	// than hold the restart for as long as tasks keep coming
	if len(q.pending) == 0 || handler.stopSock < 0 {
		q.mu.Unlock()

		return 0, nil, nil, 0
	}
	t := q.pending[0]
	q.pending = slices.Delete(q.pending, 0, 1)
	// the payload moves to request memory on the C side
	payload := t.payload
	t.payload = nil
	q.mu.Unlock()
	metrics.DequeuedWorkerRequest(handler.worker.name)
	// nothing wakes the sender for a pickup: its read() waits for what the
	// thread has to say
	t.pickedUp.Store(true)

	t.receiver = handler
	t.pickedUpAt = time.Now()
	taskMetrics().StartWorkerTask(handler.worker.name)
	// busy on the threads endpoint while it holds a task
	if handler.openTasks++; handler.openTasks == 1 {
		handler.state.MarkAsWaiting(false)
	}

	// the namespace goes as C memory, for the C side to copy and free: request
	// memory is not allocated from here, see BackgroundWorker::receive()
	return C.uintptr_t(t.handle), payload, C.CString(t.namespace), C.size_t(len(t.namespace))
}

// go_frankenphp_update_task queues an update for the sender, which reads them
// at its own pace: nothing bounds what waits for it. False when the sender is
// gone, the update is freed then. It is freed too when the sender detached the
// task, but that one goes on: false is what tells a worker to stop
//
//export go_frankenphp_update_task
func go_frankenphp_update_task(handle C.uintptr_t, update *C.HashTable) C.bool {
	t := cgo.Handle(handle).Value().(*workerTask)

	t.mu.Lock()
	if detached := t.detached.Load(); detached || t.senderGone {
		t.mu.Unlock()
		C.frankenphp_vars_free(update)

		return C.bool(detached)
	}
	t.updates = append(t.updates, update)
	wake := t.notifySenderLocked()
	t.mu.Unlock()
	if wake {
		C.frankenphp_mailbox_wake(t.sender)
	}

	return true
}

// go_frankenphp_read_task hands the sender its next event; with nothing to
// hand, the sender parks and the next event wakes it. A task that failed is
// over with the reason why, for the C side to throw and free
//
//export go_frankenphp_read_task
func go_frankenphp_read_task(handle C.uintptr_t) (*C.HashTable, C.int, *C.char, C.int) {
	t := cgo.Handle(handle).Value().(*workerTask)

	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.updates) > 0 {
		update := t.updates[0]
		if len(t.updates) == 1 {
			// the array serves again
			t.updates = t.updates[:0]
		} else {
			// not moved: the sender may be far behind
			t.updates = t.updates[1:]
		}
		t.senderParked = false
		// the end of the task comes behind its updates
		t.senderReadableLocked(len(t.updates) > 0 || t.closed)

		return update, C.int(C.FRANKENPHP_TASK_READ_UPDATE), nil, 0
	}

	status := C.int(C.FRANKENPHP_TASK_READ_PENDING)
	var failure *C.char
	var exception C.int
	if t.closed {
		status = C.FRANKENPHP_TASK_READ_OVER
		if t.failure != "" {
			failure, exception = C.CString(t.failure), taskExceptionOf(t.failureOutcome)
		}
	}
	// nothing is left to read, the end of the task is only told once there
	t.senderReadableLocked(false)
	t.senderParked = !t.closed

	return nil, status, failure, exception
}

// eventLocked tells whether read() has something for the sender right now: an
// update or the end of the task. Called with mu held
func (t *workerTask) eventLocked() bool {
	return len(t.updates) > 0 || t.closed
}

// go_frankenphp_task_receiver_close ends the task on the receiver's side, and
// tells whether the sender was still there to learn it. The result of a task
// being completed is queued with its end, so the sender never finds one
// without the other; a result that goes nowhere makes it an abort, the sender
// must not take the updates it got for the whole of it. Nobody expects the
// result of a detached task: it is freed and the task completed all the same.
// Nobody learns that the worker let go of one either, the logs tell; abort() is
// the worker's own decision, for it to log
//
//export go_frankenphp_task_receiver_close
func go_frankenphp_task_receiver_close(handle C.uintptr_t, end C.int, result *C.HashTable) C.bool {
	t := cgo.Handle(handle).Value().(*workerTask)
	aborted := end != C.FRANKENPHP_TASK_COMPLETE

	t.mu.Lock()
	detached := t.detached.Load()
	if result != nil && !detached {
		if !aborted && !t.senderGone {
			t.updates = append(t.updates, result)
			result = nil
		} else {
			aborted = true
		}
	}
	t.closed = true
	// for detach() too, which may come after
	t.letGo = end == C.FRANKENPHP_TASK_LET_GO
	lost := t.letGo && detached
	if aborted {
		t.failure, t.failureOutcome = "FrankenPHP\\SentTask::read(): the background worker let go of the task without completing it", taskAborted
	}
	// the first side to close settles the outcome
	settled := !t.senderGone
	// the sender finds the end of the task behind the updates still queued
	wake := settled && !detached && t.notifySenderLocked()
	t.mu.Unlock()
	if wake {
		C.frankenphp_mailbox_wake(t.sender)
	}
	dropped := result != nil
	if dropped {
		C.frankenphp_vars_free(result)
	}
	if lost {
		t.logLost()
	}

	m := taskMetrics()
	m.StopWorkerTask(t.worker.name, time.Since(t.pickedUpAt))
	if settled {
		outcome := taskCompleted
		if aborted {
			outcome = taskAborted
		}
		m.WorkerTaskOutcome(t.worker.name, outcome)
	}
	handler := t.receiver
	handler.openTasks--
	if handler.openTasks == 0 && !handler.isBootingScript {
		handler.state.MarkAsWaiting(true)
	}

	t.retire()

	return C.bool(settled && (!dropped || detached && !aborted))
}

// go_frankenphp_detach_task lets the task run without its sender, whose side is
// done from there on: the task stays queued until a thread or the shutdown
// takes it, and what the worker sends back is freed. A task that left the queue
// without a thread to run it can't be detached, the reason why is returned for
// the C side to throw and free; one that a thread took had its chance, whatever
// the worker made of it, and the logs tell when it let go of it
//
//export go_frankenphp_detach_task
func go_frankenphp_detach_task(handle C.uintptr_t) (*C.char, C.int) {
	t := cgo.Handle(handle).Value().(*workerTask)

	q := &t.worker.tasks
	q.mu.Lock()
	t.mu.Lock()
	if t.failure != "" && !t.pickedUp.Load() {
		failure, exception := C.CString(t.failure), taskExceptionOf(t.failureOutcome)
		t.mu.Unlock()
		q.mu.Unlock()

		return failure, exception
	}
	lost := t.letGo
	t.detached.Store(true)
	t.senderParked = false
	// a poller left with the descriptor of a task its side ended stays quiet
	t.senderReadableLocked(false)
	updates := t.updates
	t.updates = nil
	t.mu.Unlock()
	q.mu.Unlock()

	for _, update := range updates {
		C.frankenphp_vars_free(update)
	}
	if lost {
		t.logLost()
	}
	t.retire()

	return nil, 0
}

//export go_frankenphp_task_sender_close
func go_frankenphp_task_sender_close(handle C.uintptr_t) {
	t := cgo.Handle(handle).Value().(*workerTask)

	if !t.pickedUp.Load() {
		// no thread took the task yet: it leaves the queue with its sender,
		// unless it was refused and left it already
		t.withdraw()
	}

	t.mu.Lock()
	t.senderGone = true
	t.senderParked = false
	// a poller left with the descriptor of a task its side ended stays quiet
	t.senderReadableLocked(false)
	// the first side to close settles the outcome
	settled := !t.closed
	// the receiver's stream_select() and feof() see it; once the receiver
	// closed, nobody waits on its descriptor
	signal := settled && t.receiverOnFd
	updates := t.updates
	t.updates = nil
	t.mu.Unlock()

	if signal {
		t.signalReceiver()
	}
	if settled {
		taskMetrics().WorkerTaskOutcome(t.worker.name, taskAbandoned)
	}
	for _, update := range updates {
		C.frankenphp_vars_free(update)
	}
	t.retire()
}
