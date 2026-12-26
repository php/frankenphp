package caddy

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/fileserver"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/rewrite"
	"github.com/dunglas/frankenphp"
	"github.com/dunglas/frankenphp/internal/fastabs"
)

// FrankenPHPModule represents the "php_server" and "php" directives in the Caddyfile
// they are responsible for forwarding requests to FrankenPHP via "ServeHTTP"
// keep in mind that the module reference gets lost between Caddy parsing and Caddy provisioning
//
//	example.com {
//		php_server {
//			root /var/www/html
//		}
//	}
type FrankenPHPModule struct {
	mercureContext
	hotReloadContext

	// Root sets the root folder to the site. Default: `root` directive, or the path of the public directory of the embed app it exists.
	Root string `json:"root,omitempty"`
	// SplitPath sets the substrings for splitting the URI into two parts. The first matching substring will be used to split the "path info" from the path. The first piece is suffixed with the matching substring and will be assumed as the actual resource (CGI script) name. The second piece will be set to PATH_INFO for the CGI script to use. Default: `.php`.
	SplitPath []string `json:"split_path,omitempty"`
	// ResolveRootSymlink enables resolving the `root` directory to its actual value by evaluating a symbolic link, if one exists.
	ResolveRootSymlink *bool `json:"resolve_root_symlink,omitempty"`
	// Env sets an extra environment variable to the given value. Can be specified more than once for multiple environment variables.
	Env map[string]string `json:"env,omitempty"`
	// Workers configures the worker scripts to start.
	Workers []workerConfig `json:"workers,omitempty"`
	// ServerIndex is set automatically to pair the route embeds of one php_server directive. Do not set it manually: modules sharing an index share one server, defined by the first of them.
	ServerIndex int `json:"server_index,omitempty"`
	// RequestBodyTimeout is an idle timeout on request body reads: a stalled (slow POST) client is cut off while a steady upload of any size succeeds. Defaults to 60s when omitted; set to 0 to disable.
	RequestBodyTimeout *caddy.Duration `json:"request_body_timeout,omitempty"`
	// Name is the name of the php_server this module belongs to for logging purposes
	Name string `json:"name,omitempty"`

	resolvedDocumentRoot string
	resolvedEnv          map[string]string
	requestEnv           frankenphp.PreparedEnv
	requestOptions       []frankenphp.RequestOption
	server               *frankenphp.Server
	logger               *slog.Logger
	app                  *FrankenPHPApp
}

// CaddyModule returns the Caddy module information.
func (*FrankenPHPModule) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.php",
		New: func() caddy.Module { return &FrankenPHPModule{} },
	}
}

