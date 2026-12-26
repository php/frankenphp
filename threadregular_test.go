package frankenphp

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegularRequestChanIsCreatedBeforeInitRuns(t *testing.T) {
	require.NotNil(t, regularThreads.requestChan,
		"a request dispatched between the start of Init and the first thread being attached "+
			"must queue on a real channel: sending on a nil channel blocks forever, "+
			"even after the channel variable is later assigned")
}

func TestCancelledRequestLeavesRegularQueue(t *testing.T) {
	savedThreads := regularThreads.swap(nil)
	savedMaxWaitTime := maxWaitTime.Swap(0)
	wasFast := regularThreads.queue.fast.Swap(false)
	t.Cleanup(func() {
		regularThreads.swap(savedThreads)
		maxWaitTime.Store(savedMaxWaitTime)
		regularThreads.queue.fast.Store(wasFast)
	})

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "/index.php", nil).WithContext(ctx)
	cancel()

	err := regularThreads.handleRequest(&frankenPHPContext{
		request: req,
		ctx:     ctx,
		done:    make(chan any),
	})

	assert.NoError(t, err)
	assert.Zero(t, regularThreads.queuedRequests.Load())
}

func TestRequestsQueuedBeforeThreadsAreReadyAreHandedOver(t *testing.T) {
	savedThreads := regularThreads.swap(nil)
	savedMaxWaitTime := maxWaitTime.Swap(0)
	wasFast := regularThreads.queue.fast.Swap(false)
	t.Cleanup(func() {
		regularThreads.swap(savedThreads)
		maxWaitTime.Store(savedMaxWaitTime)
		regularThreads.queue.fast.Store(wasFast)
	})

	const requests = 5
	errChans := make([]chan error, requests)
	for i := range errChans {
		fc := &frankenPHPContext{ctx: context.Background(), done: make(chan any)}
		errChan := make(chan error, 1)
		go func() {
			errChan <- regularThreads.handleRequest(fc)
		}()
		errChans[i] = errChan
	}

	for i := range requests {
		select {
		case fc := <-regularThreads.requestChan:
			fc.closeContext()
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d queued requests were handed over", i, requests)
		}
	}

	for i, errChan := range errChans {
		select {
		case err := <-errChan:
			assert.NoError(t, err, "request %d", i)
		case <-time.After(5 * time.Second):
			t.Fatalf("dispatcher for request %d did not return after the request was handled", i)
		}
	}
}
