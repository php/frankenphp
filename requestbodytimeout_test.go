package frankenphp_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/require"
)

// newH2CServer starts a cleartext HTTP/2 (h2c) server for handler and returns
// its address and a matching client. h2c drives the SetReadDeadline path that
// only HTTP/2 exercises. The listener and server are closed via t.Cleanup.
func newH2CServer(t *testing.T, handler http.HandlerFunc) (addr string, client *http.Client) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: handler, Protocols: protocols}

	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
	})

	client = &http.Client{Transport: &http.Transport{Protocols: protocols}}

	return ln.Addr().String(), client
}

// TestRequestBodyTimeout proves that WithRequestBodyTimeout bounds a slow-POST
// client: it announces a large Content-Length, then stalls without sending the
// body. Without the option the PHP thread would block in Body.Read until the
// connection closed; with it, the read is cut off and the request is rejected.
func TestRequestBodyTimeout(t *testing.T) {
	require.NoError(t, frankenphp.Init())
	defer frankenphp.Shutdown()

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false),
			frankenphp.WithRequestBodyTimeout(300*time.Millisecond),
		)
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	ts := newRawServer(t, handler)
	defer ts.Close()

	conn, err := net.Dial("tcp", ts.Addr())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	// Announce a 1 MiB body, then send nothing: a classic slow POST.
	_, err = fmt.Fprintf(conn,
		"POST /read-input.php HTTP/1.1\r\nHost: %s\r\nContent-Type: application/octet-stream\r\nContent-Length: 1048576\r\nConnection: close\r\n\r\n",
		ts.Addr(),
	)
	require.NoError(t, err)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	start := time.Now()
	resp, err := io.ReadAll(conn)
	elapsed := time.Since(start)
	require.NoError(t, err)

	// The 300ms idle timeout (applied at most twice by PHP's read loop) must
	// release the thread well before the client's 5s read deadline.
	require.Less(t, elapsed, 4*time.Second, "slow body must be bounded by the timeout")
	require.Contains(t, string(resp), "408 Request Timeout")
	// the script never ran on the truncated body
	require.NotContains(t, string(resp), "read=")
}

// net/http drains an unread body smaller than 256 KiB before writing the
// response, so the expired deadline must stay in place for that drain too.
func TestRequestBodyTimeoutSmallBody(t *testing.T) {
	require.NoError(t, frankenphp.Init(frankenphp.WithNumThreads(1)))
	defer frankenphp.Shutdown()

	reading := make(chan struct{})
	var once sync.Once

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			r.Body = &signalingBody{ReadCloser: r.Body, onRead: func() { once.Do(func() { close(reading) }) }}
		}

		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false),
			frankenphp.WithRequestBodyTimeout(300*time.Millisecond),
		)
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	ts := newRawServer(t, handler)
	defer ts.Close()

	conn, err := net.Dial("tcp", ts.Addr())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	// no "Connection: close": net/http only drains bodies of connections it may reuse,
	// and output larger than the response buffer makes it drain on the PHP thread
	_, err = fmt.Fprintf(conn,
		"POST /read-input-large-output.php HTTP/1.1\r\nHost: %s\r\nContent-Type: application/octet-stream\r\nContent-Length: 100\r\n\r\nx",
		ts.Addr(),
	)
	require.NoError(t, err)

	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		t.Fatal("the stalled request never reached the PHP thread")
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + ts.Addr() + "/hello.php")
	require.NoError(t, err, "the stalled body still holds the only PHP thread")
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	stalled, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err, "the stalled request must complete")
	_ = stalled.Body.Close()
}

// signalingBody calls onRead when the PHP thread starts reading the request body
type signalingBody struct {
	io.ReadCloser
	onRead func()
}

func (b *signalingBody) Read(p []byte) (int, error) {
	b.onRead()

	return b.ReadCloser.Read(p)
}

// TestRequestBodyTimeoutHTTP2 is the HTTP/2 counterpart of the test above: over
// HTTP/2 the deadline lands on the stream (via x/net) rather than the net.Conn,
// so this exercises the SetReadDeadline path that HTTP/1 never touches. A slow
// POST that trips the idle timeout must bound the read and reject the request.
// The nil-dereference crash of php/frankenphp#2535 needs the writer to be used
// after its stream is finalized; see TestSetReadDeadlineRecoversFromPanic.
func TestRequestBodyTimeoutHTTP2(t *testing.T) {
	require.NoError(t, frankenphp.Init())
	defer frankenphp.Shutdown()

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false),
			frankenphp.WithRequestBodyTimeout(300*time.Millisecond),
		)
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	addr, client := newH2CServer(t, handler)

	// A body that never sends data: the server blocks in Body.Read until the
	// idle timeout fires. Close the writer once the request returns.
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()

	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/read-input.php", pr)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/octet-stream")

	start := time.Now()
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	elapsed := time.Since(start)

	require.Less(t, elapsed, 4*time.Second, "slow body must be bounded by the timeout")
	require.Equal(t, http.StatusRequestTimeout, resp.StatusCode)
	require.NotContains(t, string(body), "read=")
}