// Provision sets up the module.
func (f *FrankenPHPModule) Provision(ctx caddy.Context) error {
	f.logger = ctx.Slogger()

	app, err := ctx.App("frankenphp")
	if err != nil {
		return err
	}
	fapp, ok := app.(*FrankenPHPApp)
	if !ok {
		return fmt.Errorf(`expected ctx.App("frankenphp") to return *FrankenPHPApp, got %T`, app)
	}
	if fapp == nil {
		return fmt.Errorf(`expected ctx.App("frankenphp") to return *FrankenPHPApp, got nil`)
	}

	f.app = fapp
	f.assignMercureHub(ctx)

	for i, wc := range f.Workers {
		// make the file path absolute from the public directory
		// this can only be done if the root is defined inside php_server
		if !filepath.IsAbs(wc.FileName) && f.Root != "" {
			wc.FileName = filepath.Join(f.Root, wc.FileName)
		}

		if frankenphp.EmbeddedAppPath != "" && filepath.IsLocal(wc.FileName) {
			wc.FileName = filepath.Join(frankenphp.EmbeddedAppPath, wc.FileName)
		}

		f.Workers[i] = wc
	}

	if f.Root == "" {
		if frankenphp.EmbeddedAppPath == "" {
			f.Root = inheritedDocumentRoot
		} else {
			f.Root = filepath.Join(frankenphp.EmbeddedAppPath, defaultDocumentRoot)

			f.ResolveRootSymlink = new(false)
		}
	} else if frankenphp.EmbeddedAppPath != "" && filepath.IsLocal(f.Root) {
		f.Root = filepath.Join(frankenphp.EmbeddedAppPath, f.Root)
	}

	opt, err := frankenphp.WithRequestSplitPath(f.SplitPath)
	if err != nil {
		return fmt.Errorf("invalid split_path: %w", err)
	}
	f.requestOptions = append(f.requestOptions, opt)

	if f.RequestBodyTimeout == nil {
		f.RequestBodyTimeout = new(defaultRequestBodyTimeout)
	}

	if *f.RequestBodyTimeout > 0 {
		f.requestOptions = append(f.requestOptions, frankenphp.WithRequestBodyTimeout(time.Duration(*f.RequestBodyTimeout)))
	}

	if f.ResolveRootSymlink == nil {
		f.ResolveRootSymlink = new(true)
	}

	if !needReplacement(f.Root) {
		root, err := fastabs.FastAbs(f.Root)
		if err != nil {
			return fmt.Errorf("unable to make the root path absolute: %w", err)
		}
		f.resolvedDocumentRoot = root

		if *f.ResolveRootSymlink {
			root, err := filepath.EvalSymlinks(root)
			if err != nil {
				return fmt.Errorf("unable to resolve root symlink: %w", err)
			}

			f.resolvedDocumentRoot = root

			// Resolve symlinks in worker file paths
			for i, wc := range f.Workers {
				if filepath.IsAbs(wc.FileName) {
					resolvedPath, _ := filepath.EvalSymlinks(wc.FileName)
					f.Workers[i].FileName = resolvedPath
				}
			}
		}
	}

	if err := f.configureHotReload(fapp); err != nil {
		return err
	}

	f.resolvedEnv = make(map[string]string, len(f.Env)) // env variables that do not need replacement
	f.requestEnv = make(map[string]string, len(f.Env))  // env variables that need replacement, e.g. {http.vars.root}

	for k, e := range f.Env {
		if needReplacement(e) {
			f.requestEnv[k+"\x00"] = e // prepare the env with a null byte
		} else {
			f.resolvedEnv[k] = e
		}
	}

	fapp.modules = append(fapp.modules, f)

	return nil
}

// needReplacement checks if a string contains placeholders.
func needReplacement(s string) bool {
	return strings.ContainsAny(s, "{}")
}

const inheritedDocumentRoot = "{http.vars.root}"

// expandDocumentRoot expands f.Root like ReplaceKnown, refusing placeholder values that move the root up.
func (f *FrankenPHPModule) expandDocumentRoot(repl *caddy.Replacer) (string, error) {
	leading := strings.HasPrefix(f.Root, "{")

	return repl.ReplaceFunc(f.Root, func(variable string, value any) (any, error) {
		first := leading
		leading = false

		if value == nil {
			if _, known := repl.Get(variable); !known {
				return "{" + variable + "}", nil
			}

			return nil, nil
		}

		s, ok := value.(string)
		if !ok {
			s = caddy.ToString(value)
			value = s
		}

		switch {
		case strings.HasPrefix(variable, "env."):
			// environment variables are set by the operator
		case first:
			// a leading value is a whole path, as with an inherited root
			if fastabs.ClimbsAfterStart(s) {
				return nil, frankenphp.ErrInvalidRequestPath
			}
		case fastabs.HasDotSegment(s):
			return nil, frankenphp.ErrInvalidRequestPath
		}

		return value, nil
	})
}

