package frankenphp

import (
	"runtime"
	"time"
)

type dispatchConfig struct {
	metrics Metrics
	scale   chan<- *frankenPHPContext
}

func (fc *frankenPHPContext) report(regular func(Metrics), worker func(Metrics, string)) {
	d := fc.dispatch
	if fc.worker == nil {
		regular(d.metrics)
	} else {
		worker(d.metrics, fc.worker.name)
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
	fc.report(Metrics.StartRequest, Metrics.StartWorkerRequest)
	defer fc.report(Metrics.StopRequest, func(m Metrics, name string) {
		m.StopWorkerRequest(name, time.Since(fc.startedAt))
	})

	runtime.Gosched()
	if p.queuedRequests.Load() == 0 && p.tryDispatch(fc) {
		<-fc.done
		return nil
	}
	accepted, err := p.waitForThread(fc)
	fc.report(Metrics.DequeuedRequest, Metrics.DequeuedWorkerRequest)
	if accepted {
		<-fc.done
	}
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
		case <-fc.ctx.Done():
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