// A script reading a stalled body itself gets an exception instead of a truncated body.
func TestRequestBodyTimeoutReadByScriptHTTP2(t *testing.T) {
	require.NoError(t, frankenphp.Init())
	defer frankenphp.Shutdown()

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false),
			frankenphp.WithRequestBodyTimeout(300*time.Millisecond),
		)
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	addr, client := newH2CServer(t, handler)

	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()

	// PUT bodies are not read at startup: the script reads it through php://input
	marker := filepath.Join(t.TempDir(), "marker")
	req, err := http.NewRequest(http.MethodPut, "http://"+addr+"/read-input-then-touch.php?marker="+marker, pr)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusRequestTimeout, resp.StatusCode)

	// waits for the script to finish
	frankenphp.Shutdown()

	require.NoFileExists(t, marker)
	require.FileExists(t, marker+"-caught")
}

// TestFinishRequestThenReadBodyHTTP2 reproduces php/frankenphp#2535: a script
// that calls frankenphp_finish_request() and then reads php://input triggers
// go_read_post after the HTTP/2 responseWriter has been finalized. Setting a
// read deadline on that dead writer would dereference a nil pointer and crash
// the whole process. enable_post_data_reading=Off defers the body read until
// the explicit php://input access, i.e. after the request is finished.
func TestFinishRequestThenReadBodyHTTP2(t *testing.T) {
	iniDir := t.TempDir()
	require.NoError(t, os.WriteFile(iniDir+"/php.ini", []byte("enable_post_data_reading=Off\n"), 0o600))
	t.Setenv("PHPRC", iniDir+"/php.ini")

	require.NoError(t, frankenphp.Init())
	defer frankenphp.Shutdown()

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false),
			frankenphp.WithRequestBodyTimeout(300*time.Millisecond),
		)
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	addr, client := newH2CServer(t, handler)

	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/finish-then-read-input.php", strings.NewReader("hello world"))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// lateReadBody mimics Caddy's IdleTimeoutReader and counts reads made after the handler returned
type lateReadBody struct {
	io.ReadCloser
	rc        *http.ResponseController
	returned  *atomic.Bool
	lateReads *atomic.Int32
}

func (b *lateReadBody) Read(p []byte) (int, error) {
	if b.returned.Load() {
		b.lateReads.Add(1)

		return 0, io.EOF
	}

	_ = b.rc.SetReadDeadline(time.Now().Add(time.Minute))

	return b.ReadCloser.Read(p)
}

// https://github.com/php/frankenphp/issues/2694
func TestFinishRequestThenShutdownDoesNotReadBodyHTTP2(t *testing.T) {
	require.NoError(t, frankenphp.Init())
	defer frankenphp.Shutdown()

	var returned atomic.Bool
	var lateReads atomic.Int32

	cwd, _ := os.Getwd()
	handler := func(w http.ResponseWriter, r *http.Request) {
		defer returned.Store(true)

		r.Body = &lateReadBody{
			ReadCloser: r.Body,
			rc:         http.NewResponseController(w),
			returned:   &returned,
			lateReads:  &lateReads,
		}

		req, err := frankenphp.NewRequestWithContext(r, frankenphp.WithRequestDocumentRoot(cwd+"/testdata/", false))
		require.NoError(t, err)
		require.NoError(t, frankenphp.ServeHTTP(w, req))
	}

	addr, client := newH2CServer(t, handler)

	// PUT bodies are not read at startup, so PHP drains them at shutdown.
	req, err := http.NewRequest(http.MethodPut, "http://"+addr+"/finish-without-reading-input.php", strings.NewReader("hello world"))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// waits for PHP's request shutdown, which drains the body
	frankenphp.Shutdown()

	require.True(t, returned.Load())
	require.Zero(t, lateReads.Load(), "request body read after the handler returned")
}

// rawServer is a minimal HTTP server exposing its listener address so a test
// can drive it with a raw TCP connection (needed to simulate a stalled body).
type rawServer struct {
	ln  net.Listener
	srv *http.Server
}

func newRawServer(t *testing.T, handler http.HandlerFunc) *rawServer {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := &http.Server{Handler: handler}
	go func() {
		_ = srv.Serve(ln)
	}()

	return &rawServer{ln: ln, srv: srv}
}

func (s *rawServer) Addr() string { return s.ln.Addr().String() }

func (s *rawServer) Close() {
	_ = s.srv.Close()
	_ = s.ln.Close()
}
