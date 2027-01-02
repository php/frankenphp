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
	reports   sync.RWMutex
	retired   bool
}

// Wait for active callbacks only. Queued requests can outlive their collector.
func (d *dispatchConfig) retire() {
	d.reports.Lock()
	d.retired = true
	d.reports.Unlock()
}

func (fc *frankenPHPContext) report(regular func(Metrics), worker func(Metrics, string)) {
	d := fc.dispatch
	// Retirement is the only writer. Skip new reports as soon as it starts.
	if _, disabled := d.metrics.(nullMetrics); disabled || !d.reports.TryRLock() {
		return
	}
	defer d.reports.RUnlock()
	if d.retired {
		return
	}
	if fc.worker == nil {
		regular(d.metrics)
	} else {
		worker(d.metrics, fc.worker.name)
	}
}

// A returning thread can take an offer during the dispatcher's yield.
// The dispatcher removes any unclaimed offer before waiting on the
// shared channel, so pickup and cancellation compete in a single select.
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
		if early && p.queuedRequests.Load() == 0 && p.tryDispatch(fc) {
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

// After the yield, PHP either owns the request or the dispatcher is
// free to hand it to an idle thread or queue it on the shared channel.
func (p *threadPool) dispatchAfterYield(fc *frankenPHPContext, offered bool) bool {
	if !offered && p.queuedRequests.Load() != 0 {
		return false
	}
	q := &p.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if offered && !q.remove(fc) {
		return true
	}
	if q.idle == 0 || p.queuedRequests.Load() != 0 {
		return false
	}
	if offered {
		// One uncontended yield permits one immediate handoff. Always
		// probe again so a burst on a single processor can form a batch.
		q.uncontended = fc.dispatch.immediate && q.idle == len(p.channels()) && q.head == nil
	}
	return p.tryDispatch(fc)
}

// Use Go's mutex starvation interval as a hint for when to prefer the
// normal blocking handoff. A long request never invalidates existing offers.
const directPickupInterval = time.Millisecond

// Shutdown stops worker requests before it drains their PHP threads.
func (fc *frankenPHPContext) workerStopped() bool {
	return fc.worker != nil && fc.worker.isStopped()
}

func (fc *frankenPHPContext) canDispatch() bool {
	select {
	case <-fc.canceled:
		return false
	default:
		return !fc.workerStopped()
	}
}

// Check for drain and older senders under the same lock as offer pickup.
// On success, a nil request means the thread must park.
func (p *threadPool) take(drain <-chan struct{}) (*frankenPHPContext, bool) {
	q := &p.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	select {
	case <-drain:
		return nil, false
	default:
	}
	if p.queuedRequests.Load() != 0 {
		select {
		case fc := <-p.requestChan:
			return fc, true
		default:
		}
	}
	if fc := q.head; fc != nil && fc.canDispatch() {
		q.remove(fc)
		return fc, true
	}
	q.idle++
	return nil, true
}

func (q *requestQueue) unpark() {
	q.mu.Lock()
	q.idle--
	q.mu.Unlock()
}

func (p *threadPool) handleRequest(fc *frankenPHPContext) error {
	err := p.dispatch(fc)
	if err == ErrMaxWaitTimeExceeded {
		fc.reject(err)
	}
	return err
}

func (p *threadPool) dispatch(fc *frankenPHPContext) error {
	fc.dispatch = p.config.Load()
	// Preserve immediate delivery of already-canceled requests and messages.
	// Later cancellations can withdraw an offer until a thread takes it.
	active := fc.ctx.Err() == nil
	if active {
		fc.canceled = fc.ctx.Done()
	}
	fc.report(Metrics.StartRequest, Metrics.StartWorkerRequest)
	defer fc.report(Metrics.StopRequest, func(m Metrics, name string) {
		m.StopWorkerRequest(name, time.Since(fc.startedAt))
	})

	// PHP can finish while we yield. Register the waiter before publishing.
	fc.completion.Add(1)
	offered := active && p.queue.fast.Load() && p.queuedRequests.Load() == 0
	accepted := offered && !p.offer(fc)
	if !accepted {
		runtime.Gosched()
		accepted = p.dispatchAfterYield(fc, offered)
	}
	if accepted {
		fc.completion.Wait()
		return nil
	}
	accepted, err := p.waitForThread(fc)
	if accepted {
		// PHP owns the writer even if the dequeue callback panics.
		defer fc.completion.Wait()
	}
	fc.report(Metrics.DequeuedRequest, Metrics.DequeuedWorkerRequest)
	return err
}

// Once the send succeeds, PHP owns the writer until completion, even
// if the request is cancelled. Only the dispatcher can end a queued wait.
func (p *threadPool) waitForThread(fc *frankenPHPContext) (bool, error) {
	p.queuedRequests.Add(1)
	defer p.queuedRequests.Add(-1)
	fc.report(Metrics.QueuedRequest, Metrics.QueuedWorkerRequest)

	var stopped <-chan struct{}
	if fc.worker != nil {
		stopped = fc.worker.stopped
	}

	timeout := timeoutChan(time.Duration(maxWaitTime.Load()))
	for {
		// A stop or cancellation during a metrics callback or a scaling
		// attempt must not compete with a newly available thread.
		if fc.workerStopped() {
			return false, ErrNotRunning
		}
		if fc.ctx.Err() != nil {
			return false, nil
		}
		scale := fc.dispatch.scale
		if scale != nil && fc.worker != nil && fc.worker.isAtThreadLimit() {
			scale = nil
		}
		select {
		case p.requestChan <- fc:
			return true, nil
		case scale <- fc:
		case <-stopped:
			return false, ErrNotRunning
		case <-fc.canceled:
			return false, nil
		case <-timeout:
			return false, ErrMaxWaitTimeExceeded
		}
	}
}

func (thread *phpThread) nextRequest(p *threadPool) *frankenPHPContext {
	q := &p.queue
	fast := time.Since(thread.requestStarted) < directPickupInterval
	if fast != q.fast.Load() {
		q.fast.Store(fast)
	}
	fc, ok := p.take(thread.drainChan)
	if !ok {
		return nil
	}
	if fc == nil {
		select {
		case <-thread.drainChan:
			q.unpark()
			return nil
		case fc = <-p.requestChan:
			q.unpark()
		case fc = <-thread.requestChan:
			// Private dispatch already accounted for this thread.
			// Reserve at least a quarter of the fast pickup interval for
			// PHP so a delayed handoff alone cannot rule out direct pickup.
			const maxHandoff = 3 * directPickupInterval / 4
			thread.requestStarted = fc.startedAt
			if waited := time.Since(fc.startedAt); waited > maxHandoff {
				thread.requestStarted = fc.startedAt.Add(waited - maxHandoff)
			}
			return fc
		}
	}
	thread.requestStarted = time.Now()
	return fc
}
