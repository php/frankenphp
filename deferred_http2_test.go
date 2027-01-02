package frankenphp_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/require"
)

type streamResponse struct {
	*httptest.ResponseRecorder
	stream net.Conn
}

func (w streamResponse) SetReadDeadline(deadline time.Time) error {
	return w.stream.SetReadDeadline(deadline)
}

// Middleware may replace the body of an apparently empty HTTP/2 GET.
func TestHTTP2WorkerWrappedBody(t *testing.T) {
	require.NoError(t, frankenphp.Init(frankenphp.WithNumThreads(1),
		frankenphp.WithWorkers("body", "testdata/worker-read-input.php", 1)))
	t.Cleanup(frankenphp.Shutdown)

	stream, peer := net.Pipe()
	defer func() { _ = stream.Close() }()
	defer func() { _ = peer.Close() }()
	serve := func(body io.ReadCloser) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/worker-read-input.php", nil)
		r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/2.0", 2, 0
		r.Body = body
		req, err := frankenphp.NewRequestWithContext(r, frankenphp.WithWorkerName("body"),
			frankenphp.WithRequestBodyTimeout(100*time.Millisecond))
		require.NoError(t, err)
		w := httptest.NewRecorder()
		require.NoError(t, frankenphp.ServeHTTP(streamResponse{w, stream}, req))
		return w
	}

	w := serve(io.NopCloser(strings.NewReader("wrapped")))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "read=7")

	watchdog := time.AfterFunc(3*time.Second, func() { _ = peer.Close() })
	defer watchdog.Stop()
	require.Equal(t, http.StatusRequestTimeout, serve(stream).Code)
}
