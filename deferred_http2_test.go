package frankenphp

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type delayedEOFBody struct{ closes int }

func (b *delayedEOFBody) Read([]byte) (int, error) {
	time.Sleep(150 * time.Millisecond)
	return 0, io.EOF
}
func (b *delayedEOFBody) Close() error { b.closes++; return nil }

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	stream net.Conn
	calls  int
}

func (w *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	w.calls++
	return w.stream.SetReadDeadline(deadline)
}

func TestDeferredWorkerHTTP2Body(t *testing.T) {
	require.NoError(t, Init(WithNumThreads(1), WithWorkers("body", "testdata/worker-read-input.php", 1)))
	t.Cleanup(Shutdown)

	stream, peer := net.Pipe()
	defer func() { _ = stream.Close() }()
	defer func() { _ = peer.Close() }()
	serve := func(req *http.Request) *deadlineRecorder {
		t.Helper()
		req.Proto, req.ProtoMajor, req.ProtoMinor = "HTTP/2.0", 2, 0
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder(), stream: stream}
		require.NoError(t, fallbackServer.Load().ServeHTTP(w, req, WithWorkerName("body"), WithRequestBodyTimeout(100*time.Millisecond)))
		return w
	}
	const url = "https://example.test/worker-read-input.php"
	// A wrapped, already-ended stream may return EOF after the timeout.
	delayed := &delayedEOFBody{}
	req := httptest.NewRequest("GET", url, nil)
	req.Body = delayed
	w := serve(req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Zero(t, delayed.closes)
	require.NoError(t, delayed.Close())
	require.Equal(t, 1, delayed.closes)

	// A stalled wrapper must time out on the actual read deadline.
	watchdog := time.AfterFunc(3*time.Second, func() { _ = peer.Close() })
	defer watchdog.Stop()
	req = httptest.NewRequest("GET", url, nil)
	req.Body = stream
	w = serve(req)
	require.Equal(t, http.StatusRequestTimeout, w.Code)
	require.Positive(t, w.calls)

	// A middleware wrapper may supply data even on a nominally empty GET.
	req = httptest.NewRequest("GET", url, nil)
	req.Body = io.NopCloser(strings.NewReader("wrapped"))
	w = serve(req)
	require.Contains(t, w.Body.String(), "read=7")
	require.Positive(t, w.calls)

	// Explicit zero, unknown length and ordinary uploads retain stream deadlines.
	req = httptest.NewRequest("POST", url, nil)
	req.Header.Set("Content-Length", "0")
	// http.NoBody is already marked as read before PHP asks for input.
	req.Body = io.NopCloser(strings.NewReader(""))
	for _, r := range []*http.Request{
		req,
		httptest.NewRequest("POST", url, io.NopCloser(strings.NewReader("data"))),
		httptest.NewRequest("POST", url, strings.NewReader("data")),
	} {
		w = serve(r)
		require.Equal(t, http.StatusOK, w.Code)
		require.Positive(t, w.calls)
		if r.ContentLength != 0 {
			require.Contains(t, w.Body.String(), "read=4")
		}
	}
}
