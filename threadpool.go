package frankenphp

import (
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
}

func newThreadPool(capacity int) *threadPool {
	p := &threadPool{}
	p.reset(capacity)

	return p
}

func (p *threadPool) publishLocked() {
	requests := make([]chan<- *frankenPHPContext, len(p.items))
	for i, thread := range p.items {
		requests[i] = thread.requestChan
	}
	p.requests.Store(&requests)
}

func (p *threadPool) reset(capacity int) {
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
			p.items = append(p.items[:i], p.items[i+1:]...)
			p.publishLocked()
			break
		}
	}
	p.mu.Unlock()
}

func (p *threadPool) tryDispatch(fc *frankenPHPContext) bool {
	for _, ch := range *p.requests.Load() {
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

func (p *threadPool) count() int {
	return len(*p.requests.Load())
}
