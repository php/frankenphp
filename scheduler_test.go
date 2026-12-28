package frankenphp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type requestMetrics struct {
	nullMetrics
	t            *testing.T
	depth, stops atomic.Int32
	closed       atomic.Bool
	onEvent      func(string)
}

func (m *requestMetrics) report(event string, count *atomic.Int32, delta int32) {
	// Publish the count when the callback finishes, even if it panics.
	defer count.Add(delta)
	if m.closed.Load() {
		m.t.Errorf("closed collector received %s", event)
	} else if m.onEvent != nil {
		m.onEvent(event)
	}
}

func (m *requestMetrics) QueuedRequest()                          { m.report("queued", &m.depth, 1) }
func (m *requestMetrics) DequeuedRequest()                        { m.report("dequeued", &m.depth, -1) }
func (m *requestMetrics) StopRequest()                            { m.report("stopped", &m.stops, 1) }
func (m *requestMetrics) QueuedWorkerRequest(string)              { m.QueuedRequest() }
func (m *requestMetrics) DequeuedWorkerRequest(string)            { m.DequeuedRequest() }
func (m *requestMetrics) StopWorkerRequest(string, time.Duration) { m.StopRequest() }
func (m *requestMetrics) Shutdown()                               { m.closed.Store(true) }

func (m *requestMetrics) waitDepth(want int32) {
	m.t.Helper()
	require.Eventually(m.t, func() bool { return m.depth.Load() == want }, 5*time.Second, time.Millisecond)
}

func awaitResult[T any](t *testing.T, ch <-chan T) (result T) {
	t.Helper()
	select {
	case result = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for request or lifecycle event")
	}
	return result
}

// Hold a PHP write or collector callback until the test releases it.
type pause struct {
	entered        chan struct{}
	block, release func()
}

func newPause(t *testing.T) pause {
	entered, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	t.Cleanup(release)
	block := sync.OnceFunc(func() {
		close(entered)
		<-resume
	})
	return pause{entered, block, release}
}

type blockedResponse struct {
	*httptest.ResponseRecorder
	pause
}

func (w blockedResponse) Write(p []byte) (int, error) {
	w.block()
	return w.ResponseRecorder.Write(p)
}

// Return a recovered panic, or nil when the handler returned normally.
func sendAsync(t *testing.T, ctx context.Context, path string, w http.ResponseWriter) <-chan any {
	t.Helper()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+path, nil)
	req, err := NewRequestWithContext(r, WithRequestDocumentRoot(testDataPath, false))
	require.NoError(t, err)
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		assert.NoError(t, ServeHTTP(w, req))
	}()
	return done
}

// Occupy the only PHP thread until release. The next request has to queue.
func busyServer(t *testing.T, pool string, opts ...Option) (string, *requestMetrics, func()) {
	t.Helper()
	m := &requestMetrics{t: t}
	path := "transition-regular.php"
	if pool == "worker" {
		path = "worker-with-counter.php"
		opts = append(opts, WithWorkers("counter", testDataPath+"/"+path, 1))
	}
	require.NoError(t, Init(append(opts, WithNumThreads(1), WithMetrics(m))...))
	t.Cleanup(Shutdown)

	w := blockedResponse{httptest.NewRecorder(), newPause(t)}
	done := sendAsync(t, t.Context(), path, w)
	awaitResult(t, w.entered)
	m.waitDepth(0) // The first request's dequeue callback may still be running.
	return path, m, func() {
		w.release()
		require.Nil(t, awaitResult(t, done))
	}
}

func TestCancellationWhileQueued(t *testing.T) {
	for _, tc := range []struct{ pool, want string }{
		{"regular", "Hello from regular thread"},
		{"worker", "requests:2"}, // The cancelled request must never reach PHP.
	} {
		t.Run(tc.pool, func(t *testing.T) {
			path, m, release := busyServer(t, tc.pool)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			out := httptest.NewRecorder()
			done := sendAsync(t, ctx, path, out)
			m.waitDepth(1)
			cancel()
			require.Nil(t, awaitResult(t, done))
			require.Empty(t, out.Body.String())
			require.Zero(t, m.depth.Load())
			release()
			require.Equal(t, tc.want, serveTestRequest(t, path))
		})
	}
}

func TestQueuedRequestCanScale(t *testing.T) {
	path, _, release := busyServer(t, "regular", WithMaxThreads(2), WithMaxWaitTime(3*time.Second))
	require.Equal(t, "Hello from regular thread", serveTestRequest(t, path))
	release()
}

func TestSchedulerMetricsPanic(t *testing.T) {
	for _, pool := range []string{"regular", "worker"} {
		for _, event := range []string{"queued", "dequeued"} {
			t.Run(pool+"/"+event, func(t *testing.T) {
				path, m, release := busyServer(t, pool)
				m.onEvent = func(name string) {
					if name == event {
						panic(event)
					}
				}
				w := blockedResponse{httptest.NewRecorder(), newPause(t)}
				done := sendAsync(t, t.Context(), path, w)
				m.waitDepth(1)
				release()
				if event == "dequeued" {
					m.waitDepth(0)
					awaitResult(t, w.entered)
					select {
					case <-done:
						t.Fatal("handler unwound while PHP was still writing")
					case <-time.After(20 * time.Millisecond):
					}
					w.release()
				}
				require.Equal(t, event, awaitResult(t, done))
				require.EqualValues(t, 2, m.stops.Load())
				m.onEvent = nil
				require.NotEmpty(t, serveTestRequest(t, path))
			})
		}
	}
}
