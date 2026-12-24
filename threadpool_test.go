package frankenphp

import (
	"sync"
	"testing"

	"github.com/dunglas/frankenphp/internal/state"
	"github.com/stretchr/testify/assert"
)

func TestThreadPoolZeroValueIsSafe(t *testing.T) {
	var p threadPool
	thread := newPHPThread(0)

	assert.Empty(t, p.channels())
	assert.Empty(t, p.snapshot())
	assert.False(t, p.tryDispatch(&frankenPHPContext{}))

	p.detach(thread)
	assert.Empty(t, p.channels())
}

func TestFailedHandlerChangeDoesNotAttachThreadToPool(t *testing.T) {
	savedRegular := regularThreads.swap(nil)
	t.Cleanup(func() { regularThreads.swap(savedRegular) })

	for _, st := range []state.State{state.Reserved, state.ShuttingDown, state.Done} {
		t.Run(st.String(), func(t *testing.T) {
			thread := newPHPThread(0)
			thread.state.Set(st)

			var w worker
			convertToWorkerThread(thread, &w)
			assert.Empty(t, w.threads.snapshot())
			assert.Empty(t, w.threads.channels())
			assert.Nil(t, thread.requestChan)

			convertToRegularThread(thread)
			assert.Empty(t, regularThreads.snapshot())
			assert.Empty(t, regularThreads.channels())
			assert.Nil(t, thread.requestChan)
		})
	}
}

func TestThreadPoolConcurrentDispatchAndMembership(t *testing.T) {
	var p threadPool
	threads := make([]*phpThread, 4)
	for i := range threads {
		threads[i] = newPHPThread(i)
		threads[i].requestChan = make(chan *frankenPHPContext)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			for _, thread := range threads {
				p.attach(thread)
			}
			_ = p.snapshot()
			for _, thread := range threads {
				p.detach(thread)
			}
		}
	})

	fc := &frankenPHPContext{}
	for range 4 {
		wg.Go(func() {
			for range 500 {
				assert.False(t, p.tryDispatch(fc))
			}
		})
	}

	wg.Wait()
	assert.Empty(t, p.snapshot())
	assert.Empty(t, p.channels())
}
