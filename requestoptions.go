package frankenphp

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/dunglas/frankenphp/internal/fastabs"
)

// RequestOption instances allow to configure a FrankenPHP Request.
type RequestOption func(h *frankenPHPContext) error

var (
	ErrInvalidSplitPath = errors.New("split path contains non-ASCII characters")
	ErrUnknownWorker    = errors.New("unknown worker")

	documentRootCache    sync.Map
	documentRootCacheLen atomic.Uint32
)

// WithRequestDocumentRoot sets the root directory of the PHP application.
// if resolveSymlink is true, oath declared as root directory will be resolved
// to its absolute value after the evaluation of any symbolic links.
// Due to the nature of PHP opcache, root directory path is cached: when
// using a symlinked directory as root this could generate errors when
// symlink is changed without PHP being restarted; enabling this
// directive will set $_SERVER['DOCUMENT_ROOT'] to the real directory path.
func WithRequestDocumentRoot(documentRoot string, resolveSymlink bool) RequestOption {
	return func(o *frankenPHPContext) (err error) {
		// PHP reads SCRIPT_FILENAME as a C string: a NUL byte from a placeholder root would cut off the script name
		if strings.IndexByte(documentRoot, 0) != -1 {
			return ErrInvalidRequestPath
		}

		v, ok := documentRootCache.Load(documentRoot)
		if !ok {
			// make sure file root is absolute
			v, err = fastabs.FastAbs(documentRoot)
			if err != nil {
				return err
			}

			// prevent the cache to grow forever, this is a totally arbitrary value
			if documentRootCacheLen.Load() < 1024 {
				documentRootCache.LoadOrStore(documentRoot, v)
				documentRootCacheLen.Add(1)
			}
		}

		if resolveSymlink {
			if v, err = filepath.EvalSymlinks(v.(string)); err != nil {
				return err
			}
		}

		o.documentRoot = v.(string)

		return nil
	}
}

// WithRequestResolvedDocumentRoot is similar to WithRequestDocumentRoot
// but doesn't do any checks or resolving on the path to improve performance.
func WithRequestResolvedDocumentRoot(documentRoot string) RequestOption {
	return func(o *frankenPHPContext) error {
		o.documentRoot = documentRoot

		return nil
	}
}

// WithRequestSplitPath contains a list of split path strings.
//
// The path in the URL will be split into two, with the first piece ending
// with the value of splitPath. The first piece will be assumed as the
// actual resource (CGI script) name, and the second piece will be set to
// PATH_INFO for the CGI script to use.
//
// Split paths can only contain ASCII characters.
// Comparison is case-insensitive.
//
// Future enhancements should be careful to avoid CVE-2019-11043,
// which can be mitigated with use of a try_files-like behavior
// that 404s if the FastCGI path info is not found.
func WithRequestSplitPath(splitPath []string) (RequestOption, error) {
	if err := normalizeSplitPath(splitPath); err != nil {
		return nil, err
	}

	return func(o *frankenPHPContext) error {
		o.splitPath = splitPath

		return nil
	}, nil
}

// normalize split path in-place to lowercase ASCII characters
func normalizeSplitPath(splitPath []string) error {
	var b strings.Builder

	for i, split := range splitPath {
		b.Grow(len(split))

		for j := range len(split) {
			c := split[j]
			if c >= utf8.RuneSelf {
				return ErrInvalidSplitPath
			}

			if 'A' <= c && c <= 'Z' {
				b.WriteByte(c + 'a' - 'A')
			} else {
				b.WriteByte(c)
			}
		}

		splitPath[i] = b.String()
		b.Reset()
	}

	return nil
}

type PreparedEnv = map[string]string

func PrepareEnv(env map[string]string) PreparedEnv {
	preparedEnv := make(PreparedEnv, len(env))
	for k, v := range env {
		preparedEnv[k+"\x00"] = v
	}

	return preparedEnv
}

// WithRequestEnv set CGI-like environment variables that will be available in $_SERVER.
// Values set with WithEnv always have priority over automatically populated values.
func WithRequestEnv(env map[string]string) RequestOption {
	return WithRequestPreparedEnv(PrepareEnv(env))
}

func WithRequestPreparedEnv(env PreparedEnv) RequestOption {
	env = ensurePreparedEnv(env)
	if slices.ContainsFunc(reservedEnv[:], func(k string) bool { _, ok := env[k]; return ok }) {
		// FrankenPHP alone sets them, see newWorker()
		env = maps.Clone(env)
		deleteReservedEnv(env)
	}

	return func(o *frankenPHPContext) error {
		o.env = env

		return nil
	}
}

// ensurePreparedEnv ensures every key is NUL-terminated
// Empty keys are dropped
func ensurePreparedEnv(env PreparedEnv) PreparedEnv {
	for k := range env {
		if k == "" || k[len(k)-1] != '\x00' {
			fixed := make(PreparedEnv, len(env))
			for k, v := range env {
				if k == "" {
					continue
				}
				if k[len(k)-1] != '\x00' {
					k += "\x00"
				}
				fixed[k] = v
			}

			return fixed
		}
	}

	return env
}

func WithOriginalRequest(r *http.Request) RequestOption {
	originalURL := r.URL
	originalURI := originalURL.RequestURI()
	return func(o *frankenPHPContext) error {
		o.originalURL = originalURL
		o.requestURI = originalURI

		return nil
	}
}

// WithRequestLogger sets the logger associated with the current request
func WithRequestLogger(logger *slog.Logger) RequestOption {
	return func(o *frankenPHPContext) error {
		o.logger = logger

		if o.logger == nil {
			o.logger = globalLogger // fall back to global logger
		}

		return nil
	}
}

// WithRequestBodyTimeout sets an idle timeout on request body reads: a stalled
// (slow POST) client is cut off while a steady upload of any size succeeds.
// Zero (the default) disables it. Requires a ResponseWriter that exposes a read
// deadline (net/http and Caddy do); otherwise the read has no timeout.
func WithRequestBodyTimeout(timeout time.Duration) RequestOption {
	return func(o *frankenPHPContext) error {
		o.requestBodyTimeout = timeout

		return nil
	}
}

// withWorker dispatches the request on a worker directly, no lookup
func withWorker(w *worker) RequestOption {
	return func(o *frankenPHPContext) error {
		o.worker = w

		return nil
	}
}

// WithWorkerName sets the worker that should handle the request
func WithWorkerName(name string) RequestOption {
	return func(o *frankenPHPContext) error {
		if name == "" {
			return nil
		}

		w := workersByName[name]
		if w == nil {
			return fmt.Errorf("%w: %q", ErrUnknownWorker, name)
		}
		if w.isBackgroundWorker {
			return fmt.Errorf("background worker %q cannot handle requests", name)
		}
		o.worker = w

		return nil
	}
}