// Caddy already sets and clears a stream deadline around each HTTP/2 read.
// Avoid a second pair of updates for an apparently empty stream, but only
// when the actual body reader enforces an equal or tighter idle timeout.
func (f *FrankenPHPModule) canReuseBodyDeadline(r *http.Request) bool {
	if r.ProtoMajor != 2 || r.ContentLength != 0 || len(r.Header["Content-Length"]) != 0 {
		return false
	}
	reader, ok := r.Body.(*caddyhttp.IdleTimeoutReader)
	if !ok || reader.Deadline.MinRate != 0 {
		return false
	}
	timeout := reader.Deadline.Timeout
	return timeout > 0 && f.RequestBodyTimeout != nil && timeout <= time.Duration(*f.RequestBodyTimeout)
}

// ServeHTTP implements caddyhttp.MiddlewareHandler.
func (f *FrankenPHPModule) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	if !f.app.hasStarted.Load() {
		// stall any incoming request if FrankenPHP has not started yet, blocking for up to 10 seconds
		select {
		case <-f.app.started:
		case <-time.After(10 * time.Second):
			return caddyhttp.Error(http.StatusServiceUnavailable, frankenphp.ErrNotRunning)
		}
	}

	ctx := r.Context()
	var repl *caddy.Replacer
	if f.resolvedDocumentRoot == "" || len(f.requestEnv) > 0 {
		repl = ctx.Value(caddy.ReplacerCtxKey).(*caddy.Replacer)
	}

	// Allow room for Mercure, split/timeout options and URI/root/env overrides, with headroom.
	opts := make([]frankenphp.RequestOption, 0, 8)
	opts = append(opts, f.requestOptions...)
	if f.canReuseBodyDeadline(r) {
		opts = append(opts, frankenphp.WithRequestBodyTimeout(0))
	}
	opts = append(opts, frankenphp.WithOriginalRequest(new(ctx.Value(caddyhttp.OriginalRequestCtxKey).(http.Request))))

	// if the root contains a caddy placeholder, it needs to be resolved here in the hot path
	if f.resolvedDocumentRoot == "" {
		var documentRoot string
		if f.Root == inheritedDocumentRoot {
			// Caddy expanded it already, so only the whole path can be checked
			documentRoot = repl.ReplaceKnown(f.Root, "")
			if fastabs.ClimbsAfterStart(documentRoot) {
				return caddyhttp.Error(http.StatusBadRequest, frankenphp.ErrInvalidRequestPath)
			}
		} else {
			var err error
			if documentRoot, err = f.expandDocumentRoot(repl); err != nil {
				return caddyhttp.Error(http.StatusBadRequest, frankenphp.ErrInvalidRequestPath)
			}

			// Placeholder values are checked, so the remaining dot segments are the operator's
			if documentRoot != "" {
				documentRoot = filepath.Clean(documentRoot)
			}
		}

		if documentRoot == "" && frankenphp.EmbeddedAppPath != "" {
			documentRoot = frankenphp.EmbeddedAppPath
		}

		// If we do not have a resolved document root, then we cannot resolve the symlink of our cwd because it may
		// resolve to a different directory than the one we are currently in.
		// This is especially important if there are workers running.
		opts = append(opts, frankenphp.WithRequestDocumentRoot(documentRoot, false))
	}

	// all env variables that contain caddy placeholders need to be resolved here in the hot path
	if len(f.requestEnv) > 0 {
		env := make(frankenphp.PreparedEnv, len(f.requestEnv))
		for k, v := range f.requestEnv {
			env[k] = repl.ReplaceKnown(v, "")
		}

		opts = append(opts, frankenphp.WithRequestPreparedEnv(env))
	}

	err := f.server.ServeHTTP(w, r, opts...)
	if errors.Is(err, frankenphp.ErrNotRunning) {
		// a reload or the shutdown came before a thread took the request
		return caddyhttp.Error(http.StatusServiceUnavailable, err)
	}

	if _, rejected := errors.AsType[frankenphp.ErrRejected](err); err != nil && !rejected {
		return caddyhttp.Error(http.StatusInternalServerError, err)
	}

	return nil
}

