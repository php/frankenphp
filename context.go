package frankenphp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var contextPool = sync.Pool{
	New: func() any {
		return &frankenPHPContext{
			done:   make(chan any, 1),
			pooled: true,
		}
	},
}

// frankenPHPContext provides contextual information about the Request to handle.
type frankenPHPContext struct {
	mercureContext

	ctx          context.Context
	documentRoot string
	splitPath    []string
	env          PreparedEnv
	logger       *slog.Logger
	request      *http.Request
	worker       *worker
	server       *Server

	// idle timeout per body read; zero disables it
	requestBodyTimeout time.Duration
	// bytes of the request body read so far, to detect a body shorter than its Content-Length
	requestBodyRead int64

	docURI         string
	pathInfo       string
	scriptName     string
	scriptFilename string
	requestURI     string
	originalURL    *url.URL

	// Whether the final response headers were already sent
	headersWritten bool
	// Whether the request is already closed by us
	isDone bool
	// The client's connection state as of the moment isDone was set. Captured
	// once in closeContext, before close(fc.done): that unblocks the request
	// dispatcher, which lets the handler return, which is itself what cancels
	// request.Context() (see the net/http docs - this happens whether or not
	// the client is actually still connected). Checking clientHasClosed()
	// again after isDone would therefore read true for virtually any write
	// following a normal fastcgi_finish_request(), not just a real abort.
	clientHadClosed bool

	responseWriter    http.ResponseWriter
	handlerParameters any
	handlerReturn     any

	done      chan any
	startedAt time.Time

	pooled bool
	refs   atomic.Int32
}

func acquireContext() *frankenPHPContext {
	fc := contextPool.Get().(*frankenPHPContext)
	fc.pooled = true
	fc.refs.Store(1)
	return fc
}

func (fc *frankenPHPContext) retain() {
	if fc.pooled {
		fc.refs.Add(1)
	}
}

func (fc *frankenPHPContext) release() {
	if !fc.pooled {
		return
	}
	if fc.refs.Add(-1) != 0 {
		return
	}
	// Drain any unread completion signal before returning to the pool.
	select {
	case <-fc.done:
	default:
	}
	done := fc.done
	*fc = frankenPHPContext{
		done:   done,
		pooled: true,
	}
	contextPool.Put(fc)
}

// NewRequestWithContext creates a new FrankenPHP request context.
//
// FrankenPHP does not strip request headers whose name contains an underscore
// or a dot. Because CGI maps dashes to underscores ("Foo-Bar" becomes the
// HTTP_FOO_BAR variable) and PHP maps dots to underscores when registering
// variables ("Foo.Bar" also becomes HTTP_FOO_BAR), a client-supplied "Foo_Bar"
// or "Foo.Bar" header is indistinguishable from the legitimate "Foo-Bar" in
// $_SERVER and can spoof it. This affects any such header an application or
// upstream proxy trusts (forwarded-for, auth, etc.). Drop headers containing
// an underscore or a dot before calling this function, unless you explicitly
// need (and whitelist) them. The Caddy-based server and reverse proxies such
// as nginx (underscores_in_headers off) already do this.
func NewRequestWithContext(r *http.Request, opts ...RequestOption) (*http.Request, error) {
	c := context.WithValue(r.Context(), contextKey, opts)

	return r.WithContext(c), nil
}

func newContextFromRequest(request *http.Request, responseWriter http.ResponseWriter, s *Server, opts ...RequestOption) (*frankenPHPContext, error) {
	return newContextFromRequestWithURL(request, responseWriter, s, nil, "", opts...)
}

// fastRequestURI returns u.RequestURI() without allocating when rawRequestURI
// already holds the exact escaped-path + "?" + raw-query wire form.
func fastRequestURI(u *url.URL, rawRequestURI string) string {
	if rawRequestURI != "" && u.Opaque == "" && u.RawQuery != "" &&
		len(rawRequestURI) == len(u.Path)+1+len(u.RawQuery) &&
		rawRequestURI[len(u.Path)] == '?' &&
		rawRequestURI[:len(u.Path)] == u.Path &&
		rawRequestURI[len(u.Path)+1:] == u.RawQuery &&
		u.EscapedPath() == u.Path {
		return rawRequestURI
	}

	return u.RequestURI()
}

