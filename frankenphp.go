// Package frankenphp embeds PHP in Go projects and provides a SAPI for net/http.
//
// This is the core of the [FrankenPHP app server], and can be used in any Go program.
//
// [FrankenPHP app server]: https://frankenphp.dev
package frankenphp

// Use PHP includes corresponding to your PHP installation by running:
//
//   export CGO_CFLAGS=$(php-config --includes)
//   export CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
//
// We also set these flags for hardening: https://github.com/docker-library/php/blob/master/8.2/bookworm/zts/Dockerfile#L57-L59

// #include <stdlib.h>
// #include <stdint.h>
// #include "frankenphp.h"
// #include <php_variables.h>
// #include <zend_llist.h>
// #include <SAPI.h>
import "C"
import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/textproto"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
	// debug on Linux
	// _ "github.com/ianlancetaylor/cgosymbolizer"
)

type contextKeyStruct struct{}

var (
	ErrInvalidRequest     = errors.New("not a FrankenPHP request")
	ErrAlreadyStarted     = errors.New("FrankenPHP is already started")
	ErrInvalidPHPVersion  = errors.New("FrankenPHP is only compatible with PHP 8.2+")
	ErrZendSignals        = errors.New(`FrankenPHP is not compatible with Zend Signals, recompile PHP with the "--disable-zend-signals" configuration option`)
	ErrMainThreadCreation = errors.New("error creating the main thread")
	ErrThreadCreation     = errors.New("error creating a PHP thread")
	ErrScriptExecution    = errors.New("error during PHP script execution")
	ErrNotRunning         = errors.New("server is not registered, you must first call frankenphp.Init() with the WithServer() option")

	ErrInvalidRequestPath         = ErrRejected{"invalid request path", http.StatusBadRequest}
	ErrInvalidScriptPath          = ErrRejected{"invalid script path", http.StatusNotFound}
	ErrInvalidContentLengthHeader = ErrRejected{"invalid Content-Length header", http.StatusBadRequest}
	ErrMaxWaitTimeExceeded        = ErrRejected{"maximum request handling time exceeded", http.StatusServiceUnavailable}
	ErrRequestBodyTooLarge        = ErrRejected{"request body too large", http.StatusRequestEntityTooLarge}
	ErrRequestBodyIncomplete      = ErrRejected{"request body incomplete", http.StatusBadRequest}
	ErrRequestBodyTimeout         = ErrRejected{"request body read timeout", http.StatusRequestTimeout}

	contextKey   = contextKeyStruct{}
	serverHeader = []string{"FrankenPHP"}

	isRunning        atomic.Bool
	onServerShutdown []func()

	// Set default values to make Shutdown() idempotent
	startupMu    sync.Mutex
	globalCtx    = context.Background()
	globalLogger = slog.Default()

	metrics Metrics = nullMetrics{}

	// atomic: read by in-flight requests while a reload may rewrite it
	maxWaitTime          atomic.Int64
	maxRequestsPerThread int

	hotReloadEnabled bool
)

type ErrRejected struct {
	message string
	status  int
}

func (e ErrRejected) Error() string {
	return e.message
}

type syslogLevel int

const (
	syslogLevelEmerg  syslogLevel = iota // system is unusable
	syslogLevelAlert                     // action must be taken immediately
	syslogLevelCrit                      // critical conditions
	syslogLevelErr                       // error conditions
	syslogLevelWarn                      // warning conditions
	syslogLevelNotice                    // normal but significant condition
	syslogLevelInfo                      // informational
	syslogLevelDebug                     // debug-level messages
)

func (l syslogLevel) String() string {
	switch l {
	case syslogLevelEmerg:
		return "emerg"
	case syslogLevelAlert:
		return "alert"
	case syslogLevelCrit:
		return "crit"
	case syslogLevelErr:
		return "err"
	case syslogLevelWarn:
		return "warning"
	case syslogLevelNotice:
		return "notice"
	case syslogLevelDebug:
		return "debug"
	default:
		return "info"
	}
}

type PHPVersion struct {
	MajorVersion   int
	MinorVersion   int
	ReleaseVersion int
	ExtraVersion   string
	Version        string
	VersionID      int
}

type PHPConfig struct {
	Version                PHPVersion
	ZTS                    bool
	ZendSignals            bool
	ZendMaxExecutionTimers bool
}

// EXPERIMENTAL: PHPThread exposes a PHP thread's request context.
type PHPThread struct {
	Request *http.Request
	thread  *phpThread
}

