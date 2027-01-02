package frankenphp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Observe requests through the collector, including requests that never reach PHP.
type requestMetrics struct {
	nullMetrics
	event func(string)
}

func (m requestMetrics) QueuedRequest()                          { m.event("queued") }
func (m requestMetrics) DequeuedRequest()                        { m.event("dequeued") }
func (m requestMetrics) StopRequest()                            { m.event("stopped") }
func (m requestMetrics) QueuedWorkerRequest(string)              { m.event("queued") }
func (m requestMetrics) DequeuedWorkerRequest(string)            { m.event("dequeued") }
func (m requestMetrics) StopWorkerRequest(string, time.Duration) { m.event("stopped") }
func (m requestMetrics) Shutdown()                               { m.event("shutdown") }

func awaitResult[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	var result T
	select {
	case result = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for request or lifecycle event")
	}
	return result
}

type sendRequest func(context.Context, http.ResponseWriter) error

func startRequestServer(t *testing.T, worker bool, m Metrics, opts ...Option) sendRequest {
	t.Helper()
	s, err := NewServer(testDataPath)
	require.NoError(t, err)
	path := "/transition-regular.php"
	if worker {
		path = "/worker-with-counter.php"
		opts = append(opts, WithWorkers("counter", testDataPath+path, 1, WithWorkerServerScope(s)))
	}
	require.NoError(t, Init(append(opts, WithServer(s), WithNumThreads(1), WithMetrics(m))...))
	t.Cleanup(Shutdown)
	return func(ctx context.Context, w http.ResponseWriter) error {
		return s.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	}
}

// Keep PHP inside Write until the test releases it.
type blockedResponse struct {
	*httptest.ResponseRecorder
	writing, resume chan struct{}
}

func blockResponse(t *testing.T) (*blockedResponse, func()) {
	t.Helper()
	w := &blockedResponse{httptest.NewRecorder(), make(chan struct{}, 1), make(chan struct{})}
	release := sync.OnceFunc(func() { close(w.resume) })
	t.Cleanup(release)
	return w, release
}

func (w *blockedResponse) Write(p []byte) (int, error) {
	select {
	case w.writing <- struct{}{}:
	default:
	}
	<-w.resume
	return w.ResponseRecorder.Write(p)
}

func (send sendRequest) occupyThread(t *testing.T) func() {
	t.Helper()
	w, release := blockResponse(t)
	done := make(chan error, 1)
	go func() { done <- send(t.Context(), w) }()
	awaitResult(t, w.writing)
	return func() {
		release()
		require.NoError(t, awaitResult(t, done))
	}
}

func busyServer(t *testing.T, worker bool) (sendRequest, func(), <-chan struct{}) {
	t.Helper()
	queued := make(chan struct{}, 1)
	var busy, closed, late atomic.Bool
	t.Cleanup(func() { require.False(t, late.Load(), "collector received an event after shutdown") })
	send := startRequestServer(t, worker, requestMetrics{event: func(event string) {
		if closed.Load() {
			late.Store(true)
			return
		}
		if event == "shutdown" {
			closed.Store(true)
		}
		if event == "queued" && busy.Load() {
			queued <- struct{}{}
		}
	}})
	release := send.occupyThread(t)
	busy.Store(true)
	return send, func() {
		busy.Store(false)
		release()
	}, queued
}

func testCancelledRequest(t *testing.T, worker bool) {
	t.Helper()
	send, release, queued := busyServer(t, worker)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	cancelled := httptest.NewRecorder()
	go func() { done <- send(ctx, cancelled) }()
	awaitResult(t, queued)
	cancel()
	require.NoError(t, awaitResult(t, done))
	require.Empty(t, cancelled.Body.String())

	// A request cancelled before submission must also return while PHP is busy.
	go func() { done <- send(ctx, httptest.NewRecorder()) }()
	require.NoError(t, awaitResult(t, done))
	release()

	// PHP increments the counter on every invocation, even if the client left.
	out := httptest.NewRecorder()
	require.NoError(t, send(t.Context(), out))
	if worker {
		require.Equal(t, "requests:2", out.Body.String())
	} else {
		require.Equal(t, "Hello from regular thread", out.Body.String())
	}
}

func TestQueuedRequestSurvivesWorkerRestart(t *testing.T) {
	send, release, queued := busyServer(t, true)
	out := httptest.NewRecorder()
	done := make(chan error, 1)
	go func() { done <- send(t.Context(), out) }()
	awaitResult(t, queued)
	restarted := make(chan bool, 1)
	go func() { restarted <- RestartWorkers() }()
	require.Eventually(t, func() bool {
		for _, thread := range DebugState().ThreadDebugStates {
			if thread.IsBusy && strings.HasPrefix(thread.State, "rebooting") && thread.CurrentURI != "" {
				return true
			}
		}
		return false
	}, 3*time.Second, time.Millisecond)
	release()
	require.True(t, awaitResult(t, restarted))
	require.NoError(t, awaitResult(t, done))
	// The request may finish on either side of the restart.
	next := httptest.NewRecorder()
	require.NoError(t, send(t.Context(), next))
	require.ElementsMatch(t, []string{"requests:1", "requests:2"}, []string{out.Body.String(), next.Body.String()})
}

func TestQueuedRequestCanScale(t *testing.T) {
	send := startRequestServer(t, false, nil, WithMaxThreads(2), WithMaxWaitTime(3*time.Second))
	release := send.occupyThread(t)
	out := httptest.NewRecorder()
	require.NoError(t, send(t.Context(), out))
	require.Equal(t, "Hello from regular thread", out.Body.String())
	release()
}

func TestSchedulerMetricsPanic(t *testing.T) {
	for _, pool := range []string{"regular", "worker"} {
		for _, event := range []string{"queued", "dequeued"} {
			t.Run(pool+"/"+event, func(t *testing.T) {
				var armed atomic.Bool
				var stops atomic.Int32
				queued := make(chan struct{})
				panicking := make(chan struct{})
				send := startRequestServer(t, pool == "worker", requestMetrics{event: func(name string) {
					if name == "stopped" {
						stops.Add(1)
					}
					if !armed.Load() {
						return
					}
					if name == "queued" {
						close(queued)
					}
					if name == event {
						armed.Store(false)
						close(panicking)
						panic(event)
					}
				}})
				release := send.occupyThread(t)
				w, finish := blockResponse(t)
				recovered := make(chan any, 1)
				armed.Store(true)
				go func() {
					defer func() { recovered <- recover() }()
					_ = send(t.Context(), w)
				}()
				awaitResult(t, queued)
				release()
				awaitResult(t, panicking)
				if event == "dequeued" {
					awaitResult(t, w.writing)
					select {
					case <-recovered:
						t.Fatal("handler unwound while PHP was still writing")
					case <-time.After(20 * time.Millisecond):
					}
					finish()
				}
				require.Equal(t, event, awaitResult(t, recovered))
				require.EqualValues(t, 2, stops.Load(), "each request must report its completion once")
				out := httptest.NewRecorder()
				require.NoError(t, send(t.Context(), out))
				require.NotEmpty(t, out.Body.String())
			})
		}
	}
}
