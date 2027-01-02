package caddy

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/dunglas/frankenphp"
)

// the kinds of worker: an HTTP worker serves requests, a background worker never
// receives any
const (
	workerTypeHTTP       = "http"
	workerTypeBackground = "background"
)

// workerConfig represents the "worker" directive in the Caddyfile
// it can appear in the "frankenphp", "php_server" and "php" directives
//
//	frankenphp {
//		worker {
//			name "my-worker"
//			file "my-worker.php"
//		}
//	}
type workerConfig struct {
	mercureContext

	// Name for the worker. Default: the absolute path of the worker file, postfixed with a number if the name is already used.
	Name string `json:"name,omitempty"`
	// FileName sets the path to the worker script.
	FileName string `json:"file_name,omitempty"`
	// Num sets the number of workers to start.
	Num int `json:"num,omitempty"`
	// MaxThreads sets the maximum number of threads for this worker.
	MaxThreads int `json:"max_threads,omitempty"`
	// Env sets an extra environment variable to the given value. Can be specified more than once for multiple environment variables.
	Env map[string]string `json:"env,omitempty"`
	// Directories to watch for file changes
	Watch []string `json:"watch,omitempty"`
	// The path to match against the worker
	MatchPath []string `json:"match_path,omitempty"`
	// MaxConsecutiveFailures sets the maximum number of consecutive failures before panicking (defaults to 6, set to -1 to never panick)
	MaxConsecutiveFailures *int `json:"max_consecutive_failures,omitempty"`
	// EXPERIMENTAL: BootTimeout bounds how long a background worker may take to reach BackgroundWorker::ready() before the start fails (defaults to 30s, set to 0 to wait forever)
	BootTimeout *caddy.Duration `json:"boot_timeout,omitempty"`
	// EXPERIMENTAL: Type sets the kind of worker: "http" (the default) or "background", a worker that never receives requests.
	Type string `json:"type,omitempty"`
	// EXPERIMENTAL: Vars lists the namespaces a background worker publishes with BackgroundWorker::setVars(), read by FrankenPHP\get_vars().
	Vars []string `json:"vars,omitempty"`
	// EXPERIMENTAL: Tasks lists the namespaces a background worker receives, the ones FrankenPHP\send_task() sends to.
	Tasks []string `json:"tasks,omitempty"`
	// EXPERIMENTAL: MaxQueuedTasks limits how many tasks may wait for a thread of the background worker, FrankenPHP\send_task() throws past it (defaults to 1000, set to 0 for no limit)
	MaxQueuedTasks *int `json:"max_queued_tasks,omitempty"`

	options []frankenphp.WorkerOption
}

func unmarshalWorker(d *caddyfile.Dispenser) (workerConfig, error) {
	wc := workerConfig{}
	if d.NextArg() {
		wc.FileName = d.Val()
	}

	if d.NextArg() {
		if d.Val() == "watch" {
			wc.Watch = append(wc.Watch, defaultWatchPattern)
		} else {
			v, err := parseNonNegativeInt(d)
			if err != nil {
				return wc, err
			}

			wc.Num = v
		}
	}

	if d.NextArg() {
		return wc, d.Errf(`FrankenPHP: too many "worker" arguments: %s`, d.Val())
	}

	for d.NextBlock(1) {
		switch v := d.Val(); v {
		case "name":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}
			wc.Name = d.Val()
		case "file":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}
			wc.FileName = d.Val()
		case "num":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}

			v, err := parseNonNegativeInt(d)
			if err != nil {
				return wc, err
			}

			wc.Num = v
		case "max_threads":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}

			v, err := parseNonNegativeInt(d)
			if err != nil {
				return wc, err
			}

			wc.MaxThreads = v
		case "env":
			args := d.RemainingArgs()
			if len(args) != 2 {
				return wc, d.ArgErr()
			}
			if wc.Env == nil {
				wc.Env = make(map[string]string)
			}
			wc.Env[args[0]] = args[1]
		case "watch":
			patterns := d.RemainingArgs()
			if len(patterns) == 0 {
				// the default if the watch directory is left empty:
				wc.Watch = append(wc.Watch, defaultWatchPattern)
			} else {
				wc.Watch = append(wc.Watch, patterns...)
			}
		case "match":
			// provision the path so it's identical to Caddy match rules
			// see: https://github.com/caddyserver/caddy/blob/master/modules/caddyhttp/matchers.go
			caddyMatchPath := (caddyhttp.MatchPath)(d.RemainingArgs())
			if err := caddyMatchPath.Provision(caddy.Context{}); err != nil {
				return wc, d.WrapErr(err)
			}

			wc.MatchPath = caddyMatchPath
		case "max_consecutive_failures":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}

			v, err := strconv.Atoi(d.Val())
			if err != nil {
				return wc, d.WrapErr(err)
			}
			if v < -1 {
				return wc, d.Errf("max_consecutive_failures must be >= -1")
			}

			wc.MaxConsecutiveFailures = new(v)
		case "boot_timeout":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}

			v, err := caddy.ParseDuration(d.Val())
			if err != nil {
				return wc, d.WrapErr(err)
			}
			if v < 0 {
				return wc, d.Errf("boot_timeout must be >= 0")
			}

			timeout := caddy.Duration(v)
			wc.BootTimeout = &timeout
		case "type":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}
			wc.Type = d.Val()
			if err := wc.checkType(); err != nil {
				return wc, d.WrapErr(err)
			}
			if d.NextArg() {
				return wc, d.ArgErr()
			}
		case "vars":
			namespaces := d.RemainingArgs()
			if len(namespaces) == 0 {
				return wc, d.ArgErr()
			}
			wc.Vars = append(wc.Vars, namespaces...)
		case "tasks":
			namespaces := d.RemainingArgs()
			if len(namespaces) == 0 {
				return wc, d.ArgErr()
			}
			wc.Tasks = append(wc.Tasks, namespaces...)
		case "max_queued_tasks":
			if !d.NextArg() {
				return wc, d.ArgErr()
			}

			v, err := strconv.Atoi(d.Val())
			if err != nil {
				return wc, d.WrapErr(err)
			}
			if v < 0 {
				return wc, d.Errf("max_queued_tasks must be >= 0")
			}

			wc.MaxQueuedTasks = new(v)
		default:
			return wc, wrongSubDirectiveError("worker", "name, file, num, env, watch, match, max_consecutive_failures, max_threads, type, boot_timeout, vars, tasks, max_queued_tasks", v)
		}
	}

	if wc.FileName == "" {
		return wc, d.Err(`the "file" argument must be specified`)
	}

	if !wc.isBackground() && wc.BootTimeout != nil {
		return wc, d.Err(`"boot_timeout" is only supported for background workers`)
	}

	if wc.isBackground() && len(wc.MatchPath) != 0 {
		return wc, d.Err(`"match" is not supported for background workers`)
	}

	if !wc.isBackground() && len(wc.Vars) != 0 {
		return wc, d.Err(`"vars" is only supported for background workers`)
	}

	if !wc.isBackground() && len(wc.Tasks) != 0 {
		return wc, d.Err(`"tasks" is only supported for background workers`)
	}

	if len(wc.Tasks) == 0 && wc.MaxQueuedTasks != nil {
		return wc, d.Err(`"max_queued_tasks" is only supported for workers with "tasks"`)
	}

	if frankenphp.EmbeddedAppPath != "" && filepath.IsLocal(wc.FileName) {
		wc.FileName = filepath.Join(frankenphp.EmbeddedAppPath, wc.FileName)
	}

	return wc, nil
}

