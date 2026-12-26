package frankenphp

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type dispatchConfig struct {
	metrics   Metrics
	scale     chan<- *frankenPHPContext
	immediate bool
}

// Dispatchers publish short requests before yielding. If all
// threads are busy, an offer stays in the FIFO until taken or cancelled.
// A thread either removes the oldest offer or registers as idle under mu.
type requestQueue struct {
	mu          sync.Mutex
	head, tail  *frankenPHPContext
	idle        int // includes threads between checking the FIFO and parking
	uncontended bool
	fast        atomic.Bool // last request finished within the scheduling interval
}

// offer returns false if we have already handed the request to an idle
// thread. A possible body read can start immediately if there's room for
// both PHP and the transport to run without displacing a busy thread.
func (p *threadPool) offer(fc *frankenPHPContext) bool {
	q := &p.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.head == nil && q.idle > 0 {
		busy := len(p.channels()) - q.idle
		body := fc.request != nil && fc.request.ContentLength != 0
		early := (busy == 0 && q.uncontended) || (body && busy+1 < runtime.GOMAXPROCS(0))
		q.uncontended = false
		if early && p.queuedRequests.Load() == 0 && p.dispatchIdle(fc) {
			return false
		}
	}
	if q.tail == nil {
		q.head = fc
	} else {
		q.tail.next = fc
		fc.prev = q.tail
	}
	q.tail = fc
	return true
}

// remove requires q.mu. Only the sender or a single returning thread can win.
func (q *requestQueue) remove(fc *frankenPHPContext) bool {
	if fc.prev != nil {
		fc.prev.next = fc.next
	} else if q.head == fc {
		q.head = fc.next
	} else {
		return false
	}
	if fc.next != nil {
		fc.next.prev = fc.prev
	} else {
		q.tail = fc.prev
	}
	fc.prev, fc.next = nil, nil
	return true
}

func (q *requestQueue) waiting(fc *frankenPHPContext) bool {
	return q.head == fc || fc.prev != nil
}

// submit lets a returning thread take the request during the usual yield.
// If neither accepted nor still offered, queue it on the shared channel.
func (p *threadPool) submit(fc *frankenPHPContext) (accepted, offered bool) {
	q := &p.queue
	offered = q.fast.Load()
	if offered && !p.offer(fc) {
		return true, false
	}
	runtime.Gosched()

	q.mu.Lock()
	defer q.mu.Unlock()
	if offered {
		if !q.waiting(fc) {
			return true, false
		}
		// No thread can park while the FIFO is nonempty. If a thread
		// is already parking but cannot receive yet, withdraw the offer
		// and let the shared channel complete the handshake.
		if q.idle == 0 {
			return false, true
		}
		// One uncontended yield permits one immediate handoff. Always
		// probe again so a burst on a single processor can form a batch.
		q.uncontended = fc.dispatch.immediate && q.idle == len(p.channels()) && q.head == q.tail
		q.remove(fc)
	} else if p.queuedRequests.Load() != 0 {
		return false, false
	}
	return p.dispatchIdle(fc), false
}

// Count a private assignment under mu, before the receiver runs.
func (p *threadPool) dispatchIdle(fc *frankenPHPContext) bool {
	if p.queue.idle <= 0 || !p.tryDispatch(fc) {
		return false
	}
	p.queue.idle--
	return true
}

// A nil channel means PHP already took the offer. Only a pending offer
// can switch to a channel for the cancellable wait.
func (p *threadPool) park(fc *frankenPHPContext) <-chan any {
	q := &p.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.waiting(fc) {
		return nil
	}
	p.queuedRequests.Add(1)
	// Stop asking for more threads at pickup. Fixed pools can wait
	// straight through to completion without waking the sender twice.
	if fc.dispatch.scale != nil {
		fc.queueWait = make(chan any)
	} else {
		if fc.done == nil {
			fc.done = make(chan any)
		}
		fc.queueWait = fc.done
	}
	return fc.queueWait
}

func (q *requestQueue) withdraw(fc *frankenPHPContext) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.remove(fc)
}

// Use Go's mutex starvation interval as a hint for when to prefer the
// normal blocking handoff. A long request never invalidates existing offers.
const directPickupInterval = time.Millisecond

func (q *requestQueue) take() *frankenPHPContext {
	q.mu.Lock()
	fc := q.head
	if fc != nil {
		q.remove(fc)
	} else {
		q.idle++
	}
	q.mu.Unlock()
	return fc
}