// EXPERIMENTAL: IsRequestDone determines whether the request associated with the PHPThread has been closed.
func (p *PHPThread) IsRequestDone() bool {
	fc := p.thread.currentContext()

	return fc == nil || fc.isDone
}

// EXPERIMENTAL: Pin pins a Go object, preventing it from being moved or freed by the garbage
// collector until the Pinner.Unpin method has been called.
func (p *PHPThread) Pin(pointer any) {
	p.thread.Pin(pointer)
}

// EXPERIMENTAL: Thread retrieves a PHP thread by its index.
// Returns nil and false if the system is not running or no thread exists at the given index.
func Thread(index uint) (*PHPThread, bool) {
	if !isRunning.Load() {
		return nil, false
	}

	phpThreadsMu.RLock()
	defer phpThreadsMu.RUnlock()

	if index >= uint(len(phpThreads)) {
		return nil, false
	}

	thread := phpThreads[index]
	if thread == nil {
		return nil, false
	}

	fc := thread.currentContext()
	var request *http.Request
	if fc != nil {
		request = fc.request
	}

	return &PHPThread{request, thread}, true
}

// Version returns infos about the PHP version.
func Version() PHPVersion {
	cVersion := C.frankenphp_get_version()

	return PHPVersion{
		int(cVersion.major_version),
		int(cVersion.minor_version),
		int(cVersion.release_version),
		C.GoString(cVersion.extra_version),
		C.GoString(cVersion.version),
		int(cVersion.version_id),
	}
}

func Config() PHPConfig {
	cConfig := C.frankenphp_get_config()

	return PHPConfig{
		Version:                Version(),
		ZTS:                    bool(cConfig.zts),
		ZendSignals:            bool(cConfig.zend_signals),
		ZendMaxExecutionTimers: bool(cConfig.zend_max_execution_timers),
	}
}

// checkPHPConfig rejects the PHP builds FrankenPHP cannot run on
func checkPHPConfig(config PHPConfig) error {
	if config.Version.MajorVersion < 8 || (config.Version.MajorVersion == 8 && config.Version.MinorVersion < 2) {
		return ErrInvalidPHPVersion
	}

	// FrankenPHP never calls zend_signal_startup(), so in ZTS the ini entries
	// of the signal globals overwrite the TSRM entry of each thread
	if config.ZTS && config.ZendSignals {
		return ErrZendSignals
	}

	return nil
}

func calculateMaxThreads(opt *opt) (numWorkers int, _ error) {
	maxProcs := runtime.GOMAXPROCS(0) * 2
	maxThreadsFromWorkers := 0

	for i, w := range opt.workers {
		if w.num <= 0 {
			// https://github.com/php/frankenphp/issues/126
			opt.workers[i].num = maxProcs
		}
		numWorkers += opt.workers[i].num

		if w.maxThreads > 0 {
			if w.maxThreads < w.num {
				return 0, fmt.Errorf("worker max_threads (%d) must be greater or equal to worker num (%d) (%q)", w.maxThreads, w.num, w.fileName)
			}

			if w.maxThreads > opt.maxThreads && opt.maxThreads > 0 {
				return 0, fmt.Errorf("worker max_threads (%d) cannot be greater than total max_threads (%d) (%q)", w.maxThreads, opt.maxThreads, w.fileName)
			}

			maxThreadsFromWorkers += w.maxThreads - w.num
		}
	}

	// num_threads counts the threads serving the requests no worker serves:
	// the worker threads come on top of it, so raising a worker's num never
	// takes capacity away from the rest of the site
	if opt.numThreads > 0 {
		opt.numThreads += numWorkers
	}

	numThreadsIsSet := opt.numThreads > 0
	maxThreadsIsSet := opt.maxThreads != 0
	maxThreadsIsAuto := opt.maxThreads < 0 // maxthreads < 0 signifies auto mode (see phpmaintread.go)

	// if max_threads is only defined in workers, scale up to the sum of all worker max_threads
	if !maxThreadsIsSet && maxThreadsFromWorkers > 0 {
		maxThreadsIsSet = true
		if numThreadsIsSet {
			opt.maxThreads = opt.numThreads + maxThreadsFromWorkers
		} else {
			opt.maxThreads = numWorkers + 1 + maxThreadsFromWorkers
		}
	}

	if numThreadsIsSet && !maxThreadsIsSet {
		opt.maxThreads = opt.numThreads

		return numWorkers, nil
	}

	if maxThreadsIsSet && !numThreadsIsSet {
		opt.numThreads = numWorkers + 1
		if !maxThreadsIsAuto && opt.numThreads > opt.maxThreads {
			return 0, fmt.Errorf("max_threads (%d) must be greater than the number of worker threads (%d)", opt.maxThreads, numWorkers)
		}

		return numWorkers, nil
	}

	if !numThreadsIsSet {
		// default: what is left of 2x the CPUs once the workers have their
		// threads, and one thread at the very least
		if numWorkers >= maxProcs {
			opt.numThreads = numWorkers + 1
		} else {
			opt.numThreads = maxProcs
		}
		opt.maxThreads = opt.numThreads

		return numWorkers, nil
	}

	// both num_threads and max_threads are set
	if !maxThreadsIsAuto && opt.maxThreads < opt.numThreads {
		if numWorkers > 0 {
			return 0, fmt.Errorf("max_threads (%d) must be greater than or equal to num_threads (%d) plus the worker threads (%d)", opt.maxThreads, opt.numThreads-numWorkers, numWorkers)
		}

		return 0, fmt.Errorf("max_threads (%d) must be greater than or equal to num_threads (%d)", opt.maxThreads, opt.numThreads)
	}

	return numWorkers, nil
}

