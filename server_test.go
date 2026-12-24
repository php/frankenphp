package frankenphp_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func initServers(t *testing.T, opts ...frankenphp.Option) {
	t.Helper()
	t.Cleanup(frankenphp.Shutdown)
	require.NoError(t, frankenphp.Init(opts...))
}

func serverRequest(t *testing.T, server *frankenphp.Server, req *http.Request) (string, *http.Response) {
	t.Helper()

	w := httptest.NewRecorder()
	require.NoError(t, server.ServeHTTP(w, req))

	resp := w.Result()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return string(body), resp
}

func serverGet(t *testing.T, server *frankenphp.Server, url string) string {
	t.Helper()

	body, _ := serverRequest(t, server, httptest.NewRequest(http.MethodGet, url, nil))

	return body
}

func TestServer(t *testing.T) {
	t.Run("idx", func(t *testing.T) {
		server1, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerEnv(map[string]string{"PHP_SERVER_IDX_1": "1"}))
		server2, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerEnv(map[string]string{"PHP_SERVER_IDX_2": "2"}))

		initServers(t, frankenphp.WithServer(server1), frankenphp.WithServer(server2))

		body1 := serverGet(t, server1, "http://example.com/server-variable.php")
		body2 := serverGet(t, server2, "http://example.com/server-variable.php")

		assert.Contains(t, body1, "[PHP_SERVER_IDX_1] => 1")
		assert.Contains(t, body2, "[PHP_SERVER_IDX_2] => 2")
		assert.NotContains(t, body1, "[PHP_SERVER_IDX_2]")
		assert.NotContains(t, body2, "[PHP_SERVER_IDX_1]")
	})

	t.Run("name", func(t *testing.T) {
		named, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerName("api"))
		unnamed, _ := frankenphp.NewServer(testDataDir)

		initServers(t, frankenphp.WithServer(named), frankenphp.WithServer(unnamed))

		assert.Equal(t, "api", named.Name())
		// an empty name defaults to the server index at registration
		assert.Equal(t, "server_1", unnamed.Name())
	})

	t.Run("root", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir)
		initServers(t, frankenphp.WithServer(server))

		body := serverGet(t, server, "http://example.com/server-globals.php")

		expectedRoot := filepath.Clean(strings.TrimSuffix(testDataDir, string(filepath.Separator)))
		assert.Contains(t, body, "DOCUMENT_ROOT: "+expectedRoot+"\n")
	})

	t.Run("env", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerEnv(map[string]string{"TEST_123": "123"}))
		initServers(t, frankenphp.WithServer(server))

		body := serverGet(t, server, "http://example.com/server-variable.php")

		assert.Contains(t, body, "[TEST_123] => 123")
	})

	t.Run("split_path", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerSplitPath([]string{".custom"}))
		initServers(t, frankenphp.WithServer(server))

		body := serverGet(t, server, "http://example.com/split-path.custom/pathinfo")

		assert.Contains(t, body, "PATH_INFO: /pathinfo\n")
		assert.Contains(t, body, "SCRIPT_NAME: /split-path.custom\n")
		assert.Contains(t, body, "PHP_SELF: /split-path.custom/pathinfo\n")
	})

	t.Run("split_path_no_match", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerSplitPath([]string{".inc"}))
		initServers(t, frankenphp.WithServer(server))

		w := httptest.NewRecorder()
		require.ErrorIs(t, server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://example.com/hello.%C4%B0nc", nil)), frankenphp.ErrInvalidScriptPath)
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "invalid script path", w.Body.String())

		w = httptest.NewRecorder()
		require.ErrorIs(t, server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://example.com/hello.txt", nil)), frankenphp.ErrInvalidScriptPath)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("workers_by_path_and_request_matcher", func(t *testing.T) {
		server1, _ := frankenphp.NewServer(testDataDir)
		server2, _ := frankenphp.NewServer(testDataDir)
		initServers(
			t,
			frankenphp.WithPhpIni(map[string]string{"display_errors": "1"}),
			frankenphp.WithServer(server1),
			frankenphp.WithServer(server2),
			frankenphp.WithWorkers("global", testDataDir+"worker-with-counter.php", 1),
			frankenphp.WithWorkers("counter", testDataDir+"worker-with-counter.php", 1, frankenphp.WithWorkerServerScope(server1)),
			frankenphp.WithWorkers("match", testDataDir+"worker-with-counter.php", 1,
				frankenphp.WithWorkerServerScope(server2),
				frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
					return strings.HasPrefix(r.URL.Path, "/match/")
				}),
			),
		)

		body1 := serverGet(t, server1, "http://example.com/worker-with-counter.php")
		body2 := serverGet(t, server1, "http://example.com/worker-with-counter.php")
		body3 := serverGet(t, server2, "http://example.com/match/anything")
		body4 := serverGet(t, server2, "http://example.com/match/anything")
		body5 := serverGet(t, server2, "http://example.com/index.php")
		w := httptest.NewRecorder()
		err6 := server1.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://example.com/match/anything", nil))

		assert.Equal(t, "requests:1", body1, "could not access the worker by path on server 1")
		assert.Equal(t, "requests:2", body2, "could not access the worker by path on server 1")
		assert.Equal(t, "requests:1", body3, "could not access the worker by matcher on server 2")
		assert.Equal(t, "requests:2", body4, "could not access the worker by matcher on server 2")
		assert.Contains(t, body5, "I am by birth a Genevese (i not set)", "could not access the worker by path on server 2")
		assert.ErrorIs(t, err6, frankenphp.ErrInvalidScriptPath, "the matcher worker is scoped to server 2, so server 1 has no script for this path")
		assert.Equal(t, "requests:1", serverGet(t, server2, "http://example.com/worker-with-counter.php"), "only server 2 falls back to the global worker")
	})

	t.Run("request_matcher_clears_script_vars", func(t *testing.T) {
		// worker filenames are resolved, so a symlinked checkout path would leave SCRIPT_NAME empty
		root, err := filepath.EvalSymlinks(testDataDir)
		require.NoError(t, err)

		server, _ := frankenphp.NewServer(root)
		initServers(
			t,
			frankenphp.WithServer(server),
			frankenphp.WithWorkers("match", filepath.Join(root, "server-globals.php"), 1,
				frankenphp.WithWorkerServerScope(server),
				frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
					return strings.HasPrefix(r.URL.Path, "/match/")
				}),
			),
		)

		// without the matcher, "/server-globals.php/extra" is split into SCRIPT_NAME and PATH_INFO (control)
		unmatched := serverGet(t, server, "http://example.com/server-globals.php/extra")
		assert.Contains(t, unmatched, "SCRIPT_NAME: /server-globals.php\n")
		assert.Contains(t, unmatched, "PATH_INFO: /extra\n")

		// the matched worker bypasses path splitting: SCRIPT_NAME names the worker, PATH_INFO stays empty
		matched := serverGet(t, server, "http://example.com/match/server-globals.php/extra")
		assert.Contains(t, matched, "SCRIPT_NAME: /server-globals.php\n")
		assert.Contains(t, matched, "PHP_SELF: /server-globals.php\n")
		assert.Contains(t, matched, "PATH_INFO:\n")
		assert.Contains(t, matched, "DOCUMENT_URI:\n")
		assert.Contains(t, matched, "SCRIPT_FILENAME: "+filepath.Join(root, "server-globals.php")+"\n")
		assert.Contains(t, matched, "REQUEST_URI: /match/server-globals.php/extra\n")
	})

	t.Run("worker_env_inheritance", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerEnv(map[string]string{
			"FROM_SERVER_ENV": "original",
			"FROM_WORKER_ENV": "overridden",
		}))
		initServers(
			t,
			frankenphp.WithPhpIni(map[string]string{"variables_order": "EGPCS"}),
			frankenphp.WithServer(server),
			frankenphp.WithWorkers(
				"env",
				testDataDir+"env/env.php",
				1,
				frankenphp.WithWorkerServerScope(server),
				frankenphp.WithWorkerEnv(map[string]string{
					"FROM_WORKER_ENV": "original",
				}),
			),
		)

		body := serverGet(t, server, "http://example.com/env/env.php?keys[]=FROM_SERVER_ENV&keys[]=FROM_WORKER_ENV")

		assert.Equal(
			t,
			"FROM_SERVER_ENV=original,FROM_WORKER_ENV=original",
			body,
			"should contain the server env and not override the worker env",
		)
	})

	t.Run("error_on_duplicate_worker_filenames", func(t *testing.T) {
		t.Cleanup(frankenphp.Shutdown)

		server, _ := frankenphp.NewServer(testDataDir)
		err := frankenphp.Init(
			frankenphp.WithServer(server),
			frankenphp.WithWorkers("worker1", testDataDir+"worker-with-counter.php", 1, frankenphp.WithWorkerServerScope(server)),
			frankenphp.WithWorkers("worker2", testDataDir+"worker-with-counter.php", 1, frankenphp.WithWorkerServerScope(server)),
		)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "two workers in a server cannot have the same filename")
	})

	t.Run("error_on_request_matcher_without_server_scope", func(t *testing.T) {
		t.Cleanup(frankenphp.Shutdown)

		err := frankenphp.Init(
			frankenphp.WithWorkers("global", testDataDir+"worker-with-counter.php", 1,
				frankenphp.WithWorkerMatcher(func(*http.Request) bool { return true }),
			),
		)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "no server scope")
	})

	// re-registering a Server must not trip the duplicate filename check on its own workers
	t.Run("reregistration_after_shutdown", func(t *testing.T) {
		server, err := frankenphp.NewServer(testDataDir)
		require.NoError(t, err)

		opts := []frankenphp.Option{
			frankenphp.WithServer(server),
			frankenphp.WithWorkers("counter", testDataDir+"worker-with-counter.php", 1,
				frankenphp.WithWorkerServerScope(server),
			),
		}

		initServers(t, opts...)
		assert.Equal(t, "requests:1", serverGet(t, server, "http://example.com/worker-with-counter.php"))
		assert.Equal(t, "server_0", server.Name())

		frankenphp.Shutdown()

		initServers(t, opts...)
		assert.Equal(t, "requests:1", serverGet(t, server, "http://example.com/worker-with-counter.php"))
		assert.Equal(t, "server_0", server.Name())
	})

	t.Run("error_on_missing_registration", func(t *testing.T) {
		server, _ := frankenphp.NewServer(testDataDir)

		assert.ErrorIs(t, server.ServeHTTP(nil, nil), frankenphp.ErrNotRunning)
		r, err := frankenphp.NewRequestWithContext(httptest.NewRequest(http.MethodGet, "/index.php", nil))
		require.NoError(t, err)
		assert.ErrorIs(t, frankenphp.ServeHTTP(nil, r), frankenphp.ErrNotRunning)
	})

	t.Run("server_logger", func(t *testing.T) {
		logger, buf := newTestLogger(t)
		server, _ := frankenphp.NewServer(testDataDir, frankenphp.WithServerLogger(logger))
		initServers(t, frankenphp.WithServer(server))

		_ = serverGet(t, server, "http://example.com/log-frankenphp_log.php")
		_ = serverGet(t, server, "http://example.com/log-frankenphp_log.php")

		assert.Contains(t, buf.String(), "some error message")
	})
}

