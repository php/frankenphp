package caddy

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/stretchr/testify/require"
)

func TestReuseBodyDeadline(t *testing.T) {
	var f FrankenPHPModule
	r := httptest.NewRequest(http.MethodGet, "https://example.test/", nil)
	reader := &caddyhttp.IdleTimeoutReader{ReadCloser: r.Body, Deadline: caddyhttp.IdleDeadline{Timeout: time.Minute}}
	r.Body = reader
	r.ProtoMajor = 2
	require.False(t, f.canReuseBodyDeadline(r))
	f.RequestBodyTimeout = new(caddy.Duration(time.Minute))
	require.True(t, f.canReuseBodyDeadline(r))
	reader.Deadline.Timeout = time.Second
	require.True(t, f.canReuseBodyDeadline(r))
	for _, timeout := range []time.Duration{0, -1, 2 * time.Minute} {
		reader.Deadline.Timeout = timeout
		require.False(t, f.canReuseBodyDeadline(r))
	}
	reader.Deadline.Timeout = time.Minute
	reader.Deadline.MinRate = 1
	require.False(t, f.canReuseBodyDeadline(r))
	reader.Deadline.MinRate = 0
	for _, proto := range []int{1, 3} {
		r.ProtoMajor = proto
		require.False(t, f.canReuseBodyDeadline(r))
	}
	r.ProtoMajor = 2
	for _, size := range []int64{-1, 1} {
		r.ContentLength = size
		require.False(t, f.canReuseBodyDeadline(r))
	}
	r.ContentLength = 0
	r.Header.Set("Content-Length", "0")
	require.False(t, f.canReuseBodyDeadline(r))
	r.Header.Del("Content-Length")
	r.Body = http.NoBody
	require.False(t, f.canReuseBodyDeadline(r))
}