// Validate reports whether Init() would accept a configuration, without
// starting anything: the thread budget, the worker files, and the names and
// scopes workers may take. A host replacing a running configuration should
// call it before stopping the one in place, since Init() only reports these
// errors once the previous runtime is gone.
func Validate(options ...Option) error {
	opt := &opt{}
	for _, o := range options {
		if err := o(opt); err != nil {
			return err
		}
	}

	if _, err := calculateMaxThreads(opt); err != nil {
		return err
	}

	if err := validateWatchers(opt); err != nil {
		return err
	}

	takenNames := make(map[string]bool, len(opt.workers))
	takenPaths := make(map[*Server]map[string]bool, 1)
	nameTaken := func(name string) bool { return takenNames[name] }
	pathTaken := func(server *Server, path string) bool { return takenPaths[server][path] }
	for _, w := range opt.workers {
		w, err := resolveWorkerFile(w)
		if err != nil {
			return err
		}

		if err := checkWorkerDeclaration(w, nameTaken, pathTaken); err != nil {
			return err
		}

		takenNames[w.name] = true
		if w.matchRequest == nil {
			if takenPaths[w.server] == nil {
				takenPaths[w.server] = make(map[string]bool)
			}
			takenPaths[w.server][w.fileName] = true
		}
	}

	return nil
}

// Init starts the PHP runtime and the configured workers.
func Init(options ...Option) error {
	if !isRunning.CompareAndSwap(false, true) {
		return ErrAlreadyStarted
	}

	startupMu.Lock()
	defer unlockStartup()

	// Ignore all SIGPIPE signals to prevent weird issues with systemd: https://github.com/php/frankenphp/issues/1020
	// Docker/Moby has a similar hack: https://github.com/moby/moby/blob/d828b032a87606ae34267e349bf7f7ccb1f6495a/cmd/dockerd/docker.go#L87-L90
	signal.Ignore(syscall.SIGPIPE)

	registerExtensions()

	opt := &opt{}
	for _, o := range options {
		if err := o(opt); err != nil {
			shutdown()
			return err
		}
	}

	if opt.ctx != nil {
		globalCtx = opt.ctx
		opt.ctx = nil
	}

	if opt.logger != nil {
		globalLogger = opt.logger
		opt.logger = nil
	}

	if opt.metrics != nil {
		metrics = opt.metrics
	}

	maxWaitTime.Store(int64(opt.maxWaitTime))
	maxRequestsPerThread = opt.maxRequests

	if opt.maxIdleTime > 0 {
		maxIdleTime = opt.maxIdleTime
	}

	registerServers(opt.servers)

	workerThreadCount, err := calculateMaxThreads(opt)
	if err != nil {
		shutdown()
		return err
	}

	metrics.TotalThreads(opt.numThreads)
	for _, w := range opt.workers {
		metrics.TotalWorkers(w.name, w.num)
	}

	config := Config()

	if err := checkPHPConfig(config); err != nil {
		shutdown()

		return err
	}

	if config.ZTS {
		if !config.ZendMaxExecutionTimers && runtime.GOOS == "linux" {
			if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
				globalLogger.LogAttrs(globalCtx, slog.LevelWarn, `Zend Max Execution Timers are not enabled, timeouts (e.g. "max_execution_time") are disabled, recompile PHP with the "--enable-zend-max-execution-timers" configuration option to fix this issue`)
			}
		}
	} else {
		opt.numThreads = 1

		if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
			globalLogger.LogAttrs(globalCtx, slog.LevelWarn, `ZTS is not enabled, only 1 thread will be available, recompile PHP using the "--enable-zts" configuration option or performance will be degraded`)
		}
	}

	hotReloadEnabled = opt.hasHotReload()

	mainThread, err := initPHPThreads(opt.numThreads, opt.maxThreads, opt.phpIni)
	if err != nil {
		shutdown()
		return err
	}

	numRegularThreads = opt.numThreads - workerThreadCount
	regularThreadMu.Lock()
	regularThreads = make([]*phpThread, 0, numRegularThreads)
	publishRegularThreadsLocked()
	regularThreadMu.Unlock()
	for range numRegularThreads {
		convertToRegularThread(getInactivePHPThread())
	}

	if err := initWorkers(opt.workers); err != nil {
		shutdown()

		return err
	}

	if err := initWatchers(opt); err != nil {
		shutdown()
		return err
	}

	initAutoScaling(mainThread)

	// only now that the workers and threads are up may requests reach a server
	activateServers()

	if globalLogger.Enabled(globalCtx, slog.LevelInfo) {
		globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "FrankenPHP started 🐘", slog.String("php_version", Version().Version), slog.Int("total_threads", mainThread.numThreads), slog.Int("worker_threads", workerThreadCount), slog.Int("max_threads", mainThread.maxThreads), slog.Int("max_requests", maxRequestsPerThread))

		if EmbeddedAppPath != "" {
			globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "embedded PHP app 📦", slog.String("path", EmbeddedAppPath))
		}
	}

	// register the startup/shutdown hooks (mainly useful for extensions)
	onServerShutdown = nil
	for _, w := range opt.workers {
		if w.onServerStartup != nil {
			w.onServerStartup()
		}
		if w.onServerShutdown != nil {
			onServerShutdown = append(onServerShutdown, w.onServerShutdown)
		}
	}

	return nil
}