func TestWorkerServesCaseVariantsOfItsPath(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(testDataDir, "worker-with-counter.php"))
	require.NoError(t, err)

	for _, scoped := range []bool{true, false} {
		t.Run(fmt.Sprintf("scoped=%t", scoped), func(t *testing.T) {
			root := t.TempDir()
			workerFile := filepath.Join(root, "sub", "worker.php")
			require.NoError(t, os.Mkdir(filepath.Dir(workerFile), 0o755))
			require.NoError(t, os.WriteFile(workerFile, script, 0o644))
			if _, err := os.Stat(filepath.Join(root, "sub", "WORKER.PHP")); err != nil {
				t.Skip("requires a case-insensitive file system")
			}

			server, err := frankenphp.NewServer(root)
			require.NoError(t, err)
			var workerOptions []frankenphp.WorkerOption
			if scoped {
				workerOptions = append(workerOptions, frankenphp.WithWorkerServerScope(server))
			}
			initServers(t, frankenphp.WithServer(server), frankenphp.WithWorkers("worker", workerFile, 1, workerOptions...))

			for i, path := range []string{"/sub/worker.php", "/sub/Worker.PHP", "/SUB/worker.php/info"} {
				assert.Equal(t, fmt.Sprintf("requests:%d", i+1), serverGet(t, server, "http://example.com"+path), path)
			}
		})
	}
}
