package frankenphp

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// threadPool holds active PHP threads for a worker or the regular thread pool.
// Dispatch snapshots capture each assignment's channel so threads can be reused.
type threadPool struct {
	mu       sync.Mutex
	items    []*phpThread
	requests atomic.Pointer[[]chan<- *frankenPHPContext]

	requestChan    chan *frankenPHPContext
	queuedRequests atomic.Int32
	queue          requestQueue
	config         atomic.Pointer[dispatchConfig]
}

func (p *threadPool) channels() []chan<- *frankenPHPContext {
	if requests := p.requests.Load(); requests != nil {
		return *requests
	}

	return nil
}

func (p *threadPool) publishLocked() {
	requests := make([]chan<- *frankenPHPContext, len(p.items))
	for i, thread := range p.items {
		requests[i] = thread.requestChan
	}
	p.requests.Store(&requests)
}

// Keep both queues alive across reloads. A pending regular request can be
// taken by a new thread, but must finish with its original metrics and signals.
func (p *threadPool) reset(capacity int) {
	if p.requestChan == nil {
		p.requestChan = make(chan *frankenPHPContext)
	}
	c := &dispatchConfig{metrics: metrics, immediate: runtime.GOOS == "darwin" || runtime.GOMAXPROCS(0) == 1}
	if mainThread != nil && mainThread.numThreads < mainThread.maxThreads {
		c.scale = scaleChan
	}
	p.config.Store(c)
	p.queue.fast.Store(false)
	p.mu.Lock()
	p.items = make([]*phpThread, 0, capacity)
	p.publishLocked()
	p.mu.Unlock()
}

func (p *threadPool) swap(threads []*phpThread) []*phpThread {
	p.mu.Lock()
	prev := p.items
	p.items = threads
	p.publishLocked()
	p.mu.Unlock()

	return prev
}

func (p *threadPool) attach(thread *phpThread) {
	p.mu.Lock()
	p.items = append(p.items, thread)
	p.publishLocked()
	p.mu.Unlock()
}

func (p *threadPool) detach(thread *phpThread) {
	p.mu.Lock()
	for i, t := range p.items {
		if t == thread {
			p.items = slices.Delete(p.items, i, i+1)
			p.publishLocked()
			break
		}
	}
	p.mu.Unlock()
}

func (p *threadPool) tryDispatch(fc *frankenPHPContext) bool {
	for _, ch := range p.channels() {
		select {
		case ch <- fc:
			return true
		default:
		}
	}

	return false
}

func (p *threadPool) snapshot() []*phpThread {
	p.mu.Lock()
	defer p.mu.Unlock()

	return slices.Clone(p.items)
}