// Shutdown stops the workers and the PHP runtime.
func Shutdown() {
	if !isRunning.Load() {
		return
	}

	startupMu.Lock()
	shutdown()
	startupMu.Unlock()
}

// shutdown without any locking (for internal use)
func shutdown() {
	// call the shutdown hooks (mainly useful for extensions)
	for _, fn := range onServerShutdown {
		fn()
	}

	// after the hooks, which may still send messages: draining threads would leave later ones waiting
	for _, w := range workers {
		w.stopped.Store(true)
	}

	drainWatchers()
	drainPHPThreads()
	unregisterServers()

	metrics.Shutdown()

	isRunning.Store(false)
	if globalLogger.Enabled(globalCtx, slog.LevelDebug) {
		globalLogger.LogAttrs(globalCtx, slog.LevelDebug, "FrankenPHP shut down")
	}

	resetGlobals()
}

// ServeHTTP executes a PHP script according to the given context.
func ServeHTTP(responseWriter http.ResponseWriter, request *http.Request) error {
	ctx := request.Context()
	opts, ok := ctx.Value(contextKey).([]RequestOption)

	if !ok {
		return ErrInvalidRequest
	}

	return fallbackServer.ServeHTTP(responseWriter, request, opts...)
}

//export go_ub_write
func go_ub_write(threadIndex C.uintptr_t, cBuf *C.char, length C.size_t) (C.size_t, C.bool) {
	thread := phpThreads[threadIndex]
	fc := thread.handler.frankenPHPContext()

	if fc.isDone {
		// The request already finished (e.g. via fastcgi_finish_request()), so
		// the responseWriter may no longer be safe to write to (see #2535):
		// discard the write, but still report a genuine client disconnect via
		// fc.clientHadClosed rather than hardcoding "aborted". Otherwise
		// frankenphp_ub_write() calls php_handle_aborted_connection() for a
		// request that finished normally, which marks connection_status() as
		// aborted and, when ignore_user_abort is off (the default outside
		// worker mode), bails out the rest of the script.
		//
		// This must be the cached fc.clientHadClosed, not a fresh
		// fc.clientHasClosed() call: request.Context() gets canceled as soon
		// as the handler returns (standard net/http behavior, independent of
		// whether the client is still connected), and the handler returns as
		// a direct consequence of isDone becoming true. A fresh check here
		// would read true for virtually every write after a normal
		// fastcgi_finish_request(), reintroducing the original bug.
		return C.size_t(length), C.bool(fc.clientHadClosed)
	}

	if fc.responseWriter == nil {
		if fc.logger.Enabled(fc.ctx, slog.LevelInfo) {
			message := string(unsafe.Slice((*byte)(unsafe.Pointer(cBuf)), length))
			fc.logger.LogAttrs(fc.ctx, slog.LevelInfo, message)
		}
		return length, C.bool(fc.clientHasClosed())
	}

	i, e := fc.responseWriter.Write(unsafe.Slice((*byte)(unsafe.Pointer(cBuf)), length))
	if e != nil && fc.logger.Enabled(fc.ctx, slog.LevelDebug) {
		fc.logger.LogAttrs(fc.ctx, slog.LevelDebug, "write error", slog.Any("error", e))
	}

	return C.size_t(i), C.bool(fc.clientHasClosed())
}

