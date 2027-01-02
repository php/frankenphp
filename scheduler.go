package frankenphp

import (
	"runtime"
	"sync"
	"time"
)

type dispatchConfig struct {
	metrics Metrics
	scale   chan<- *frankenPHPContext
	reports sync.RWMutex
	retired bool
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
	if fc.ctx.Err() == nil {
		fc.canceled = fc.ctx.Done()
	}
	fc.report(Metrics.StartRequest, Metrics.StartWorkerRequest)
	defer fc.report(Metrics.StopRequest, func(m Metrics, name string) {
		m.StopWorkerRequest(name, time.Since(fc.startedAt))
	})

	fc.completion.Add(1)
	runtime.Gosched()
	if p.queuedRequests.Load() == 0 && p.tryDispatch(fc) {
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
	// Queue the request on the shared channel so any thread in the pool can take it.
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
			scale = nil // Disable scaling once this worker reaches max_threads.
		}
		select {
		case p.requestChan <- fc:
			return true, nil
		case scale <- fc:
			// After requesting scaling, keep waiting for a thread with the original timeout.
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
	select {
	case <-thread.drainChan:
		return nil
	case fc := <-p.requestChan:
		return fc
	case fc := <-thread.requestChan:
		return fc
	}
}
