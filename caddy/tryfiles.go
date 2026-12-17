package caddy

import (
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/rewrite"
)

func init() {
	caddy.RegisterModule(tryFilesHandler{})
}

// tryFilesHandler rewrites to the file picked by the default try_files list
// ({path}, {path}/<index>, <index>), or redirects to the canonical path when
// it picked the directory index, so php_server stats that index only once.
type tryFilesHandler struct {
	IndexFile string `json:"index_file,omitempty"`

	rewrite rewrite.Rewrite
}

func (tryFilesHandler) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.frankenphp_try_files",
		New: func() caddy.Module { return new(tryFilesHandler) },
	}
}

func (h *tryFilesHandler) Provision(ctx caddy.Context) error {
	h.rewrite = rewrite.Rewrite{URI: "{http.matchers.file.relative}{http.matchers.file.remainder}"}

	return h.rewrite.Provision(ctx)
}

func (h *tryFilesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	repl := r.Context().Value(caddy.ReplacerCtxKey).(*caddy.Replacer)
	if !pickedDirIndex(r, repl, h.IndexFile) {
		return h.rewrite.ServeHTTP(w, r, next)
	}

	w.Header().Set("Location", repl.ReplaceKnown(canonicalPathLocation, ""))
	w.WriteHeader(http.StatusPermanentRedirect)

	return nil
}

// pickedDirIndex reports whether the file matcher picked {path}/<index>,
// for a path that doesn't already end with a slash.
func pickedDirIndex(r *http.Request, repl *caddy.Replacer, indexFile string) bool {
	// like the "path" matcher, which cleans the path before matching "*/"
	if strings.HasSuffix(filepath.ToSlash(r.URL.Path), "/") {
		return false
	}
	reqPath := cleanAbs(r.URL.Path)
	if reqPath == "/" {
		return false
	}

	if remainder, _ := repl.GetString("http.matchers.file.remainder"); remainder != "" {
		return false
	}

	relative, ok := repl.GetString("http.matchers.file.relative")
	if !ok {
		return false
	}
	// the file matcher cleans its candidates, then turns backslashes into slashes on Windows
	relative = cleanAbs(relative)
	reqPath = cleanAbs(filepath.ToSlash(reqPath))

	if strings.Contains(indexFile, "{") {
		indexFile = repl.ReplaceAll(indexFile, "")
	}
	indexFile = strings.TrimPrefix(path.Clean(indexFile), "/")

	return len(relative) == len(reqPath)+1+len(indexFile) &&
		strings.HasPrefix(relative, reqPath) &&
		relative[len(reqPath)] == '/' &&
		strings.HasSuffix(relative, indexFile)
}

func cleanAbs(p string) string {
	if strings.HasPrefix(p, "/") {
		return path.Clean(p)
	}

	return path.Clean("/" + p)
}

var (
	_ caddy.Provisioner           = (*tryFilesHandler)(nil)
	_ caddyhttp.MiddlewareHandler = (*tryFilesHandler)(nil)
)