func newContextFromRequestWithURL(request *http.Request, responseWriter http.ResponseWriter, s *Server, originalURL *url.URL, originalRequestURI string, opts ...RequestOption) (*frankenPHPContext, error) {
	fc := acquireContext()
	fc.ctx = request.Context()
	fc.startedAt = time.Now()
	fc.server = s
	fc.splitPath = s.splitPath
	fc.logger = s.logger
	fc.request = request
	fc.documentRoot = s.root
	fc.responseWriter = responseWriter
	if originalURL != nil {
		fc.originalURL = originalURL
		fc.requestURI = fastRequestURI(originalURL, originalRequestURI)
	}

	for _, o := range opts {
		if err := o(fc); err != nil {
			if _, rejected := errors.AsType[ErrRejected](err); rejected {
				fc.reject(err)
			}
			fc.release()

			return nil, err
		}
	}

	// assign a worker directly if it has a request matcher
	matched := false
	if fc.worker == nil {
		for _, w := range s.workersWithRequestMatcher {
			if w.matchRequest(request) {
				fc.worker = w
				matched = true

				break
			}
		}
	}

	// if no originalRequest was passed, use the URI from the actual request
	// when using Caddy's http module, the original unchanged uri will be used here
	// request.URL is often already rewritten to match a PHP script path
	if fc.requestURI == "" {
		fc.requestURI = fastRequestURI(fc.request.URL, fc.request.RequestURI)
	}

	if fc.documentRoot == "" {
		if EmbeddedAppPath != "" {
			fc.documentRoot = EmbeddedAppPath
		} else {
			var err error
			if fc.documentRoot, err = os.Getwd(); err != nil {
				fc.release()
				return nil, err
			}
		}
	}

	if matched {
		fc.scriptFilename = fc.worker.fileName

		// frameworks derive their base URL from SCRIPT_NAME, so keep it for a worker inside the document root
		if rest, ok := strings.CutPrefix(fc.worker.fileName, fc.documentRoot); ok && rest != "" && rest[0] == filepath.Separator {
			fc.scriptName = filepath.ToSlash(rest)
		}

		return fc, nil
	}

	if err := splitCgiPath(fc); err != nil {
		fc.reject(err)
		fc.release()

		return nil, err
	}

	return fc, nil
}

// newWorkerDummyContext creates a context for worker startup
func newWorkerDummyContext(w *worker) (*frankenPHPContext, error) {
	r, err := http.NewRequestWithContext(globalCtx, http.MethodGet, filepath.Base(w.fileName), nil)
	if err != nil {
		return nil, err
	}

	server := w.server
	if server == nil {
		// global worker, not associated with a server
		server = fallbackServer
	}

	fc := &frankenPHPContext{
		done:      make(chan any),
		ctx:       r.Context(),
		server:    server,
		request:   r,
		startedAt: time.Now(),
		// startup output of a scoped worker belongs to its server's logger
		logger: server.logger,
		worker: w,
	}

	for _, o := range w.requestOptions {
		if err := o(fc); err != nil {
			return nil, err
		}
	}

	if fc.requestURI == "" {
		fc.requestURI = r.URL.RequestURI()
	}

	if err := splitCgiPath(fc); err != nil {
		return nil, err
	}

	return fc, nil
}

// newContextFromMessage creates a context from a message (external workers)
func newContextFromMessage(message any, rw http.ResponseWriter, ctx context.Context, w *worker) *frankenPHPContext {
	server := w.server
	if server == nil {
		server = fallbackServer
	}

	if ctx == nil {
		ctx = globalCtx
	}

	return &frankenPHPContext{
		done:              make(chan any),
		startedAt:         time.Now(),
		server:            server,
		worker:            w,
		scriptFilename:    w.fileName,
		logger:            server.logger,
		responseWriter:    rw,
		handlerParameters: message,
		ctx:               ctx,
	}
}

// closeContext sends the response to the client
func (fc *frankenPHPContext) closeContext() {
	if fc.isDone {
		return
	}

	// Snapshot before signaling fc.done: that call is what eventually lets the
	// handler return and cancels request.Context(), so clientHasClosed()
	// must be read before it, not after.
	fc.clientHadClosed = fc.clientHasClosed()
	fc.isDone = true
	if fc.pooled {
		fc.done <- nil
		return
	}
	close(fc.done)
}

// validate checks if the request should be outright rejected
func (fc *frankenPHPContext) validate() error {
	windows := runtime.GOOS == "windows"
	// rewrites drop the escapes that path matchers saw, so the original URL must be checked too
	// an opaque target ("x:admin") has an empty path for routing rules but still becomes REQUEST_URI
	// "?" in the path would end REQUEST_URI early for Phar::webPhar(), which reads the entry up to it
	if fc.request.URL.Opaque != "" ||
		(fc.originalURL != nil && fc.originalURL.Opaque != "") ||
		strings.ContainsAny(fc.request.URL.Path, "\x00?") ||
		escapedPathSelectsAnotherScript(fc.request.URL, fc.splitPath, windows) ||
		(fc.originalURL != nil && escapedPathSelectsAnotherScript(fc.originalURL, fc.splitPath, windows)) {
		fc.reject(ErrInvalidRequestPath)

		return ErrInvalidRequestPath
	}

	contentLengthStr := fc.request.Header.Get("Content-Length")
	if contentLengthStr != "" {
		if contentLength, err := strconv.Atoi(contentLengthStr); err != nil || contentLength < 0 {
			e := fmt.Errorf("%w: %q", ErrInvalidContentLengthHeader, contentLengthStr)

			fc.reject(e)

			return e
		}
	}

	return nil
}

func (fc *frankenPHPContext) clientHasClosed() bool {
	if fc.request == nil {
		return false // not in HTTP context
	}

	// Checking Err avoids allocating the context's Done channel.
	return fc.ctx.Err() != nil
}

// reject sends a response with the given status code and error
func (fc *frankenPHPContext) reject(err error) {
	if fc.isDone {
		return
	}

	re, ok := errors.AsType[ErrRejected](err)
	if !ok {
		// Should never happen
		panic("only instance of ErrRejected can be passed to reject")
	}

	rw := fc.responseWriter
	if rw != nil {
		rw.WriteHeader(re.status)
		_, _ = rw.Write([]byte(err.Error()))

		if f, ok := rw.(http.Flusher); ok {
			f.Flush()
		}
	}

	fc.closeContext()
}
