package frankenphp

import (
	"slices"
	"sync"
	"sync/atomic"
)

// threadPool holds active PHP threads for a worker or the regular thread pool.
// Writers synchronize on mu and publish an immutable cloned snapshot so request
// dispatch reads the slice lock-free without nil checks.
type threadPool struct {
	mu       sync.Mutex
	items    []*phpThread
	snapshot atomic.Pointer[[]*phpThread]
}

func newThreadPool(capacity int) *threadPool {
	p := &threadPool{}
	p.reset(capacity)

	return p
}

func (p *threadPool) publishLocked() {
	snap := slices.Clone(p.items)
	if snap == nil {
		snap = []*phpThread{}
	}
	p.snapshot.Store(&snap)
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

func (p *threadPool) threads() []*phpThread {
	return *p.snapshot.Load()
}

func (p *threadPool) count() int {
	return len(*p.snapshot.Load())
}