//export go_apache_request_headers
func go_apache_request_headers(threadIndex C.uintptr_t) (*C.go_string, C.size_t) {
	thread := phpThreads[threadIndex]
	fc := thread.handler.frankenPHPContext()

	if fc.responseWriter == nil {
		// worker mode, not handling a request

		if fc.logger.Enabled(fc.ctx, slog.LevelDebug) {
			fc.logger.LogAttrs(fc.ctx, slog.LevelDebug, "apache_request_headers() called in non-HTTP context", slog.String("worker", fc.worker.name))
		}

		return nil, 0
	}

	headers := make([]C.go_string, 0, (len(fc.request.Header)+1)*2)

	if fc.request.Host != "" {
		hd := unsafe.StringData(fc.request.Host)
		thread.Pin(hd)

		headers = append(
			headers,
			C.go_string{C.size_t(len("Host")), toUnsafeChar("Host")},
			C.go_string{C.size_t(len(fc.request.Host)), (*C.char)(unsafe.Pointer(hd))},
		)
	}

	for field, val := range fc.request.Header {
		if field == "Host" {
			continue
		}

		fd := unsafe.StringData(field)
		thread.Pin(fd)

		cv := strings.Join(val, ", ")
		vd := unsafe.StringData(cv)
		thread.Pin(vd)

		headers = append(
			headers,
			C.go_string{C.size_t(len(field)), (*C.char)(unsafe.Pointer(fd))},
			C.go_string{C.size_t(len(cv)), (*C.char)(unsafe.Pointer(vd))},
		)
	}

	sd := unsafe.SliceData(headers)
	thread.Pin(sd)

	return sd, C.size_t(len(headers) / 2)
}

func addHeader(fc *frankenPHPContext, hdr http.Header, h *C.sapi_header_struct, slab *[]string) {
	key, val, canonical := splitRawHeaderCanonical(h.header, int(h.header_len))
	if key == "" {
		if fc.logger.Enabled(fc.ctx, slog.LevelDebug) {
			fc.logger.LogAttrs(fc.ctx, slog.LevelDebug, "invalid header", slog.String("header", C.GoStringN(h.header, C.int(h.header_len))))
		}

		return
	}
	if !canonical {
		key = textproto.CanonicalMIMEHeaderKey(key)
	}
	if hdr[key] == nil && slab != nil && len(*slab) > 0 {
		// Use a 3-index slice of cap 1 so a second header with the same key
		// (or downstream Header.Add) allocates independently without
		// overwriting adjacent slots in the slab.
		s := (*slab)[:1:1]
		s[0] = val
		*slab = (*slab)[1:]
		hdr[key] = s
		return
	}
	hdr[key] = append(hdr[key], val)
}

// split the raw header coming from C with minimal allocations
func splitRawHeader(rawHeader *C.char, length int) (string, string) {
	buf := unsafe.Slice((*byte)(unsafe.Pointer(rawHeader)), length)

	// Search for the colon in 'Header-Key: value'
	i := bytes.IndexByte(buf, ':')
	if i < 0 {
		return "", "" // No colon found, invalid header
	}

	var headerKey string
	if k, ok := internCanonicalHeaderKey(buf[:i]); ok {
		headerKey = k
	} else if i > 0 {
		headerKey = C.GoStringN(rawHeader, C.int(i))
	}

	// skip whitespaces after the colon
	j := i + 1
	for j < length && buf[j] == ' ' {
		j++
	}

	// anything left is the header value
	var headerValue string
	if v, ok := internCommonHeaderValue(buf[j:length]); ok {
		headerValue = v
	} else {
		valuePtr := (*C.char)(unsafe.Add(unsafe.Pointer(rawHeader), j))
		headerValue = C.GoStringN(valuePtr, C.int(length-j))
	}

	return headerKey, headerValue
}