// UnmarshalCaddyfile implements caddyfile.Unmarshaler.
func (f *FrankenPHPModule) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	for d.Next() {
		for d.NextBlock(0) {
			switch d.Val() {
			case "root":
				if !d.NextArg() {
					return d.ArgErr()
				}
				f.Root = d.Val()

			case "split":
				f.SplitPath = d.RemainingArgs()
				if len(f.SplitPath) == 0 {
					return d.ArgErr()
				}

			case "env":
				args := d.RemainingArgs()
				if len(args) != 2 {
					return d.ArgErr()
				}
				if f.Env == nil {
					f.Env = make(map[string]string)
				}
				f.Env[args[0]] = args[1]

			case "resolve_root_symlink":
				if !d.NextArg() {
					continue
				}
				v, err := strconv.ParseBool(d.Val())
				if err != nil {
					return err
				}
				if d.NextArg() {
					return d.ArgErr()
				}
				f.ResolveRootSymlink = &v

			case "name":
				if !d.NextArg() {
					return d.ArgErr()
				}
				f.Name = d.Val()

			case "worker":
				wc, err := unmarshalWorker(d)
				if err != nil {
					return err
				}

				f.Workers = append(f.Workers, wc)

			case "hot_reload":
				if err := f.unmarshalHotReload(d); err != nil {
					return err
				}

			case "request_body_timeout":
				if !d.NextArg() {
					return d.ArgErr()
				}
				v, err := caddy.ParseDuration(d.Val())
				if err != nil {
					return err
				}
				if d.NextArg() {
					return d.ArgErr()
				}
				f.RequestBodyTimeout = new(caddy.Duration(v))

			default:
				return wrongSubDirectiveError("php or php_server", "hot_reload, name, root, split, env, resolve_root_symlink, request_body_timeout, worker", d.Val())
			}
		}
	}

	// Check if a worker with this filename already exists in this module
	fileNames := make(map[string]struct{}, len(f.Workers))
	for _, w := range f.Workers {
		if _, ok := fileNames[w.FileName]; ok {
			return fmt.Errorf(`workers in a single "php" or "php_server" block must not have duplicate filenames: %q`, w.FileName)
		}

		if len(w.MatchPath) == 0 {
			fileNames[w.FileName] = struct{}{}
		}
	}

	return nil
}

// namedRouteServerIndexBase keeps named routes, which Caddy adapts with their own Helper.State, apart from site blocks
const namedRouteServerIndexBase = 1 << 20

func (f *FrankenPHPModule) assignServerIndex(h httpcaddyfile.Helper) {
	counter, ok := h.State["php_server_count"].(int)
	if !ok && h.IsNamedRoute() {
		counter = namedRouteServerIndexBase
	}
	f.ServerIndex = counter + 1
	h.State["php_server_count"] = counter + 1
}

// parseCaddyfile unmarshals tokens from h into a new Middleware.
func parseCaddyfile(h httpcaddyfile.Helper) (caddyhttp.MiddlewareHandler, error) {
	m := &FrankenPHPModule{}
	err := m.UnmarshalCaddyfile(h.Dispenser)

	m.assignServerIndex(h)

	return m, err
}

// A reference relative to the last segment resolves against the requested URL, so it can't leave the origin.
const canonicalPathLocation = "./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query}"