// isBackground tells if the worker never receives requests
func (wc *workerConfig) isBackground() bool {
	return wc.Type == workerTypeBackground
}

// checkType refuses a type that is neither "http" nor "background", which a
// JSON config reaches without the Caddyfile check
func (wc *workerConfig) checkType() error {
	switch wc.Type {
	case "", workerTypeHTTP, workerTypeBackground:
		return nil
	}

	return fmt.Errorf(`unknown worker type %q, expected "http" or "background"`, wc.Type)
}

func (wc *workerConfig) toWorkerOptions() ([]frankenphp.WorkerOption, error) {
	if err := wc.checkType(); err != nil {
		return nil, err
	}

	opts := []frankenphp.WorkerOption{
		frankenphp.WithWorkerEnv(wc.Env),
		frankenphp.WithWorkerWatchMode(wc.Watch),
		frankenphp.WithWorkerMaxThreads(wc.MaxThreads),
	}

	if wc.MaxConsecutiveFailures != nil {
		opts = append(opts, frankenphp.WithWorkerMaxFailures(*wc.MaxConsecutiveFailures))
	}

	// options collected while provisioning the module, e.g. the Mercure hub
	opts = append(opts, wc.options...)

	if wc.isBackground() {
		opts = append(opts, frankenphp.WithWorkerBackground())
	}

	// whatever the kind of worker: the core refuses a boot timeout on an HTTP
	// one, which a JSON config reaches without the Caddyfile check
	if wc.BootTimeout != nil {
		opts = append(opts, frankenphp.WithWorkerBootTimeout(time.Duration(*wc.BootTimeout)))
	}

	// whatever the kind of worker: the core refuses vars and tasks on an HTTP
	// one, which a JSON config reaches without the Caddyfile check
	if len(wc.Vars) > 0 {
		opts = append(opts, frankenphp.WithWorkerVars(wc.Vars...))
	}

	if len(wc.Tasks) > 0 {
		opts = append(opts, frankenphp.WithWorkerTasks(wc.Tasks...))
	}

	// the core refuses it on a worker without tasks
	if wc.MaxQueuedTasks != nil {
		opts = append(opts, frankenphp.WithWorkerMaxQueuedTasks(*wc.MaxQueuedTasks))
	}

	// copy the caddy match logic and create a unique matcher function for this worker
	// inject the matcher into frankenphp
	if slices.Contains(wc.MatchPath, "*") {
		opts = append(opts, frankenphp.WithWorkerMatcher(func(*http.Request) bool { return true }))
	} else if len(wc.MatchPath) > 0 {
		matchFunc := caddyhttp.MatchPath(append([]string(nil), wc.MatchPath...))
		if err := matchFunc.Provision(caddy.Context{}); err != nil {
			return nil, err
		}
		opts = append(opts, frankenphp.WithWorkerMatcher(matchFunc.Match))
	}
	return opts, nil
}