// splitRawHeaderCanonical parses a raw SAPI header and returns canonical=true
// when key is already in textproto.CanonicalMIMEHeaderKey form.
func splitRawHeaderCanonical(rawHeader *C.char, length int) (string, string, bool) {
	buf := unsafe.Slice((*byte)(unsafe.Pointer(rawHeader)), length)

	i := bytes.IndexByte(buf, ':')
	if i <= 0 {
		return "", "", false
	}

	headerKey, canonical := internCommonHeaderKeyFold(buf[:i])
	if !canonical {
		headerKey = C.GoStringN(rawHeader, C.int(i))
	}

	j := i + 1
	for j < length && buf[j] == ' ' {
		j++
	}

	var headerValue string
	if v, ok := internCommonHeaderValue(buf[j:length]); ok {
		headerValue = v
	} else {
		valuePtr := (*C.char)(unsafe.Add(unsafe.Pointer(rawHeader), j))
		headerValue = C.GoStringN(valuePtr, C.int(length-j))
	}

	return headerKey, headerValue, canonical
}

//export go_write_headers
func go_write_headers(threadIndex C.uintptr_t, status C.int, headers *C.zend_llist) C.bool {
	thread := phpThreads[threadIndex]
	fc := thread.handler.frankenPHPContext()
	if fc == nil {
		return C.bool(false)
	}

	if fc.isDone {
		return C.bool(false)
	}

	if fc.responseWriter == nil {
		// probably starting a worker script, pretend we wrote headers so PHP still calls ub_write
		return C.bool(true)
	}

	hdr := fc.responseWriter.Header()
	var slab []string
	if n := int(headers.count); n > 0 {
		slab = make([]string, n)
	}
	current := headers.head
	for current != nil {
		h := (*C.sapi_header_struct)(unsafe.Pointer(&(current.data)))

		addHeader(fc, hdr, h, &slab)
		current = current.next
	}

	goStatus := int(status)

	// go panics on invalid status code
	// https://github.com/golang/go/blob/9b8742f2e79438b9442afa4c0a0139d3937ea33f/src/net/http/server.go#L1162
	if goStatus < 100 || goStatus > 999 {

		if fc.logger.Enabled(fc.ctx, slog.LevelWarn) {
			fc.logger.LogAttrs(fc.ctx, slog.LevelWarn, "Invalid response status code", slog.Int("status_code", goStatus))
		}

		goStatus = 500
	}

	fc.responseWriter.WriteHeader(goStatus)
	fc.headersWritten = goStatus >= 200

	if goStatus < 200 {
		// Clear headers, it's not automatically done by ResponseWriter.WriteHeader() for 1xx responses
		h := fc.responseWriter.Header()
		for k := range h {
			delete(h, k)
		}
	}

	return C.bool(true)
}

type rwUnwrapper interface {
	Unwrap() http.ResponseWriter
}

type rwReadDeadliner interface {
	SetReadDeadline(time.Time) error
}

func unwrapReadDeadliner(rw http.ResponseWriter) rwReadDeadliner {
	for {
		if d, ok := rw.(rwReadDeadliner); ok {
			return d
		}
		u, ok := rw.(rwUnwrapper)
		if !ok {
			return nil
		}
		rw = u.Unwrap()
	}
}

func flushResponseWriter(rw http.ResponseWriter) error {
	for {
		switch f := rw.(type) {
		case http.Flusher:
			f.Flush()
			return nil
		case interface{ FlushError() error }:
			return f.FlushError()
		case rwUnwrapper:
			rw = f.Unwrap()
		default:
			return http.ErrNotSupported
		}
	}
}

//export go_sapi_flush
func go_sapi_flush(threadIndex C.uintptr_t) bool {
	thread := phpThreads[threadIndex]
	fc := thread.handler.frankenPHPContext()
	if fc == nil {
		return false
	}

	if fc.responseWriter == nil {
		return false
	}

	if fc.isDone {
		return fc.clientHadClosed
	}

	if fc.clientHasClosed() {
		return true
	}

	err := flushResponseWriter(fc.responseWriter)
	if err == nil {
		return false
	}

	if errors.Is(err, http.ErrNotSupported) {
		if globalLogger.Enabled(fc.ctx, slog.LevelWarn) {
			globalLogger.LogAttrs(fc.ctx, slog.LevelWarn, "the current responseWriter is not a flusher, if you are not using a custom build, please report this issue", slog.Any("error", err))
		}
	} else if globalLogger.Enabled(fc.ctx, slog.LevelDebug) {
		globalLogger.LogAttrs(fc.ctx, slog.LevelDebug, "flush error", slog.Any("error", err))
	}

	return false
}

