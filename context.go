package frankenphp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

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
	// once in closeContext, before signaling completion. This unblocks the request
	// dispatcher, which lets the handler return, which is itself what cancels
	// request.Context() (see the net/http docs - this happens whether or not
	// the client is actually still connected). Checking clientHasClosed()
	// again after isDone would therefore read true for virtually any write
	// following a normal fastcgi_finish_request(), not just a real abort.
	clientHadClosed bool

	responseWriter    http.ResponseWriter
	handlerParameters any
	handlerReturn     any

	// Links in the list of outstanding offers, protected by requestQueue.mu.
	prev, next *frankenPHPContext
	dispatch   *dispatchConfig
	queueWait  chan any // signalled at pickup for scalable pools, at completion otherwise
	completion sync.WaitGroup

	done      chan any
	startedAt time.Time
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

// markEarlyData adds "Early-Data: 1" to requests sent before the end of the TLS handshake, as RFC 8470 requires from gateways:
// they can be replayed, and over HTTP/3 the client has not proven that it owns its address.
func markEarlyData(request *http.Request) *http.Request {
	if request.TLS == nil || request.TLS.HandshakeComplete {
		return request
	}

	r := *request
	r.Header = make(http.Header, len(request.Header)+1)
	maps.Copy(r.Header, request.Header)
	r.Header["Early-Data"] = []string{"1"}

	return &r
}

func newContextFromRequest(request *http.Request, responseWriter http.ResponseWriter, s *Server, opts ...RequestOption) (*frankenPHPContext, error) {
	request = markEarlyData(request)
	fc := &frankenPHPContext{
		ctx:            request.Context(),
		startedAt:      time.Now(),
		server:         s,
		splitPath:      s.splitPath,
		logger:         s.logger,
		request:        request,
		documentRoot:   s.root,
		responseWriter: responseWriter,
	}

	for _, o := range opts {
		if err := o(fc); err != nil {
			if _, rejected := errors.AsType[ErrRejected](err); rejected {
				fc.reject(err)
			}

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
		fc.requestURI = fc.request.URL.RequestURI()
	}

	if fc.documentRoot == "" {
		if EmbeddedAppPath != "" {
			fc.documentRoot = EmbeddedAppPath
		} else {
			var err error
			if fc.documentRoot, err = os.Getwd(); err != nil {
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

	fc := &frankenPHPContext{
		done:      make(chan any),
		ctx:       r.Context(),
		server:    w.server,
		request:   r,
		startedAt: time.Now(),
		// startup output of a scoped worker belongs to its server's logger
		logger: w.server.logger,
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
	if ctx == nil {
		ctx = globalCtx
	}

	return &frankenPHPContext{
		done:              make(chan any),
		startedAt:         time.Now(),
		server:            w.server,
		worker:            w,
		scriptFilename:    w.fileName,
		logger:            w.server.logger,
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

	// Snapshot before signaling completion. That lets the
	// handler return and cancels request.Context(), so clientHasClosed()
	// must be read before it, not after.
	fc.clientHadClosed = fc.clientHasClosed()
	if fc.done != nil {
		close(fc.done)
	} else if fc.dispatch != nil {
		fc.completion.Done()
	}
	fc.isDone = true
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