// parsePhpServer parses the php_server directive, which has a similar syntax
// to the php_fastcgi directive. A line such as this:
//
//	php_server
//
// is equivalent to a route consisting of:
//
//		# Add trailing slash for directory requests
//		@canonicalPath {
//		    file {path}/index.php
//		    not path */
//		}
//		redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
//
//		# If the requested file does not exist, try index files
//		@indexFiles file {
//		    try_files {path} {path}/index.php index.php
//		    split_path .php
//		}
//		rewrite @indexFiles {http.matchers.file.relative}
//
//		# FrankenPHP!
//		@phpFiles path *.php
//	 	php @phpFiles
//		file_server
//
// parsePhpServer is freely inspired from the php_fastgci directive of the Caddy server (Apache License 2.0, Matthew Holt and The Caddy Authors)
func parsePhpServer(h httpcaddyfile.Helper) ([]httpcaddyfile.ConfigValue, error) {
	if !h.Next() {
		return nil, h.ArgErr()
	}

	// set up FrankenPHP
	phpsrv := FrankenPHPModule{}

	// set up file server
	fsrv := fileserver.FileServer{}
	disableFsrv := false

	// set up the set of file extensions allowed to execute PHP code
	extensions := []string{".php"}

	// set the default index file for the try_files rewrites
	indexFile := "index.php"

	// set up for explicitly overriding try_files
	var tryFiles []string

	// if the user specified a matcher token, use that
	// matcher in a route that wraps both of our routes;
	// either way, strip the matcher token and pass
	// the remaining tokens to the unmarshaler so that
	// we can gain the rest of the directive syntax
	userMatcherSet, err := h.ExtractMatcherSet()
	if err != nil {
		return nil, err
	}

	// make a new dispenser from the remaining tokens so that we
	// can reset the dispenser back to this point for the
	// php unmarshaler to read from it as well
	dispenser := h.NewFromNextSegment()

	// read the subdirectives that we allow as overrides to
	// the php_server shortcut
	// NOTE: we delete the tokens as we go so that the php
	// unmarshal doesn't see these subdirectives which it cannot handle
	for dispenser.Next() {
		for dispenser.NextBlock(0) {
			// ignore any sub-subdirectives that might
			// have the same name somewhere within
			// the php passthrough tokens
			if dispenser.Nesting() != 1 {
				continue
			}

			// parse the php_server subdirectives
			switch dispenser.Val() {
			case "root":
				if !dispenser.NextArg() {
					return nil, dispenser.ArgErr()
				}
				phpsrv.Root = dispenser.Val()
				fsrv.Root = phpsrv.Root
				dispenser.DeleteN(2)

			case "split":
				extensions = dispenser.RemainingArgs()
				dispenser.DeleteN(len(extensions) + 1)
				if len(extensions) == 0 {
					return nil, dispenser.ArgErr()
				}

			case "index":
				args := dispenser.RemainingArgs()
				dispenser.DeleteN(len(args) + 1)
				if len(args) != 1 {
					return nil, dispenser.ArgErr()
				}
				indexFile = args[0]

			case "try_files":
				args := dispenser.RemainingArgs()
				dispenser.DeleteN(len(args) + 1)
				if len(args) < 1 {
					return nil, dispenser.ArgErr()
				}
				tryFiles = args

			case "file_server":
				segment := dispenser.NextSegment()
				dispenser.DeleteN(len(segment))
				if len(segment) == 2 && segment[1].Text == "off" {
					disableFsrv = true

					break
				}

				d := caddyfile.NewDispenser(segment)
				parsed := fileserver.FileServer{}
				if err := parsed.UnmarshalCaddyfile(d); err != nil {
					return nil, err
				}
				// the PHP route and the file matchers share php_server's root
				if parsed.Root != "" {
					return nil, d.Errf("set root on php_server, not in its file_server block")
				}
				parsed.Root = fsrv.Root
				fsrv = parsed
			}
		}
	}

	// reset the dispenser after we're done so that the frankenphp
	// unmarshaler can read it from the start
	dispenser.Reset()

	// the rest of the config is specified by the user
	// using the php directive syntax
	dispenser.Next() // consume the directive name
	if err := phpsrv.UnmarshalCaddyfile(dispenser); err != nil {
		return nil, err
	}

	// assign a unique index to the php server
	phpsrv.assignServerIndex(h)

	if frankenphp.EmbeddedAppPath != "" {
		if phpsrv.Root == "" {
			phpsrv.Root = filepath.Join(frankenphp.EmbeddedAppPath, defaultDocumentRoot)
			fsrv.Root = phpsrv.Root
			phpsrv.ResolveRootSymlink = new(false)
		} else if filepath.IsLocal(fsrv.Root) {
			phpsrv.Root = filepath.Join(frankenphp.EmbeddedAppPath, phpsrv.Root)
			fsrv.Root = phpsrv.Root
		}
	}

	// hide the Caddyfile and its imports, as the file_server directive does
	if err := fsrv.FinalizeUnmarshalCaddyfile(h); err != nil {
		return nil, err
	}
	// PHP loads php.ini from the working directory, which is also the default root
	fsrv.Hide = append(fsrv.Hide, "."+string(filepath.Separator)+"php.ini")

	// set up a route list that we'll append to
	routes := caddyhttp.RouteList{}

	// set the list of allowed path segments on which to split
	phpsrv.SplitPath = extensions

	var pathList caddyhttp.MatchPath
	for _, ext := range extensions {
		pathList = append(pathList, "*"+ext, "*"+ext+"/*")
	}

	// prepend routes from the 'worker match *' directives
	routes = prependWorkerRoutes(routes, h, phpsrv, fsrv, disableFsrv, pathList)

	// if the index is turned off, we skip the redirect and try_files
	if indexFile != "off" {
		dirRedir := false
		dirIndex := "{http.request.uri.path}/" + indexFile
		// if tryFiles wasn't overridden, use a reasonable default
		if len(tryFiles) == 0 {
			if disableFsrv {
				tryFiles = []string{dirIndex, indexFile}
			} else {
				tryFiles = []string{"{http.request.uri.path}", dirIndex, indexFile}
			}

			dirRedir = true
		} else if slices.Contains(tryFiles, dirIndex) {
			dirRedir = true
		}

		// route to redirect to canonical path if index PHP file
		if dirRedir {
			redirMatcherSet := caddy.ModuleMap{
				"file": h.JSON(fileserver.MatchFile{
					TryFiles: []string{dirIndex},
					Root:     phpsrv.Root,
				}),
				"not": h.JSON(caddyhttp.MatchNot{
					MatcherSetsRaw: []caddy.ModuleMap{
						{
							"path": h.JSON(caddyhttp.MatchPath{"*/"}),
						},
					},
				}),
			}
			redirHandler := caddyhttp.StaticResponse{
				StatusCode: caddyhttp.WeakString(strconv.Itoa(http.StatusPermanentRedirect)),
				Headers:    http.Header{"Location": []string{canonicalPathLocation}},
			}
			redirRoute := caddyhttp.Route{
				MatcherSetsRaw: []caddy.ModuleMap{redirMatcherSet},
				HandlersRaw:    []json.RawMessage{caddyconfig.JSONModuleObject(redirHandler, "handler", "static_response", nil)},
			}

			routes = append(routes, redirRoute)
		}

		// route to rewrite to PHP index file
		rewriteMatcherSet := caddy.ModuleMap{
			"file": h.JSON(fileserver.MatchFile{
				TryFiles:  tryFiles,
				SplitPath: extensions,
				Root:      phpsrv.Root,
			}),
		}
		rewriteHandler := rewrite.Rewrite{
			URI: "{http.matchers.file.relative}{http.matchers.file.remainder}",
		}
		rewriteRoute := caddyhttp.Route{
			MatcherSetsRaw: []caddy.ModuleMap{rewriteMatcherSet},
			HandlersRaw:    []json.RawMessage{caddyconfig.JSONModuleObject(rewriteHandler, "handler", "rewrite", nil)},
		}

		routes = append(routes, rewriteRoute)
	}

	// route to actually pass requests to PHP files;
	// match only requests that are for PHP files
	phpMatcherSet := caddy.ModuleMap{
		"path": h.JSON(pathList),
	}

	// create the PHP route which is
	// conditional on matching PHP files
	phpRoute := caddyhttp.Route{
		MatcherSetsRaw: []caddy.ModuleMap{phpMatcherSet},
		HandlersRaw:    []json.RawMessage{caddyconfig.JSONModuleObject(phpsrv, "handler", "php", nil)},
	}
	routes = append(routes, phpRoute)

	// create the file server route
	if !disableFsrv {
		// .php files outside the split extensions are neither executed nor served as source
		phpSources := caddy.ModuleMap{"path": h.JSON(caddyhttp.MatchPath{"*.php", "*.php/*"})}
		fileRoute := caddyhttp.Route{
			MatcherSetsRaw: []caddy.ModuleMap{
				{"not": h.JSON(caddyhttp.MatchNot{MatcherSetsRaw: []caddy.ModuleMap{phpSources}})},
			},
			HandlersRaw: []json.RawMessage{caddyconfig.JSONModuleObject(fsrv, "handler", "file_server", nil)},
		}
		notFoundRoute := caddyhttp.Route{
			MatcherSetsRaw: []caddy.ModuleMap{phpSources},
			HandlersRaw: []json.RawMessage{caddyconfig.JSONModuleObject(caddyhttp.StaticResponse{
				StatusCode: caddyhttp.WeakString(strconv.Itoa(http.StatusNotFound)),
			}, "handler", "static_response", nil)},
		}
		routes = append(routes, fileRoute, notFoundRoute)
	}

	subroute := caddyhttp.Subroute{
		Routes: routes,
	}

	// the user's matcher is a prerequisite for ours, so
	// wrap ours in a subroute and return that
	if userMatcherSet != nil {
		return []httpcaddyfile.ConfigValue{
			{
				Class: "route",
				Value: caddyhttp.Route{
					MatcherSetsRaw: []caddy.ModuleMap{userMatcherSet},
					HandlersRaw:    []json.RawMessage{caddyconfig.JSONModuleObject(subroute, "handler", "subroute", nil)},
				},
			},
		}, nil
	}

	// otherwise, return the literal subroute instead of
	// individual routes, to ensure they stay together and
	// are treated as a single unit, without necessarily
	// creating an actual subroute in the output
	return []httpcaddyfile.ConfigValue{
		{
			Class: "route",
			Value: subroute,
		},
	}, nil
}