var (
	trackReadPostCalls atomic.Bool
	readPostCallCount  atomic.Int64
)

//export go_read_post
func go_read_post(threadIndex C.uintptr_t, cBuf *C.char, countBytes C.size_t) (readBytes C.size_t, readError C.frankenphp_read_post_error) {
	if trackReadPostCalls.Load() {
		readPostCallCount.Add(1)
	}

	fc := phpThreads[threadIndex].handler.frankenPHPContext()

	// net/http forbids reading the body after the handler returns; body wrappers may touch the dead stream
	if fc.responseWriter == nil || fc.isDone {
		return 0, C.FRANKENPHP_READ_POST_OK
	}

	var rd rwReadDeadliner
	if fc.requestBodyTimeout > 0 {
		rd = unwrapReadDeadliner(fc.responseWriter)
	}

	p := unsafe.Slice((*byte)(unsafe.Pointer(cBuf)), countBytes)
	var err error
	if fc.request.Body == nil {
		err = io.EOF
	}
	for readBytes < countBytes && err == nil {
		if rd != nil {
			// reset before each read: bound a stall, not a steady upload
			_ = rd.SetReadDeadline(time.Now().Add(fc.requestBodyTimeout))
		}

		var n int
		n, err = fc.request.Body.Read(p[readBytes:])
		readBytes += C.size_t(n)
	}

	fc.requestBodyRead += int64(readBytes)
	// some transports (HTTP/3) end a body shorter than its Content-Length without an error
	if errors.Is(err, io.EOF) && fc.requestBodyRead < fc.request.ContentLength {
		err = io.ErrUnexpectedEOF
	}

	// an expired deadline must stay: net/http drains the unread body before writing the response
	if rd != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		_ = rd.SetReadDeadline(time.Time{})
	}

	// PHP can't see read errors: fail the request rather than expose a truncated body.
	// io.EOF is the only normal end; a body cut short (client gone, read deadline, malformed
	// chunked encoding, HTTP/2 stream reset) surfaces as any other error.
	if err != nil && !errors.Is(err, io.EOF) {
		rejection := ErrRequestBodyIncomplete
		readError = C.FRANKENPHP_READ_POST_INCOMPLETE
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			rejection = ErrRequestBodyTooLarge
			readError = C.FRANKENPHP_READ_POST_TOO_LARGE
		} else if errors.Is(err, os.ErrDeadlineExceeded) {
			rejection = ErrRequestBodyTimeout
		}

		if fc.logger.Enabled(fc.ctx, slog.LevelDebug) {
			fc.logger.LogAttrs(fc.ctx, slog.LevelDebug, "request body read failed", slog.Any("error", err))
		}

		if !fc.headersWritten {
			fc.reject(rejection)
		}
	}

	return
}

func copyCookiesCString(thread *phpThread, request *http.Request) *C.char {
	if request == nil {
		return nil
	}

	cookies := request.Header["Cookie"]
	if len(cookies) == 0 {
		return nil
	}

	var cookie string
	if len(cookies) == 1 {
		cookie = cookies[0]
	} else {
		cookie = strings.Join(cookies, "; ")
	}
	if cookie == "" {
		return nil
	}

	// remove potential null bytes
	if strings.IndexByte(cookie, 0) >= 0 {
		cookie = strings.ReplaceAll(cookie, "\x00", "")
	}

	return thread.copyCString(cookie)
}

//export go_read_cookies
func go_read_cookies(threadIndex C.uintptr_t) *C.char {
	thread := phpThreads[threadIndex]
	return copyCookiesCString(thread, thread.handler.frankenPHPContext().request)
}

// getLogger returns the logger and context safely even if phpThreads have not been created yet
func getLogger(threadIndex C.uintptr_t) (*slog.Logger, context.Context) {
	if threadIndex >= C.uintptr_t(len(phpThreads)) {
		return globalLogger, globalCtx
	}

	thread := phpThreads[threadIndex]
	if thread == nil || thread.handler == nil {
		return globalLogger, globalCtx
	}

	fc := thread.handler.frankenPHPContext()
	if fc == nil {
		return globalLogger, globalCtx
	}

	// logger and context must always be defined on fc
	return fc.logger, fc.ctx
}

