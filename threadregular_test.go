package frankenphp

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRegularRequestDuringStartup(t *testing.T) {
	done := make(chan error, 1)
	out := httptest.NewRecorder()
	startup := WithWorkerOnServerStartup(func() {
		go func() {
			req, err := NewRequestWithContext(httptest.NewRequest("GET", "/hello.php", nil), WithRequestDocumentRoot(testDataPath, false))
			if err == nil {
				err = ServeHTTP(out, req)
			}
			done <- err
		}()
		require.NoError(t, awaitResult(t, done))
	})
	t.Cleanup(Shutdown)
	require.NoError(t, Init(WithNumThreads(1), WithWorkers("worker", "testdata/worker.php", 1, startup)))
	require.Equal(t, "Hello from PHP", out.Body.String())
}

func TestCancelledRequestLeavesRegularQueue(t *testing.T) {
	testCancelledRequest(t, false)
}

func TestRequestsQueuedBeforeThreadsAreReadyAreHandedOver(t *testing.T) {
	send, release, queued := busyServer(t, false)
	const requests = 5
	results := make(chan error, requests)
	var responses [requests]*httptest.ResponseRecorder
	for i := range requests {
		responses[i] = httptest.NewRecorder()
		go func() { results <- send(t.Context(), responses[i]) }()
		awaitResult(t, queued)
	}
	release()
	for range requests {
		require.NoError(t, awaitResult(t, results))
	}
	for _, response := range responses {
		require.Equal(t, "Hello from regular thread", response.Body.String())
	}
}