// workers can also match a path without being in the public directory
// in this case we need to prepend the worker routes to the existing routes
func prependWorkerRoutes(routes caddyhttp.RouteList, h httpcaddyfile.Helper, f FrankenPHPModule, fsrv caddy.Module, disableFsrv bool, phpPaths caddyhttp.MatchPath) caddyhttp.RouteList {
	var allWorkerMatches caddyhttp.MatchPath
	for _, w := range f.Workers {
		for _, path := range w.MatchPath {
			allWorkerMatches = append(allWorkerMatches, path)
		}
	}

	if len(allWorkerMatches) == 0 {
		return routes
	}

	// if there are match patterns, we need to check for files beforehand
	if !disableFsrv {
		routes = append(routes, caddyhttp.Route{
			MatcherSetsRaw: []caddy.ModuleMap{
				{
					"file": h.JSON(fileserver.MatchFile{
						TryFiles: []string{"{http.request.uri.path}"},
						Root:     f.Root,
					}),
					"not": h.JSON(caddyhttp.MatchNot{
						MatcherSetsRaw: []caddy.ModuleMap{
							{"path": h.JSON(append(caddyhttp.MatchPath{"*.php", "*.php/*"}, phpPaths...))},
						},
					}),
				},
			},
			HandlersRaw: []json.RawMessage{
				caddyconfig.JSONModuleObject(fsrv, "handler", "file_server", nil),
			},
		})
	}

	// forward matching routes to the PHP handler
	routes = append(routes, caddyhttp.Route{
		MatcherSetsRaw: []caddy.ModuleMap{
			{"path": h.JSON(allWorkerMatches)},
		},
		HandlersRaw: []json.RawMessage{
			caddyconfig.JSONModuleObject(f, "handler", "php", nil),
		},
	})

	return routes
}

// Interface guards
var (
	_ caddy.Provisioner           = (*FrankenPHPModule)(nil)
	_ caddyhttp.MiddlewareHandler = (*FrankenPHPModule)(nil)
	_ caddyfile.Unmarshaler       = (*FrankenPHPModule)(nil)
)