//export go_log
func go_log(threadIndex C.uintptr_t, message *C.char, level C.int) {
	logger, ctx := getLogger(threadIndex)

	le := syslogLevelInfo
	if level >= C.int(syslogLevelEmerg) && level <= C.int(syslogLevelDebug) {
		le = syslogLevel(level)
	}

	var slogLevel slog.Level
	switch le {
	case syslogLevelEmerg, syslogLevelAlert, syslogLevelCrit, syslogLevelErr:
		slogLevel = slog.LevelError
	case syslogLevelWarn:
		slogLevel = slog.LevelWarn
	case syslogLevelDebug:
		slogLevel = slog.LevelDebug
	default:
		slogLevel = slog.LevelInfo
	}

	if !logger.Enabled(ctx, slogLevel) {
		return
	}

	logger.LogAttrs(ctx, slogLevel, C.GoString(message), slog.String("syslog_level", le.String()))
}

//export go_log_attrs
func go_log_attrs(threadIndex C.uintptr_t, message *C.zend_string, cLevel C.zend_long, cAttrs *C.zval) *C.char {
	logger, ctx := getLogger(threadIndex)

	level := slog.Level(cLevel)

	if !logger.Enabled(ctx, level) {
		return nil
	}

	var attrs map[string]any

	if cAttrs != nil {
		var err error
		if attrs, err = GoMap[any](unsafe.Pointer(*(**C.zend_array)(unsafe.Pointer(&cAttrs.value[0])))); err != nil {
			// PHP exception message.
			return C.CString("Failed to log message: converting attrs: " + err.Error())
		}
	}

	logger.LogAttrs(ctx, level, GoString(unsafe.Pointer(message)), mapToAttr(attrs)...)

	return nil
}

func mapToAttr(input map[string]any) []slog.Attr {
	out := make([]slog.Attr, 0, len(input))

	for key, val := range input {
		out = append(out, slog.Any(key, val))
	}

	return out
}

//export go_is_context_done
func go_is_context_done(threadIndex C.uintptr_t) C.bool {
	return C.bool(phpThreads[threadIndex].handler.frankenPHPContext().isDone)
}

//export go_schedule_opcache_reset
func go_schedule_opcache_reset(threadIndex C.uintptr_t) {
	go RestartWorkers()
}

// opcacheRestartHook tells whether this build reports the restarts opcache
// schedules on its own: PHP 8.4 brought the hook, and only ZTS builds are
// exposed to them
var opcacheRestartHook = C.FRANKENPHP_OPCACHE_RESTART_HOOK != 0

// Restart reasons opcache reports to the hook, in the order of
// zend_accel_restart_reason (ext/opcache/ZendAccelerator.h), named like the
// counters of opcache_get_status()
var opcacheRestartReasons = [...]string{"oom", "hash", "manual"}

//export go_opcache_restart_scheduled
func go_opcache_restart_scheduled(reason C.int) {
	opcacheRestartScheduled(int(reason))
}

func opcacheRestartScheduled(reason int) {
	reasonText := "unknown"
	if reason >= 0 && reason < len(opcacheRestartReasons) {
		reasonText = opcacheRestartReasons[reason]
	}

	if m, ok := metrics.(OpcacheMetrics); ok {
		m.OpcacheRestart(reasonText)
	}

	if !globalLogger.Enabled(globalCtx, slog.LevelWarn) {
		return
	}

	// written synchronously, under opcache's lock: a line deferred to a
	// goroutine is lost if the restart crashes the process
	globalLogger.LogAttrs(globalCtx, slog.LevelWarn,
		"opcache restart scheduled, caching stops until the next request start carries it out while other threads may still reference the old memory: raise opcache.memory_consumption, opcache.max_accelerated_files or opcache.max_wasted_percentage",
		slog.String("reason", reasonText),
	)
}

func convertArgs(args []string) (C.int, []*C.char) {
	argc := C.int(len(args))
	argv := make([]*C.char, argc)
	for i, arg := range args {
		argv[i] = C.CString(arg)
	}
	return argc, argv
}

func freeArgs(argv []*C.char) {
	for _, arg := range argv {
		C.free(unsafe.Pointer(arg))
	}
}

func timeoutChan(timeout time.Duration) <-chan time.Time {
	if timeout == 0 {
		return nil
	}

	return time.After(timeout)
}

func resetGlobals() {
	globalCtx = context.Background()
	globalLogger = slog.Default()
	workers = nil
	workersByName = nil
	globalWorkersByPath = nil
	servers = nil
	watcherIsEnabled = false
	hotReloadEnabled = false
	maxIdleTime = defaultMaxIdleTime
	maxRequestsPerThread = 0
}