func (q *requestQueue) unpark() {
	q.mu.Lock()
	q.idle--
	q.mu.Unlock()
}

func (fc *frankenPHPContext) queued() {
	if fc.worker == nil {
		fc.dispatch.metrics.QueuedRequest()
	} else {
		fc.dispatch.metrics.QueuedWorkerRequest(fc.worker.name)
	}
}

func (fc *frankenPHPContext) dequeued() {
	if fc.worker == nil {
		fc.dispatch.metrics.DequeuedRequest()
	} else {
		fc.dispatch.metrics.DequeuedWorkerRequest(fc.worker.name)
	}
}

func (p *threadPool) handleRequest(fc *frankenPHPContext) error {
	fc.dispatch = p.config.Load()
	m := fc.dispatch.metrics
	if fc.worker == nil {
		m.StartRequest()
	} else {
		m.StartWorkerRequest(fc.worker.name)
	}

	// Direct HTTP handoffs need one waiter. A parked offer can still
	// switch to a channel under the queue lock before PHP takes it.
	if fc.done == nil {
		fc.completion.Add(1)
	}
	var err error
	wait, offered := p.submit(fc)
	if !wait {
		wait, err = p.waitForThread(fc, offered)
	}
	if wait {
		if fc.done != nil {
			<-fc.done
		} else {
			fc.completion.Wait()
		}
	}
	if fc.worker == nil {
		m.StopRequest()
	} else {
		m.StopWorkerRequest(fc.worker.name, time.Since(fc.startedAt))
	}
	return err
}

// waitForThread reports whether PHP owns the response writer and the
// caller still needs to wait for completion, even after cancellation.
func (p *threadPool) waitForThread(fc *frankenPHPContext, offered bool) (wait bool, err error) {
	var stopped <-chan struct{}
	if fc.worker != nil {
		stopped = fc.worker.stopped
	}
	var request chan<- *frankenPHPContext
	var queueWait <-chan any
	if offered {
		fc.queued()
		queueWait = p.park(fc)
		if queueWait == nil {
			fc.dequeued()
			return true, nil
		}
	} else {
		p.queuedRequests.Add(1)
		fc.queued()
		request = p.requestChan
	}
	timeout := timeoutChan(time.Duration(maxWaitTime.Load()))
	for {
		scale := fc.dispatch.scale
		if scale != nil && fc.worker != nil && fc.worker.isAtThreadLimit() {
			scale = nil
		}
		select {
		case request <- fc:
			wait = true
		case <-queueWait:
			return fc.dispatch.scale != nil, nil
		case scale <- fc:
			if fc.worker == nil || !fc.worker.isStopped() {
				continue
			}
			err = ErrNotRunning
		case <-stopped:
			err = ErrNotRunning
		case <-fc.ctx.Done():
		case <-timeout:
			err = ErrMaxWaitTimeExceeded
		}
		break
	}
	if offered && !p.queue.withdraw(fc) {
		return true, nil
	}
	p.queuedRequests.Add(-1)
	fc.dequeued()
	if err == ErrMaxWaitTimeExceeded {
		fc.reject(err)
	}
	return wait, err
}

func (thread *phpThread) nextRequest(p *threadPool) *frankenPHPContext {
	q := &p.queue
	fast := time.Since(thread.requestStarted) < directPickupInterval
	if fast != q.fast.Load() {
		q.fast.Store(fast)
	}
	select {
	case <-thread.drainChan:
		return nil
	default:
	}

	// Alternate when both the shared channel and the FIFO have waiters.
	var fc *frankenPHPContext
	if thread.direct && p.queuedRequests.Load() != 0 {
		select {
		case fc = <-p.requestChan:
		default:
		}
	}
	thread.direct = false
	if fc == nil {
		fc = q.take()
		thread.direct = fc != nil
		if fc != nil && fc.queueWait != nil {
			p.queuedRequests.Add(-1)
			fc.dequeued()
			if fc.dispatch.scale != nil {
				close(fc.queueWait)
			}
		}
	}
	if fc == nil {
		select {
		case <-thread.drainChan:
		case fc = <-thread.requestChan:
			// Private dispatch already accounted for this thread.
			thread.requestStarted = fc.startedAt
			return fc
		case fc = <-p.requestChan:
		}
		q.unpark()
		if fc == nil {
			return nil
		}
	}
	thread.requestStarted = time.Now()
	return fc
}
