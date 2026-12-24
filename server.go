package frankenphp

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/dunglas/frankenphp/internal/fastabs"
)

// Server represents a preconfigured server block
// requests and workers can be scoped to a Server
type Server struct {
	// name passed to NewServer(), kept so re-registering resolves the default anew
	configuredName            string
	name                      string
	root                      string
	splitPath                 []string
	env                       PreparedEnv
	workersByPath             map[string]*worker
	workersByFoldedPath       map[string]*worker // only those on a case-insensitive file system
	workersWithRequestMatcher []*worker

	// registered while FrankenPHP runs with this server; read by concurrent
	// ServeHTTP calls while Init()/Shutdown() flip it, hence atomic
	isRegistered atomic.Bool
	logger       *slog.Logger
}

var (
	servers        []*Server
	fallbackServer atomic.Pointer[Server]
)

// Re-registering a server starts with fresh worker routes. The fallback
// server stays private to this run until all its workers are ready.
func registerServers(newServers []*Server) *Server {
	fallback := &Server{logger: globalLogger, workersByPath: make(map[string]*worker)}
	servers = append(newServers, fallback)
	for i, s := range newServers {
		s.name = s.configuredName
		if s.name == "" {
			s.name = "server_" + strconv.Itoa(i)
		}
		s.workersByPath = make(map[string]*worker)
		s.workersByFoldedPath = nil
		s.workersWithRequestMatcher = nil
	}

	return fallback
}

func (s *Server) registerWorkerPath(path string, w *worker) {
	s.workersByPath[path] = w

	if isCaseInsensitive(path) {
		if s.workersByFoldedPath == nil {
			s.workersByFoldedPath = make(map[string]*worker)
		}
		s.workersByFoldedPath[strings.ToLower(path)] = w
	}
}

func (s *Server) workerByPath(path string) *worker {
	if w := s.workersByPath[path]; w != nil || s.workersByFoldedPath == nil {
		return w
	}

	return s.workersByFoldedPath[strings.ToLower(path)]
}

// isCaseInsensitive reports whether the file can also be opened with its name in another case.
func isCaseInsensitive(file string) bool {
	dir, name := filepath.Split(file)
	other := strings.ToUpper(name)
	if other == name {
		other = strings.ToLower(name)
	}
	if other == name {
		return false
	}

	info, err := os.Stat(file)
	if err != nil {
		return false
	}
	otherInfo, err := os.Stat(filepath.Join(dir, other))

	return err == nil && os.SameFile(info, otherInfo)
}

func activateServers(fallback *Server) {
	fallbackServer.Store(fallback)
	for _, s := range servers {
		s.isRegistered.Store(true)
	}
}

func unregisterServers() {
	for _, s := range servers {
		s.isRegistered.Store(false)
	}
	fallbackServer.Store(nil)
	servers = nil
}

// NewServer creates a Server that can be registered via WithServer().
// name is a human-readable identifier used to attribute workers, metrics
// and logs to this server; when empty, it defaults to the index the
// server gets at registration time.
func NewServer(root string, options ...ServerOption) (*Server, error) {
	root, err := fastabs.FastAbs(root)
	if err != nil {
		return nil, err
	}

	s := &Server{
		root:          root,
		workersByPath: make(map[string]*worker),
	}

	for _, option := range options {
		if err := option(s); err != nil {
			return nil, err
		}
	}

	if s.logger == nil {
		s.logger = globalLogger
	}

	if len(s.splitPath) == 0 {
		s.splitPath = []string{".php"}
	}

	if s.env == nil {
		s.env = PrepareEnv(nil)
	}

	return s, nil
}

// Name returns the human-readable name of the server.
// It is empty until registration if none was passed to NewServer().
func (s *Server) Name() string {
	return s.name
}

// ServeHTTP executes a PHP script on the registered server.
// The request will be scoped to the server instance that was registered via WithServer().
// Otherwise, it is equivalent to calling ServeHTTP.
func (s *Server) ServeHTTP(responseWriter http.ResponseWriter, request *http.Request, opts ...RequestOption) error {
	if s == nil || !s.isRegistered.Load() {
		return ErrNotRunning
	}

	h := responseWriter.Header()
	if h["Server"] == nil {
		h["Server"] = serverHeader
	}

	fc, err := newContextFromRequest(request, responseWriter, s, opts...)
	if err != nil {
		return err
	}

	if err := fc.validate(); err != nil {
		return err
	}

	// Handle request with a worker if one is assigned
	if fc.worker != nil {
		return fc.worker.handleRequest(fc)
	}

	// If no worker was available, send the request to non-worker threads
	return handleRequestWithRegularPHPThreads(fc)
}
