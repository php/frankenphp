// In all tests, headers added to requests are copied on the heap using strings.Clone.
// This was originally a workaround for https://github.com/golang/go/issues/65286#issuecomment-1920087884 (fixed in Go 1.22),
// but this allows to catch panics occurring in real life but not when the string is in the internal binary memory.

package frankenphp_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dunglas/frankenphp"
	"github.com/dunglas/frankenphp/internal/fastabs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testDataDir = ""

type testOptions struct {
	workerScript       string
	watch              []string
	nbWorkers          int
	env                map[string]string
	nbParallelRequests int
	realServer         bool
	logger             *slog.Logger
	initOpts           []frankenphp.Option
	requestOpts        []frankenphp.RequestOption
	phpIni             map[string]string
}

func runTest(t *testing.T, test func(func(http.ResponseWriter, *http.Request), *httptest.Server, int), opts *testOptions) {
	if opts == nil {
		opts = &testOptions{}
	}
	if opts.nbParallelRequests == 0 {
		opts.nbParallelRequests = 100
	}

	cwd, _ := os.Getwd()
	testDataDir := cwd + "/testdata/"

	initOpts := []frankenphp.Option{frankenphp.WithLogger(opts.logger)}
	if opts.workerScript != "" {
		workerOpts := []frankenphp.WorkerOption{
			frankenphp.WithWorkerEnv(opts.env),
			frankenphp.WithWorkerWatchMode(opts.watch),
		}
		initOpts = append(initOpts, frankenphp.WithWorkers("workerName", testDataDir+opts.workerScript, opts.nbWorkers, workerOpts...))
	}
	initOpts = append(initOpts, opts.initOpts...)
	if opts.phpIni != nil {
		initOpts = append(initOpts, frankenphp.WithPhpIni(opts.phpIni))
	}

	err := frankenphp.Init(initOpts...)
	require.NoError(t, err)
	defer frankenphp.Shutdown()

	opts.requestOpts = append(opts.requestOpts, frankenphp.WithRequestDocumentRoot(testDataDir, false))

	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r, opts.requestOpts...)
		assert.NoError(t, err)

		err = frankenphp.ServeHTTP(w, req)
		if _, rejected := errors.AsType[frankenphp.ErrRejected](err); err != nil && !rejected {
			assert.Fail(t, fmt.Sprintf("Received unexpected error:\n%+v", err))
		}
	}

	var ts *httptest.Server
	if opts.realServer {
		ts = httptest.NewServer(http.HandlerFunc(handler))
		defer ts.Close()
	}

	var wg sync.WaitGroup
	wg.Add(opts.nbParallelRequests)
	for i := 0; i < opts.nbParallelRequests; i++ {
		go func(i int) {
			// Deferred so a t.Skip/t.Fatalf from a non-main goroutine (which
			// triggers runtime.Goexit) still decrements the WaitGroup.
			defer wg.Done()
			test(handler, ts, i)
		}(i)
	}

	wg.Wait()
}

func testRequest(req *http.Request, handler func(http.ResponseWriter, *http.Request), t *testing.T) (string, *http.Response) {
	t.Helper()

	w := httptest.NewRecorder()
	handler(w, req)
	resp := w.Result()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return string(body), resp
}

func testGet(url string, handler func(http.ResponseWriter, *http.Request), t *testing.T) (string, *http.Response) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)

	return testRequest(req, handler, t)
}

func testPost(url string, body string, handler func(http.ResponseWriter, *http.Request), t *testing.T) (string, *http.Response) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, url, nil)
	req.Body = io.NopCloser(strings.NewReader(body))

	return testRequest(req, handler, t)
}

func TestMain(m *testing.M) {
	flag.Parse()

	if !testing.Verbose() {
		slog.SetDefault(slog.New(slog.DiscardHandler))
	}

	// setup custom environment var for TestWorkerHasOSEnvironmentVariableInSERVER and TestPhpIni
	if os.Setenv("CUSTOM_OS_ENV_VARIABLE", "custom_env_variable_value") != nil || os.Setenv("LITERAL_ZERO", "0") != nil {
		fmt.Println("Failed to set environment variable for tests")
		os.Exit(1)
	}

	cwd, _ := os.Getwd()
	testDataDir = cwd + strings.Clone("/testdata/")

	os.Exit(m.Run())
}

func TestHelloWorld_module(t *testing.T) { testHelloWorld(t, nil) }
func TestHelloWorld_worker(t *testing.T) {
	testHelloWorld(t, &testOptions{workerScript: "index.php"})
}
func testHelloWorld(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/index.php?i=%d", i), handler, t)
		assert.Equal(t, fmt.Sprintf("I am by birth a Genevese (%d)", i), body)
	}, opts)
}

func TestMissingScript(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, resp := testGet("http://example.com/missing.php", handler, t)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Equal(t, "No input file specified.\n", body)
	}, nil)
}

func TestCachedScriptBecomesUnavailable(t *testing.T) {
	for _, validateTimestamps := range []string{"0", "1"} {
		t.Run("validate_timestamps="+validateTimestamps, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)

			script := filepath.Join(dir, "index.php")
			require.NoError(t, os.WriteFile(script, []byte("<?php echo 'ok';"), 0o644))
			// opcache doesn't cache files modified less than 2 seconds ago
			old := time.Now().Add(-time.Hour)
			require.NoError(t, os.Chtimes(script, old, old))

			require.NoError(t, frankenphp.Init(frankenphp.WithNumThreads(1), frankenphp.WithPhpIni(map[string]string{
				"opcache.enable":              "1",
				"opcache.validate_timestamps": validateTimestamps,
			})))
			t.Cleanup(frankenphp.Shutdown)

			get := func() (int, string) {
				req, err := frankenphp.NewRequestWithContext(
					httptest.NewRequest(http.MethodGet, "http://example.com/index.php", nil),
					frankenphp.WithRequestDocumentRoot(dir, false),
				)
				require.NoError(t, err)
				w := httptest.NewRecorder()
				require.NoError(t, frankenphp.ServeHTTP(w, req))

				return w.Code, w.Body.String()
			}

			for range 2 {
				code, body := get()
				require.Equal(t, http.StatusOK, code)
				require.Equal(t, "ok", body)
			}

			if runtime.GOOS != "windows" && os.Geteuid() != 0 {
				require.NoError(t, os.Chmod(script, 0))
				code, body := get()
				assert.Equal(t, http.StatusForbidden, code)
				assert.Equal(t, "Access denied.\n", body)
			}

			require.NoError(t, os.Remove(script))
			code, body := get()
			assert.Equal(t, http.StatusNotFound, code)
			assert.Equal(t, "No input file specified.\n", body)
		})
	}
}

func TestEnvVarsInPhpIni(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/ini.php?key=default_socket_timeout", handler, t)
		assert.Equal(t, "default_socket_timeout:0", body)
	}, &testOptions{
		phpIni: map[string]string{
			"default_socket_timeout": "${LITERAL_ZERO}",
		},
	})
}

func TestFinishRequest_module(t *testing.T) { testFinishRequest(t, &testOptions{}) }
func TestFinishRequest_worker(t *testing.T) {
	testFinishRequest(t, &testOptions{workerScript: "finish-request.php"})
}
func testFinishRequest(t *testing.T, opts *testOptions) {
	var buf fmt.Stringer
	opts.logger, buf = newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/finish-request.php?i=%d", i), handler, t)
		assert.Equal(t, fmt.Sprintf("This is output %d\n", i), body)

		// The write after frankenphp_finish_request() must be silently
		// discarded, not treated as an aborted connection that bails out the
		// script: the log line after it must still be reached.
		require.Eventually(t, func() bool {
			return strings.Contains(buf.String(), fmt.Sprintf("reached after finish_request %d", i))
		}, 2*time.Second, 10*time.Millisecond)
	}, opts)
}

func TestServerVariable_module(t *testing.T) {
	testServerVariable(t, nil)
}
func TestServerVariable_worker(t *testing.T) {
	testServerVariable(t, &testOptions{workerScript: "server-variable.php", nbWorkers: 1})
}
func testServerVariable(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("POST", fmt.Sprintf("http://example.com/server-variable.php/baz/bat?foo=a&bar=b&i=%d#hash", i), strings.NewReader("foo"))
		req.SetBasicAuth(strings.Clone("kevin"), strings.Clone("password"))
		req.Header.Add(strings.Clone("Content-Type"), strings.Clone("text/plain"))
		req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 80}))
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "[REMOTE_HOST]")
		assert.Contains(t, body, "[REMOTE_USER] => kevin")
		assert.Contains(t, body, "[PHP_AUTH_USER] => kevin")
		assert.Contains(t, body, "[PHP_AUTH_PW] => password")
		assert.Contains(t, body, "[HTTP_AUTHORIZATION] => Basic a2V2aW46cGFzc3dvcmQ=")
		assert.Contains(t, body, "[DOCUMENT_ROOT]")
		assert.Contains(t, body, "[PHP_SELF] => /server-variable.php/baz/bat")
		assert.Contains(t, body, "[CONTENT_TYPE] => text/plain")
		assert.Contains(t, body, fmt.Sprintf("[QUERY_STRING] => foo=a&bar=b&i=%d#hash", i))
		assert.Contains(t, body, fmt.Sprintf("[REQUEST_URI] => /server-variable.php/baz/bat?foo=a&bar=b&i=%d#hash", i))
		assert.Contains(t, body, "[CONTENT_LENGTH]")
		assert.Contains(t, body, "[REMOTE_ADDR]")
		assert.Contains(t, body, "[REMOTE_PORT]")
		assert.Contains(t, body, "[REQUEST_SCHEME] => http")
		assert.Contains(t, body, "[DOCUMENT_URI]")
		assert.Contains(t, body, "[AUTH_TYPE]")
		assert.Contains(t, body, "[REMOTE_IDENT]")
		assert.Contains(t, body, "[REQUEST_METHOD] => POST")
		assert.Contains(t, body, "[SERVER_NAME] => example.com")
		assert.Contains(t, body, "[SERVER_ADDR] => 192.0.2.1")
		assert.Contains(t, body, "[SERVER_PROTOCOL] => HTTP/1.1")
		assert.Contains(t, body, "[SCRIPT_FILENAME]")
		assert.Contains(t, body, "[SERVER_SOFTWARE] => FrankenPHP")
		assert.Contains(t, body, "[REQUEST_TIME_FLOAT]")
		assert.Contains(t, body, "[REQUEST_TIME]")
		assert.Contains(t, body, "[SERVER_PORT] => 80")

		req = httptest.NewRequest("QUERY", "http://example.com/server-variable.php", nil)
		body, _ = testRequest(req, handler, t)
		assert.Contains(t, body, "[REQUEST_METHOD] => QUERY")
		assert.NotContains(t, body, "[REMOTE_USER] => kevin")
		assert.NotContains(t, body, "[PHP_AUTH_USER]")
		assert.NotContains(t, body, "[PHP_AUTH_PW]")
	}, opts)
}

func TestRequestEnvOverridesRequestInfo_module(t *testing.T) {
	testRequestEnvOverridesRequestInfo(t, &testOptions{})
}
func TestRequestEnvOverridesRequestInfo_worker(t *testing.T) {
	testRequestEnvOverridesRequestInfo(t, &testOptions{workerScript: "server-variable.php"})
}
func testRequestEnvOverridesRequestInfo(t *testing.T, opts *testOptions) {
	opts.requestOpts = append(opts.requestOpts, frankenphp.WithRequestEnv(map[string]string{
		"CONTENT_TYPE":    "env/content-type",
		"PATH_TRANSLATED": "/env/path/translated",
		"QUERY_STRING":    "env=query",
		"REMOTE_USER":     "env-user",
		"REQUEST_METHOD":  "ENV",
	}))

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("POST", fmt.Sprintf("http://example.com/server-variable.php/baz/bat?i=%d", i), strings.NewReader("foo"))
		req.SetBasicAuth("client-user", "password")
		req.Header.Add("Content-Type", "text/plain")
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "[CONTENT_TYPE] => env/content-type")
		assert.Contains(t, body, "[PATH_TRANSLATED] => /env/path/translated")
		assert.Contains(t, body, "[QUERY_STRING] => env=query")
		assert.Contains(t, body, "[REMOTE_USER] => env-user")
		assert.Contains(t, body, "[REQUEST_METHOD] => ENV")
	}, opts)
}

func TestPathInfo_module(t *testing.T) { testPathInfo(t, nil) }
func TestPathInfo_worker(t *testing.T) {
	testPathInfo(t, &testOptions{workerScript: "server-variable.php"})
}
func testPathInfo(t *testing.T, opts *testOptions) {
	path := strings.Clone("/server-variable.php/pathinfo")

	runTest(t, func(_ func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		handler := func(w http.ResponseWriter, r *http.Request) {
			requestURI := r.URL.RequestURI()
			r.URL.Path = path

			rewriteRequest, err := frankenphp.NewRequestWithContext(r,
				frankenphp.WithRequestDocumentRoot(testDataDir, false),
				frankenphp.WithRequestEnv(map[string]string{"REQUEST_URI": requestURI}),
			)
			assert.NoError(t, err)

			err = frankenphp.ServeHTTP(w, rewriteRequest)
			assert.NoError(t, err)
		}

		body, _ := testGet(fmt.Sprintf("http://example.com/pathinfo/%d", i), handler, t)

		assert.Contains(t, body, "[PATH_INFO] => /pathinfo")
		assert.Contains(t, body, fmt.Sprintf("[REQUEST_URI] => /pathinfo/%d", i))
		assert.Contains(t, body, "[PATH_TRANSLATED] =>")
		assert.Contains(t, body, "[SCRIPT_NAME] => /server-variable.php")

	}, opts)
}

func TestScriptStatIgnoresPathInfo_module(t *testing.T) { testScriptStatIgnoresPathInfo(t, nil) }
func TestScriptStatIgnoresPathInfo_worker(t *testing.T) {
	testScriptStatIgnoresPathInfo(t, &testOptions{workerScript: "script-stat.php"})
}
func testScriptStatIgnoresPathInfo(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet("http://example.com/script-stat.php/echo.php", handler, t)
		assert.Equal(t, "script "+filepath.Join(testDataDir, "echo.php"), body)

		body, _ = testGet("http://example.com/script-stat.php", handler, t)
		assert.Equal(t, "script unset", body)
	}, opts)
}

func TestDotSegmentsResolvedBeforeSplit(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/dirindex/index.php/../../hello.php?i=%d", i), handler, t)
		assert.Equal(t, "Hello from PHP", body)

		// "%" path matchers clean the escaped path, where these are not dot segments
		for _, p := range []string{
			"/dirindex/index.php/..%2f..%2fhello.php",
			"/dirindex/index.php/%2e%2e/%2e%2e/hello.php",
			"/public/tool.php%2f..%2f..%2fadmin%2ftool.php",
		} {
			body, resp := testGet(fmt.Sprintf("http://example.com%s?i=%d", p, i), handler, t)

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, p)
			assert.Contains(t, body, "invalid request path", p)
		}

		body, _ = testGet(fmt.Sprintf("http://example.com/hello.php/a%%2fb?i=%d", i), handler, t)
		assert.Equal(t, "Hello from PHP", body)
	}, nil)
}

func TestOpaqueRequestTargetRejected(t *testing.T) {
	runTest(t, func(_ func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		r, err := http.ReadRequest(bufio.NewReader(strings.NewReader("GET x:admin HTTP/1.1\r\nHost: example.com\r\n\r\n")))
		require.NoError(t, err)
		require.Equal(t, "admin", r.URL.Opaque)

		// front controller: every path is served by the same script
		original := r.Clone(r.Context())
		r.URL.Path = "/server-variable.php"

		req, err := frankenphp.NewRequestWithContext(r,
			frankenphp.WithRequestDocumentRoot(testDataDir, false),
			frankenphp.WithOriginalRequest(original),
		)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		_ = frankenphp.ServeHTTP(w, req)
		body := w.Body.String()

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, body, "invalid request path")
		assert.NotContains(t, body, "[REQUEST_URI] => admin")
	}, &testOptions{nbParallelRequests: 1})
}

func TestHeaders_module(t *testing.T) { testHeaders(t, nil) }
func TestHeaders_worker(t *testing.T) { testHeaders(t, &testOptions{workerScript: "headers.php"}) }
func testHeaders(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, resp := testGet(fmt.Sprintf("http://example.com/headers.php?i=%d", i), handler, t)

		assert.Equal(t, "Hello", body)
		assert.Equal(t, 201, resp.StatusCode)
		assert.Equal(t, "bar", resp.Header.Get("Foo"))
		assert.Equal(t, "bar2", resp.Header.Get("Foo2"))
		assert.Equal(t, "bar3", resp.Header.Get("Foo3"), "header without whitespace after colon")
		assert.Empty(t, resp.Header.Get("Invalid"))
		assert.Equal(t, fmt.Sprintf("%d", i), resp.Header.Get("I"))
	}, opts)
}

func TestResponseHeaders_module(t *testing.T) { testResponseHeaders(t, nil) }
func TestResponseHeaders_worker(t *testing.T) {
	testResponseHeaders(t, &testOptions{workerScript: "response-headers.php"})
}
func testResponseHeaders(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, resp := testGet(fmt.Sprintf("http://example.com/response-headers.php?i=%d", i), handler, t)

		if i%3 != 0 {
			assert.Equal(t, i+100, resp.StatusCode)
		} else {
			assert.Equal(t, 200, resp.StatusCode)
		}

		assert.Contains(t, body, "'X-Powered-By' => 'PH")
		assert.Contains(t, body, "'Foo' => 'bar',")
		assert.Contains(t, body, "'Foo2' => 'bar2',")
		assert.Contains(t, body, fmt.Sprintf("'I' => '%d',", i))
		assert.NotContains(t, body, "Invalid")
	}, opts)
}

func TestInput_module(t *testing.T) { testInput(t, nil) }
func TestInput_worker(t *testing.T) { testInput(t, &testOptions{workerScript: "input.php"}) }
func testInput(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, resp := testPost("http://example.com/input.php", fmt.Sprintf("post data %d", i), handler, t)

		assert.Equal(t, fmt.Sprintf("post data %d", i), body)
		assert.Equal(t, "bar", resp.Header.Get("Foo"))
	}, opts)
}

func TestPostSuperGlobals_module(t *testing.T) { testPostSuperGlobals(t, nil) }
func TestPostSuperGlobals_worker(t *testing.T) {
	testPostSuperGlobals(t, &testOptions{workerScript: "super-globals.php"})
}
func testPostSuperGlobals(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		formData := url.Values{"baz": {"bat"}, "i": {fmt.Sprintf("%d", i)}}
		req := httptest.NewRequest("POST", fmt.Sprintf("http://example.com/super-globals.php?foo=bar&iG=%d", i), strings.NewReader(formData.Encode()))
		req.Header.Set("Content-Type", strings.Clone("application/x-www-form-urlencoded"))
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "'foo' => 'bar'")
		assert.Contains(t, body, fmt.Sprintf("'i' => '%d'", i))
		assert.Contains(t, body, "'baz' => 'bat'")
		assert.Contains(t, body, fmt.Sprintf("'iG' => '%d'", i))
	}, opts)
}

func TestRequestSuperGlobal_module(t *testing.T) { testRequestSuperGlobal(t, nil) }
func TestRequestSuperGlobal_worker(t *testing.T) {
	phpIni := make(map[string]string)
	phpIni["auto_globals_jit"] = "1"
	testRequestSuperGlobal(t, &testOptions{workerScript: "request-superglobal.php", phpIni: phpIni})
}
func testRequestSuperGlobal(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		// Test with both GET and POST parameters
		// $_REQUEST should contain merged data from both
		formData := url.Values{"post_key": {fmt.Sprintf("post_value_%d", i)}}
		req := httptest.NewRequest("POST", fmt.Sprintf("http://example.com/request-superglobal.php?get_key=get_value_%d", i), strings.NewReader(formData.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		body, _ := testRequest(req, handler, t)

		// Verify $_REQUEST contains both GET and POST data for the current request
		assert.Contains(t, body, fmt.Sprintf("'get_key' => 'get_value_%d'", i))
		assert.Contains(t, body, fmt.Sprintf("'post_key' => 'post_value_%d'", i))
	}, opts)
}

func TestRequestSuperGlobalConditional_worker(t *testing.T) {
	// This test verifies that $_REQUEST works correctly when accessed conditionally
	// in worker mode. The first request does NOT access $_REQUEST, but subsequent
	// requests do. This tests the "re-arm" mechanism for JIT auto globals.
	//
	// The bug scenario:
	// - Request 1 (i=1): includes file, $_REQUEST initialized with val=1
	// - Request 3 (i=3): includes file from cache, $_REQUEST should have val=3
	// If the bug exists, $_REQUEST would still have val=1 from request 1.
	phpIni := make(map[string]string)
	phpIni["auto_globals_jit"] = "1"
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		if i%2 == 0 {
			// Even requests: don't use $_REQUEST
			body, _ := testGet(fmt.Sprintf("http://example.com/request-superglobal-conditional.php?val=%d", i), handler, t)
			assert.Contains(t, body, "SKIPPED")
			assert.Contains(t, body, fmt.Sprintf("'val' => '%d'", i))
		} else {
			// Odd requests: use $_REQUEST
			body, _ := testGet(fmt.Sprintf("http://example.com/request-superglobal-conditional.php?use_request=1&val=%d", i), handler, t)
			assert.Contains(t, body, "REQUEST:")
			assert.Contains(t, body, "REQUEST_COUNT:2", "$_REQUEST should have ONLY current request's data (2 keys: use_request and val)")
			assert.Contains(t, body, fmt.Sprintf("'val' => '%d'", i), "request data is not present")
			assert.Contains(t, body, "'use_request' => '1'")
			assert.Contains(t, body, "VAL_CHECK:MATCH", "BUG: $_REQUEST contains stale data from previous request! Body: "+body)
		}
	}, &testOptions{workerScript: "request-superglobal-conditional.php", phpIni: phpIni})
}

func TestCookies_module(t *testing.T) { testCookies(t, nil) }
func TestCookies_worker(t *testing.T) { testCookies(t, &testOptions{workerScript: "cookies.php"}) }
func testCookies(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", "http://example.com/cookies.php", nil)
		req.AddCookie(&http.Cookie{Name: "foo", Value: "bar"})
		req.AddCookie(&http.Cookie{Name: "i", Value: fmt.Sprintf("%d", i)})
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "'foo' => 'bar'")
		assert.Contains(t, body, fmt.Sprintf("'i' => '%d'", i))
	}, opts)
}

func TestMalformedCookie(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", "http://example.com/cookies.php", nil)
		req.Header.Add("Cookie", "foo =bar; ===;;==;  .dot.=val  ;\x00 ; PHPSESSID=1234")
		// Multiple Cookie header should be joined https://www.rfc-editor.org/rfc/rfc7540#section-8.1.2.5
		req.Header.Add("Cookie", "secondCookie=test; secondCookie=overwritten")
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "'foo_' => 'bar'")
		assert.Contains(t, body, "'_dot_' => 'val  '")

		// PHPSESSID should still be present since we remove the null byte
		assert.Contains(t, body, "'PHPSESSID' => '1234'")

		// The cookie in the second headers should be present,
		// but it should not be overwritten by following values
		assert.Contains(t, body, "'secondCookie' => 'test'")

	}, &testOptions{nbParallelRequests: 1})
}

func TestSession_module(t *testing.T) { testSession(t, nil) }
func TestSession_worker(t *testing.T) {
	testSession(t, &testOptions{workerScript: "session.php"})
}
func testSession(t *testing.T, opts *testOptions) {
	if opts == nil {
		opts = &testOptions{}
	}
	opts.realServer = true

	runTest(t, func(_ func(http.ResponseWriter, *http.Request), ts *httptest.Server, i int) {
		jar, err := cookiejar.New(&cookiejar.Options{})
		assert.NoError(t, err)

		client := &http.Client{Jar: jar}

		resp1, err := client.Get(ts.URL + "/session.php")
		assert.NoError(t, err)

		body1, _ := io.ReadAll(resp1.Body)
		assert.Equal(t, "Count: 0\n", string(body1))

		resp2, err := client.Get(ts.URL + "/session.php")
		assert.NoError(t, err)

		body2, _ := io.ReadAll(resp2.Body)
		assert.Equal(t, "Count: 1\n", string(body2))
	}, opts)
}

const phpInfoTestComponent = "test/component<&>"

func init() {
	frankenphp.AddPHPInfoEntry(phpInfoTestComponent, "example.com/fork<&> v2.0.0")
}

func TestPhpInfo_module(t *testing.T) { testPhpInfo(t, nil) }
func TestPhpInfo_worker(t *testing.T) { testPhpInfo(t, &testOptions{workerScript: "phpinfo.php"}) }
func testPhpInfo(t *testing.T, opts *testOptions) {
	var logOnce sync.Once
	var registerOnce sync.Once
	lateKey := fmt.Sprintf("%s/%d", t.Name(), time.Now().UnixNano())
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		registerOnce.Do(func() {
			body, _ := testGet("http://example.com/phpinfo.php", handler, t)
			assert.NotContains(t, body, lateKey)
			frankenphp.AddPHPInfoEntry(lateKey, "registered after phpinfo")
		})
		body, _ := testGet(fmt.Sprintf("http://example.com/phpinfo.php?i=%d", i), handler, t)

		logOnce.Do(func() {
			t.Log(body)
		})

		assert.Contains(t, body, `<tr><td class="e">FrankenPHP </td><td class="v">`)
		assert.Contains(t, body, fmt.Sprintf("i=%d", i))
		assert.Contains(t, body, runtime.Version())
		assert.Contains(t, body, `<tr><td class="e">`+lateKey+` </td><td class="v">registered after phpinfo </td></tr>`)
		assert.Contains(t, body, `<tr><td class="e">test/component&lt;&amp;&gt; </td><td class="v">example.com/fork&lt;&amp;&gt; v2.0.0 </td></tr>`)
	}, opts)
}

func TestPhpInfoForkChild_module(t *testing.T) { testPhpInfoForkChild(t, nil) }
func TestPhpInfoForkChild_worker(t *testing.T) {
	testPhpInfoForkChild(t, &testOptions{workerScript: "phpinfo-fork.php"})
}
func testPhpInfoForkChild(t *testing.T, opts *testOptions) {
	if opts == nil {
		opts = &testOptions{}
	}
	opts.nbParallelRequests = 1
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/phpinfo-fork.php", handler, t)
		if body == "pcntl-unavailable" {
			t.Skip("pcntl/posix not fully loaded")
		}
		require.Equal(t, "child-safe", body)
	}, opts)
}

func TestDoubleForkGrandchild_module(t *testing.T) { testDoubleForkGrandchild(t, nil) }
func TestDoubleForkGrandchild_worker(t *testing.T) {
	testDoubleForkGrandchild(t, &testOptions{workerScript: "double-fork.php"})
}
func testDoubleForkGrandchild(t *testing.T, opts *testOptions) {
	if opts == nil {
		opts = &testOptions{}
	}
	opts.nbParallelRequests = 1
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/double-fork.php", handler, t)
		if body == "pcntl-unavailable" {
			t.Skip("pcntl/posix not fully loaded")
		}
		require.Equal(t, "grandchild-alive", body)
	}, opts)
}

func TestPersistentObject_module(t *testing.T) { testPersistentObject(t, nil) }
func TestPersistentObject_worker(t *testing.T) {
	testPersistentObject(t, &testOptions{workerScript: "persistent-object.php"})
}
func testPersistentObject(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/persistent-object.php?i=%d", i), handler, t)

		assert.Equal(t, fmt.Sprintf(`request: %d
class exists: 1
id: obj1
object id: 1`, i), body)
	}, opts)
}

func TestAutoloader_module(t *testing.T) { testAutoloader(t, nil) }
func TestAutoloader_worker(t *testing.T) {
	testAutoloader(t, &testOptions{workerScript: "autoloader.php"})
}
func testAutoloader(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/autoloader.php?i=%d", i), handler, t)

		assert.Equal(t, fmt.Sprintf(`request %d
my_autoloader`, i), body)
	}, opts)
}

func TestLog_error_log_module(t *testing.T) { testLog_error_log(t, &testOptions{}) }
func TestLog_error_log_worker(t *testing.T) {
	testLog_error_log(t, &testOptions{workerScript: "log-error_log.php"})
}
func testLog_error_log(t *testing.T, opts *testOptions) {
	var buf fmt.Stringer
	opts.logger, buf = newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/log-error_log.php?i=%d", i), nil)
		w := httptest.NewRecorder()
		handler(w, req)

		assert.Contains(t, buf.String(), fmt.Sprintf("request %d", i))
	}, opts)
}

func TestLog_php_error_module(t *testing.T) { testLog_php_error(t, &testOptions{}) }
func TestLog_php_error_worker(t *testing.T) {
	testLog_php_error(t, &testOptions{workerScript: "log-php_error.php"})
}
func testLog_php_error(t *testing.T, opts *testOptions) {
	var buf fmt.Stringer
	opts.phpIni = map[string]string{"log_errors": "1", "display_errors": "0"}
	opts.logger, buf = newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/log-php_error.php?i=%d", i), nil)
		w := httptest.NewRecorder()
		handler(w, req)

		assert.Contains(t, buf.String(), fmt.Sprintf(`level=WARN msg="PHP Warning:  request %d in `, i))
	}, opts)
}

func TestLog_frankenphp_log_module(t *testing.T) { testLog_frankenphp_log(t, &testOptions{}) }
func TestLog_frankenphp_log_worker(t *testing.T) {
	testLog_frankenphp_log(t, &testOptions{workerScript: "log-frankenphp_log.php"})
}
func testLog_frankenphp_log(t *testing.T, opts *testOptions) {
	var buf fmt.Stringer
	opts.logger, buf = newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/log-frankenphp_log.php?i=%d", i), nil)
		w := httptest.NewRecorder()
		handler(w, req)

		logs := buf.String()
		assert.NotContains(t, logs, "some cyclic message")
		for _, message := range []string{
			`level=INFO msg="default level message"`,
			fmt.Sprintf(`level=DEBUG msg="some debug message %d" "key int"=1`, i),
			fmt.Sprintf(`level=INFO msg="some info message %d" "key string"=string`, i),
			fmt.Sprintf(`level=WARN msg="some warn message %d"`, i),
			fmt.Sprintf(`level=ERROR msg="some error message %d" err="[a v]"`, i),
			fmt.Sprintf(`level=INFO msg="some null message %d" 8=<nil>`, i),
			fmt.Sprintf(`level=INFO msg="cyclic rejected %d" err="Failed to log message: converting attrs: cannot convert a recursive array"`, i),
			fmt.Sprintf(`level=INFO msg="some shared message %d"`, i),
		} {
			assert.Contains(t, logs, message)
		}
	}, opts)
}

func TestConnectionAbort_module(t *testing.T) { testConnectionAbort(t, &testOptions{}) }
func TestConnectionAbort_worker(t *testing.T) {
	testConnectionAbort(t, &testOptions{workerScript: "connection_status.php"})
}
func testConnectionAbort(t *testing.T, opts *testOptions) {
	opts.nbParallelRequests = 1

	testFinish := func(finish string) {
		t.Run(fmt.Sprintf("finish=%s", finish), func(t *testing.T) {
			var buf syncBuffer
			opts.logger = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

			runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
				req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/connection_status.php?i=%d&finish=%s", i, finish), nil)
				w := httptest.NewRecorder()

				ctx, cancel := context.WithCancel(req.Context())
				req = req.WithContext(ctx)
				cancel()
				handler(w, req)

				for !strings.Contains(buf.String(), fmt.Sprintf("request %d: 1", i)) {
				}
			}, opts)
		})
	}

	testFinish("0")
	testFinish("1")
}

func TestConnectionAbortDuringRequestStartup(t *testing.T) {
	for _, implicitFlush := range []string{"0", "1"} {
		t.Run("implicit_flush="+implicitFlush, func(t *testing.T) {
			logger, buf := newTestLogger(t)

			runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
				// exceeding max_input_vars displays a warning while $_GET is populated, before the script runs
				req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/connection_status.php?i=%d%s", i, strings.Repeat("&v[]=", 1000)), nil)

				ctx, cancel := context.WithCancel(req.Context())
				req = req.WithContext(ctx)
				cancel()
				handler(httptest.NewRecorder(), req)

				assert.Contains(t, buf.String(), fmt.Sprintf("request %d: 1", i))
			}, &testOptions{
				nbParallelRequests: 1,
				logger:             logger,
				phpIni: map[string]string{
					"display_errors":         "1",
					"display_startup_errors": "1",
					"output_buffering":       "0",
					"implicit_flush":         implicitFlush,
				},
			})

			assert.NotContains(t, buf.String(), "Restarting unhealthy thread")
		})
	}
}

func TestException_module(t *testing.T) { testException(t, &testOptions{}) }
func TestException_worker(t *testing.T) {
	testException(t, &testOptions{workerScript: "exception.php"})
}
func testException(t *testing.T, opts *testOptions) {
	if opts.phpIni == nil {
		opts.phpIni = map[string]string{}
	}
	opts.phpIni["display_errors"] = "1"

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/exception.php?i=%d", i), handler, t)

		assert.Contains(t, body, "hello")
		assert.Contains(t, body, fmt.Sprintf(`Uncaught Exception: request %d`, i))
	}, opts)
}

func TestNegativeExitStatus_module(t *testing.T) { testNegativeExitStatus(t, &testOptions{}) }
func TestNegativeExitStatus_worker(t *testing.T) {
	testNegativeExitStatus(t, &testOptions{workerScript: "exit.php"})
}
func testNegativeExitStatus(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet("http://example.com/exit.php?status=-1", handler, t)

		assert.Equal(t, "exiting", body)
	}, opts)
}

func TestEarlyHints_module(t *testing.T) { testEarlyHints(t, &testOptions{}) }
func TestEarlyHints_worker(t *testing.T) {
	testEarlyHints(t, &testOptions{workerScript: "early-hints.php"})
}
func testEarlyHints(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		var earlyHintReceived bool
		trace := &httptrace.ClientTrace{
			Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
				switch code {
				case http.StatusEarlyHints:
					assert.Equal(t, "</style.css>; rel=preload; as=style", header.Get("Link"))
					assert.Equal(t, strconv.Itoa(i), header.Get("Request"))

					earlyHintReceived = true
				}

				return nil
			},
		}
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/early-hints.php?i=%d", i), nil)
		w := NewRecorder()
		w.ClientTrace = trace
		handler(w, req)

		assert.Equal(t, strconv.Itoa(i), w.Header().Get("Request"))
		assert.Equal(t, "", w.Header().Get("Link"))

		assert.True(t, earlyHintReceived)
	}, opts)
}

type streamResponseRecorder struct {
	*httptest.ResponseRecorder
	writeCallback func(buf []byte)
}

func (srr *streamResponseRecorder) Write(buf []byte) (int, error) {
	srr.writeCallback(buf)

	return srr.ResponseRecorder.Write(buf)
}

func TestFlush_module(t *testing.T) { testFlush(t, &testOptions{}) }
func TestFlush_worker(t *testing.T) {
	testFlush(t, &testOptions{workerScript: "flush.php"})
}
func testFlush(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		var j int

		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/flush.php?i=%d", i), nil)
		w := &streamResponseRecorder{httptest.NewRecorder(), func(buf []byte) {
			if j == 0 {
				assert.Equal(t, []byte("He"), buf)
			} else {
				assert.Equal(t, fmt.Appendf(nil, "llo %d", i), buf)
			}

			j++
		}}
		handler(w, req)

		assert.Equal(t, 2, j)
	}, opts)
}

func TestLargeRequest_module(t *testing.T) {
	testLargeRequest(t, &testOptions{})
}
func TestLargeRequest_worker(t *testing.T) {
	testLargeRequest(t, &testOptions{workerScript: "large-request.php"})
}
func testLargeRequest(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testPost(
			fmt.Sprintf("http://example.com/large-request.php?i=%d", i),
			strings.Repeat("f", 6_048_576),
			handler,
			t,
		)

		assert.Contains(t, body, fmt.Sprintf("Request body size: 6048576 (%d)", i))
	}, opts)
}

func TestVersion(t *testing.T) {
	v := frankenphp.Version()

	assert.GreaterOrEqual(t, v.MajorVersion, 8)
	assert.GreaterOrEqual(t, v.MinorVersion, 0)
	assert.GreaterOrEqual(t, v.ReleaseVersion, 0)
	assert.GreaterOrEqual(t, v.VersionID, 0)
	assert.NotEmpty(t, v.Version, 0)
}

func TestFiberNoCgo_module(t *testing.T) { testFiberNoCgo(t, &testOptions{}) }
func TestFiberNonCgo_worker(t *testing.T) {
	testFiberNoCgo(t, &testOptions{workerScript: "fiber-no-cgo.php"})
}
func testFiberNoCgo(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/fiber-no-cgo.php?i=%d", i), handler, t)
		assert.Equal(t, body, fmt.Sprintf("Fiber %d", i))
	}, opts)
}

func TestFiberBasic_module(t *testing.T) { testFiberBasic(t, &testOptions{}) }
func TestFiberBasic_worker(t *testing.T) {
	testFiberBasic(t, &testOptions{workerScript: "fiber-basic.php"})
}
func testFiberBasic(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/fiber-basic.php?i=%d", i), handler, t)
		assert.Equal(t, body, fmt.Sprintf("Fiber %d", i))
	}, opts)
}

func TestRequestHeaders_module(t *testing.T) { testRequestHeaders(t, &testOptions{}) }
func TestRequestHeaders_worker(t *testing.T) {
	testRequestHeaders(t, &testOptions{workerScript: "request-headers.php"})
}
func testRequestHeaders(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/request-headers.php?i=%d", i), nil)
		req.Header.Add(strings.Clone("Content-Type"), strings.Clone("text/plain"))
		req.Header.Add(strings.Clone("Frankenphp-I"), strings.Clone(strconv.Itoa(i)))
		body, _ := testRequest(req, handler, t)

		assert.Contains(t, body, "[Content-Type] => text/plain")
		assert.Contains(t, body, fmt.Sprintf("[Frankenphp-I] => %d", i))
		assert.Contains(t, body, "[Host] => example.com")
	}, opts)
}

func TestHostHeaderField_module(t *testing.T) { testHostHeaderField(t, &testOptions{}) }
func TestHostHeaderField_worker(t *testing.T) {
	testHostHeaderField(t, &testOptions{workerScript: "host-header-field.php"})
}
func testHostHeaderField(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		// net/http keeps a "host" field sent next to :authority in the header map of HTTP/2 requests
		req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/host-header-field.php?i=%d", i), nil)
		req.Header.Add(strings.Clone("Host"), strings.Clone("admin.example.com"))
		body, _ := testRequest(req, handler, t)

		assert.Equal(t, "HTTP_HOST: example.com, SERVER_NAME: example.com, Host: example.com", body)
	}, opts)
}

func TestFailingWorker(t *testing.T) {
	t.Cleanup(frankenphp.Shutdown)

	err := frankenphp.Init(
		frankenphp.WithWorkers("failing worker", "testdata/failing-worker.php", 4, frankenphp.WithWorkerMaxFailures(1)),
		frankenphp.WithNumThreads(5),
	)
	assert.Error(t, err, "should return an immediate error if workers fail on startup")
}

func TestEnv_module(t *testing.T) {
	testEnv(t, &testOptions{nbParallelRequests: 1, phpIni: map[string]string{"variables_order": "EGPCS"}})
}
func TestEnv_worker(t *testing.T) {
	testEnv(t, &testOptions{nbParallelRequests: 1, workerScript: "env/test-env.php", phpIni: map[string]string{"variables_order": "EGPCS"}})
}

// testEnv cannot be run in parallel due to https://github.com/golang/go/issues/63567
func testEnv(t *testing.T, opts *testOptions) {
	assert.NoError(t, os.Setenv("EMPTY", ""))

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		body, _ := testGet(fmt.Sprintf("http://example.com/env/test-env.php?var=%d", i), handler, t)

		// execute the script as regular php script
		cmd := exec.Command("php", "testdata/env/test-env.php", strconv.Itoa(i))
		stdoutStderr, err := cmd.CombinedOutput()
		if err != nil {
			// php is not installed or other issue, use the hardcoded output below:
			stdoutStderr = []byte("Set MY_VAR successfully.\nMY_VAR = HelloWorld\nMY_VAR not found in $_ENV.\nMY_VAR not found in $_SERVER.\nUnset MY_VAR successfully.\nMY_VAR is unset.\nMY_VAR set to empty successfully.\nMY_VAR = \nUnset NON_EXISTING_VAR successfully.\nInvalid value was not inserted.\n")
		}

		assert.Equal(t, string(stdoutStderr), body)
	}, opts)
}

func TestEnvIsResetInNonWorkerMode(t *testing.T) {
	assert.NoError(t, os.Setenv("test", ""))
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		putResult, _ := testGet(fmt.Sprintf("http://example.com/env/putenv.php?key=test&put=%d", i), handler, t)

		assert.Equal(t, fmt.Sprintf("test=%d", i), putResult, "putenv and then echo getenv")

		getResult, _ := testGet("http://example.com/env/putenv.php?key=test", handler, t)

		assert.Equal(t, "test=", getResult, "putenv should be reset across requests")
	}, &testOptions{})
}

func TestGetenvWithJIT(t *testing.T) {
	if runtime.GOARCH == "386" {
		t.Skip("the OPcache JIT of PHP 8.2 to 8.4 crashes on 32-bit x86 Alpine")
	}

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		if body, _ := testGet("http://example.com/ini.php?key=opcache.jit", handler, t); body == "opcache.jit:" {
			t.Skip("OPcache is not loaded")
		}

		body, _ := testGet("http://example.com/env/getenv-jit.php", handler, t)
		assert.Equal(t, "secret", body)
	}, &testOptions{phpIni: map[string]string{
		"opcache.enable":          "1",
		"opcache.jit":             "function",
		"opcache.jit_buffer_size": "16M",
	}})
}

// putenv() must stay inside the thread-local sandbox and never mutate the
// process-global OS environment, so a secret set by application code cannot leak
// to the Go/Caddy side or to child processes (proc_open, exec, ...).
func TestPutenvDoesNotLeakToOSEnvironment(t *testing.T) {
	const key = "FRANKENPHP_PUTENV_LEAK"
	const secret = "server-side-secret"
	assert.NoError(t, os.Setenv(key, ""))
	t.Cleanup(func() { _ = os.Unsetenv(key) })

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		putResult, _ := testGet(fmt.Sprintf("http://example.com/env/putenv.php?key=%s&put=%s", key, secret), handler, t)
		assert.Equal(t, key+"="+secret, putResult, "putenv is visible to getenv within the sandbox")

		assert.Empty(t, os.Getenv(key), "putenv must not leak into the OS environment")

		childOut, _ := exec.Command("printenv", key).Output()
		assert.Empty(t, strings.TrimSpace(string(childOut)), "child process must not inherit the putenv value")
	}, &testOptions{nbParallelRequests: 1})
}

// putenv() in a shutdown function must not leave the next script on the thread a freed sandbox.
func TestPutenvInShutdownFunction(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		for range 3 {
			body, _ := testGet("http://example.com/env/putenv-in-shutdown.php?put=1", handler, t)
			assert.Equal(t, "false", body)
		}
	}, &testOptions{nbParallelRequests: 1, initOpts: []frankenphp.Option{frankenphp.WithNumThreads(1)}})
}

// TODO: should it actually get reset in worker mode?
func TestEnvIsNotResetInWorkerMode(t *testing.T) {
	assert.NoError(t, os.Setenv("index", ""))
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		putResult, _ := testGet(fmt.Sprintf("http://example.com/env/remember-env.php?index=%d", i), handler, t)

		assert.Equal(t, "success", putResult, "putenv and then echo getenv")

		getResult, _ := testGet("http://example.com/env/remember-env.php", handler, t)

		assert.Equal(t, "success", getResult, "putenv should not be reset across worker requests")
	}, &testOptions{workerScript: "env/remember-env.php"})
}

// reproduction of https://github.com/php/frankenphp/issues/1674
func TestPreparedEnvIsVisibleToGetenv_module(t *testing.T) {
	testPreparedEnvIsVisibleToGetenv(t, &testOptions{nbParallelRequests: 1})
}
func TestPreparedEnvIsVisibleToGetenv_worker(t *testing.T) {
	testPreparedEnvIsVisibleToGetenv(t, &testOptions{
		workerScript: "env/prepared-env-getenv.php",
	})
}
func testPreparedEnvIsVisibleToGetenv(t *testing.T, opts *testOptions) {
	if opts.phpIni == nil {
		opts.phpIni = map[string]string{}
	}
	opts.phpIni["variables_order"] = "EGPCS"
	opts.requestOpts = append(opts.requestOpts,
		frankenphp.WithRequestEnv(map[string]string{"FRANKENPHP_TEST_PHP_SERVER_ENV_IN_GETENV": "hello"}),
	)

	expectedEnv := "'hello'"
	if opts.workerScript != "" {
		// workers don't populate $_ENV regardless of variables_order
		expectedEnv = "NULL"
	}

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/env/prepared-env-getenv.php", handler, t)
		assert.Equal(t, fmt.Sprintf("getenv='hello'\nserver='hello'\nenv=%s\n", expectedEnv), body)
	}, opts)
}

// $_ENV mustn't be filled with prepared_env without E in variables_order
func TestPreparedEnvIsNotInEnvWithoutVariablesOrderE(t *testing.T) {
	opts := &testOptions{
		nbParallelRequests: 1,
		phpIni:             map[string]string{"variables_order": "GPCS"},
	}
	opts.requestOpts = append(opts.requestOpts,
		frankenphp.WithRequestEnv(map[string]string{"FRANKENPHP_TEST_PHP_SERVER_ENV_IN_GETENV": "hello"}),
	)
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/env/prepared-env-getenv.php", handler, t)
		assert.Equal(t, "getenv='hello'\nserver='hello'\nenv=NULL\n", body)
	}, opts)
}

func TestPreparedEnvSurvivesPutenv_module(t *testing.T) {
	testPreparedEnvSurvivesPutenv(t, &testOptions{nbParallelRequests: 1})
}
func TestPreparedEnvSurvivesPutenv_worker(t *testing.T) {
	testPreparedEnvSurvivesPutenv(t, &testOptions{
		workerScript: "env/prepared-env-survives-putenv.php",
	})
}
func testPreparedEnvSurvivesPutenv(t *testing.T, opts *testOptions) {
	opts.requestOpts = append(opts.requestOpts,
		frankenphp.WithRequestEnv(map[string]string{"FRANKENPHP_PREPARED": "prepared_value"}),
	)
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/env/prepared-env-survives-putenv.php", handler, t)
		assert.Equal(t, "before='prepared_value'\nprepared='prepared_value'\nput='put_value'\n", body)
	}, opts)
}

// reproduction of https://github.com/php/frankenphp/issues/1061
func TestModificationsToEnvPersistAcrossRequests(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		for range 3 {
			result, _ := testGet("http://example.com/env/overwrite-env.php", handler, t)
			assert.Equal(t, "custom_value", result, "a var directly added to $_ENV should persist")
		}
	}, &testOptions{
		workerScript: "env/overwrite-env.php",
		phpIni:       map[string]string{"variables_order": "EGPCS"},
	})
}

func TestFileUpload_module(t *testing.T) { testFileUpload(t, &testOptions{}) }
func TestFileUpload_worker(t *testing.T) {
	testFileUpload(t, &testOptions{workerScript: "file-upload.php"})
}
func testFileUpload(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		requestBody := &bytes.Buffer{}
		writer := multipart.NewWriter(requestBody)
		part, _ := writer.CreateFormFile("file", "foo.txt")
		_, err := part.Write([]byte("bar"))
		require.NoError(t, err)

		require.NoError(t, writer.Close())

		req := httptest.NewRequest("POST", "http://example.com/file-upload.php", requestBody)
		req.Header.Add("Content-Type", writer.FormDataContentType())

		body, _ := testRequest(req, handler, t)

		assert.Contains(t, string(body), "Upload OK")
	}, opts)
}

func ExampleServeHTTP() {
	if err := frankenphp.Init(); err != nil {
		panic(err)
	}
	defer frankenphp.Shutdown()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Drop headers whose name contains an underscore or a dot: CGI maps
		// dashes to underscores and PHP maps dots to underscores, so "Foo_Bar"
		// and "Foo.Bar" would both be indistinguishable from "Foo-Bar" in
		// $_SERVER and could spoof any header an app or proxy trusts.
		// Whitelist any you genuinely need.
		for name := range r.Header {
			if strings.ContainsAny(name, "_.") {
				delete(r.Header, name)
			}
		}

		req, err := frankenphp.NewRequestWithContext(r, frankenphp.WithRequestDocumentRoot("/path/to/document/root", false))
		if err != nil {
			panic(err)
		}

		if err := frankenphp.ServeHTTP(w, req); err != nil {
			panic(err)
		}
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func BenchmarkHelloWorld(b *testing.B) {
	require.NoError(b, frankenphp.Init())
	b.Cleanup(frankenphp.Shutdown)

	cwd, _ := os.Getwd()
	testDataDir := cwd + "/testdata/"

	opt := frankenphp.WithRequestDocumentRoot(testDataDir, false)
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r, opt)
		require.NoError(b, err)

		require.NoError(b, frankenphp.ServeHTTP(w, req))
	}

	req := httptest.NewRequest("GET", "http://example.com/index.php", nil)
	w := httptest.NewRecorder()

	for b.Loop() {
		handler(w, req)
	}
}

func BenchmarkEcho(b *testing.B) {
	require.NoError(b, frankenphp.Init())
	b.Cleanup(frankenphp.Shutdown)

	cwd, _ := os.Getwd()
	testDataDir := cwd + "/testdata/"

	opt := frankenphp.WithRequestDocumentRoot(testDataDir, false)
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r, opt)
		require.NoError(b, err)

		require.NoError(b, frankenphp.ServeHTTP(w, req))
	}

	const body = `{
		"squadName": "Super hero squad",
		"homeTown": "Metro City",
		"formed": 2016,
		"secretBase": "Super tower",
		"active": true,
		"members": [
		  {
			"name": "Molecule Man",
			"age": 29,
			"secretIdentity": "Dan Jukes",
			"powers": ["Radiation resistance", "Turning tiny", "Radiation blast"]
		  },
		  {
			"name": "Madame Uppercut",
			"age": 39,
			"secretIdentity": "Jane Wilson",
			"powers": [
			  "Million tonne punch",
			  "Damage resistance",
			  "Superhuman reflexes"
			]
		  },
		  {
			"name": "Eternal Flame",
			"age": 1000000,
			"secretIdentity": "Unknown",
			"powers": [
			  "Immortality",
			  "Heat Immunity",
			  "Inferno",
			  "Teleportation",
			  "Interdimensional travel"
			]
		  }
		]
	  }`

	r := strings.NewReader(body)
	req := httptest.NewRequest("POST", "http://example.com/echo.php", r)
	w := httptest.NewRecorder()

	for b.Loop() {
		r.Reset(body)
		handler(w, req)
	}
}

func BenchmarkServerSuperGlobal(b *testing.B) {
	require.NoError(b, frankenphp.Init())
	b.Cleanup(frankenphp.Shutdown)

	cwd, _ := os.Getwd()
	testDataDir := cwd + "/testdata/"

	// Mimics headers of a request sent by Firefox to GitHub
	headers := http.Header{}
	headers.Add(strings.Clone("Accept"), strings.Clone("text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"))
	headers.Add(strings.Clone("Accept-Encoding"), strings.Clone("gzip, deflate, br"))
	headers.Add(strings.Clone("Accept-Language"), strings.Clone("fr,fr-FR;q=0.8,en-US;q=0.5,en;q=0.3"))
	headers.Add(strings.Clone("Cache-Control"), strings.Clone("no-cache"))
	headers.Add(strings.Clone("Connection"), strings.Clone("keep-alive"))
	headers.Add(strings.Clone("Cookie"), strings.Clone("user_session=myrandomuuid; __Host-user_session_same_site=myotherrandomuuid; dotcom_user=dunglas; logged_in=yes; _foo=barbarbarbarbarbar; _device_id=anotherrandomuuid; color_mode=foobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobar; preferred_color_mode=light; tz=Europe%2FParis; has_recent_activity=1"))
	headers.Add(strings.Clone("DNT"), strings.Clone("1"))
	headers.Add(strings.Clone("Host"), strings.Clone("example.com"))
	headers.Add(strings.Clone("Pragma"), strings.Clone("no-cache"))
	headers.Add(strings.Clone("Sec-Fetch-Dest"), strings.Clone("document"))
	headers.Add(strings.Clone("Sec-Fetch-Mode"), strings.Clone("navigate"))
	headers.Add(strings.Clone("Sec-Fetch-Site"), strings.Clone("cross-site"))
	headers.Add(strings.Clone("Sec-GPC"), strings.Clone("1"))
	headers.Add(strings.Clone("Upgrade-Insecure-Requests"), strings.Clone("1"))
	headers.Add(strings.Clone("User-Agent"), strings.Clone("Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:122.0) Gecko/20100101 Firefox/122.0"))

	// Env vars available in a typical Docker container
	env := map[string]string{
		"HOSTNAME":        "a88e81aa22e4",
		"PHP_INI_DIR":     "/usr/local/etc/php",
		"HOME":            "/root",
		"GODEBUG":         "cgocheck=0",
		"PHP_LDFLAGS":     "-Wl,-O1 -pie",
		"PHP_CFLAGS":      "-fstack-protector-strong -fpic -fpie -O2 -D_LARGEFILE_SOURCE -D_FILE_OFFSET_BITS=64",
		"PHP_VERSION":     "8.3.2",
		"GPG_KEYS":        "1198C0117593497A5EC5C199286AF1F9897469DC C28D937575603EB4ABB725861C0779DC5C0A9DE4 AFD8691FDAEDF03BDF6E460563F15A9B715376CA",
		"PHP_CPPFLAGS":    "-fstack-protector-strong -fpic -fpie -O2 -D_LARGEFILE_SOURCE -D_FILE_OFFSET_BITS=64",
		"PHP_ASC_URL":     "https://www.php.net/distributions/php-8.3.2.tar.xz.asc",
		"PHP_URL":         "https://www.php.net/distributions/php-8.3.2.tar.xz",
		"PATH":            "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"XDG_CONFIG_HOME": "/config",
		"XDG_DATA_HOME":   "/data",
		"PHPIZE_DEPS":     "autoconf dpkg-dev file g++ gcc libc-dev make pkg-config re2c",
		"PWD":             "/app",
		"PHP_SHA256":      "4ffa3e44afc9c590e28dc0d2d31fc61f0139f8b335f11880a121b9f9b9f0634e",
	}

	preparedEnv := frankenphp.PrepareEnv(env)

	opts := []frankenphp.RequestOption{frankenphp.WithRequestDocumentRoot(testDataDir, false), frankenphp.WithRequestPreparedEnv(preparedEnv)}
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r, opts...)
		require.NoError(b, err)

		r.Header = headers

		require.NoError(b, frankenphp.ServeHTTP(w, req))
	}

	req := httptest.NewRequest("GET", "http://example.com/server-variable.php", nil)
	w := httptest.NewRecorder()

	for b.Loop() {
		handler(w, req)
	}
}

func BenchmarkUncommonHeaders(b *testing.B) {
	require.NoError(b, frankenphp.Init())
	b.Cleanup(frankenphp.Shutdown)

	cwd, _ := os.Getwd()
	testDataDir := cwd + "/testdata/"

	// Mimics headers of a request sent by Firefox to GitHub
	headers := http.Header{}
	headers.Add(strings.Clone("Accept"), strings.Clone("text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"))
	headers.Add(strings.Clone("Accept-Encoding"), strings.Clone("gzip, deflate, br"))
	headers.Add(strings.Clone("Accept-Language"), strings.Clone("fr,fr-FR;q=0.8,en-US;q=0.5,en;q=0.3"))
	headers.Add(strings.Clone("Cache-Control"), strings.Clone("no-cache"))
	headers.Add(strings.Clone("Connection"), strings.Clone("keep-alive"))
	headers.Add(strings.Clone("Cookie"), strings.Clone("user_session=myrandomuuid; __Host-user_session_same_site=myotherrandomuuid; dotcom_user=dunglas; logged_in=yes; _foo=barbarbarbarbarbar; _device_id=anotherrandomuuid; color_mode=foobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobarfoobar; preferred_color_mode=light; tz=Europe%2FParis; has_recent_activity=1"))
	headers.Add(strings.Clone("DNT"), strings.Clone("1"))
	headers.Add(strings.Clone("Host"), strings.Clone("example.com"))
	headers.Add(strings.Clone("Pragma"), strings.Clone("no-cache"))
	headers.Add(strings.Clone("Sec-Fetch-Dest"), strings.Clone("document"))
	headers.Add(strings.Clone("Sec-Fetch-Mode"), strings.Clone("navigate"))
	headers.Add(strings.Clone("Sec-Fetch-Site"), strings.Clone("cross-site"))
	headers.Add(strings.Clone("Sec-GPC"), strings.Clone("1"))
	headers.Add(strings.Clone("Upgrade-Insecure-Requests"), strings.Clone("1"))
	headers.Add(strings.Clone("User-Agent"), strings.Clone("Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:122.0) Gecko/20100101 Firefox/122.0"))
	// Some uncommon headers
	headers.Add(strings.Clone("X-Super-Custom"), strings.Clone("Foo"))
	headers.Add(strings.Clone("Super-Super-Custom"), strings.Clone("Foo"))
	headers.Add(strings.Clone("Super-Super-Custom"), strings.Clone("Bar"))
	headers.Add(strings.Clone("Very-Custom"), strings.Clone("1"))

	opt := frankenphp.WithRequestDocumentRoot(testDataDir, false)
	handler := func(w http.ResponseWriter, r *http.Request) {
		req, err := frankenphp.NewRequestWithContext(r, opt)
		require.NoError(b, err)

		r.Header = headers

		require.NoError(b, frankenphp.ServeHTTP(w, req))
	}

	req := httptest.NewRequest("GET", "http://example.com/server-variable.php", nil)
	w := httptest.NewRecorder()

	for b.Loop() {
		handler(w, req)
	}
}

func TestRejectInvalidHeaders_module(t *testing.T) { testRejectInvalidHeaders(t, &testOptions{}) }
func TestRejectInvalidHeaders_worker(t *testing.T) {
	testRejectInvalidHeaders(t, &testOptions{workerScript: "headers.php"})
}
func testRejectInvalidHeaders(t *testing.T, opts *testOptions) {
	invalidHeaders := [][]string{
		{"Content-Length", "-1"},
		{"Content-Length", "something"},
	}
	for _, header := range invalidHeaders {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			req := httptest.NewRequest("GET", "http://example.com/headers.php", nil)
			req.Header.Add(header[0], header[1])
			body, resp := testRequest(req, handler, t)

			assert.Equal(t, 400, resp.StatusCode)
			assert.Contains(t, body, "invalid")
		}, opts)
	}
}

func TestFlushEmptyResponse_module(t *testing.T) { testFlushEmptyResponse(t, &testOptions{}) }
func TestFlushEmptyResponse_worker(t *testing.T) {
	testFlushEmptyResponse(t, &testOptions{workerScript: "only-headers.php"})
}

func testFlushEmptyResponse(t *testing.T, opts *testOptions) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		_, resp := testGet("http://example.com/only-headers.php", handler, t)
		assert.Equal(t, 204, resp.StatusCode)
	}, opts)
}

// Worker mode will clean up unreferenced streams between requests
// Make sure referenced streams are not cleaned up
func TestFileStreamInWorkerMode(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		resp1, _ := testGet("http://example.com/file-stream.php", handler, t)
		assert.Equal(t, resp1, "word1")

		resp2, _ := testGet("http://example.com/file-stream.php", handler, t)
		assert.Equal(t, resp2, "word2")

		resp3, _ := testGet("http://example.com/file-stream.php", handler, t)
		assert.Equal(t, resp3, "word3")
	}, &testOptions{workerScript: "file-stream.php", nbParallelRequests: 1, nbWorkers: 1})
}

func TestURLRewriterRestartsBetweenRequests_worker(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		testGet(fmt.Sprintf("http://example.com/worker-url-rewriter.php?leak=%d", i), handler, t)

		body, _ := testGet("http://example.com/worker-url-rewriter.php", handler, t)
		assert.Equal(t, "true", body, "the URL rewriter must restart in each request")
	}, &testOptions{workerScript: "worker-url-rewriter.php", nbParallelRequests: 1, nbWorkers: 1})
}

// To run this fuzzing test use: go test -fuzz FuzzRequest
// TODO: Cover more potential cases
func FuzzRequest(f *testing.F) {
	absPath, _ := fastabs.FastAbs("./testdata/")

	f.Add("hello world")
	f.Add("😀😅🙃🤩🥲🤪😘😇😉🐘🧟")
	f.Add("%00%11%%22%%33%%44%%55%%66%%77%%88%%99%%aa%%bb%%cc%%dd%%ee%%ff")
	f.Add("\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f")
	f.Fuzz(func(t *testing.T, fuzzedString string) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			req := httptest.NewRequest("GET", "http://example.com/server-variable", nil)
			req.URL = &url.URL{RawQuery: "test=" + fuzzedString, Path: "/server-variable.php/" + fuzzedString}
			req.Header.Add(strings.Clone("Fuzzed"), strings.Clone(fuzzedString))
			req.Header.Add(strings.Clone("Content-Type"), fuzzedString)
			body, resp := testRequest(req, handler, t)

			// The response status must be 400 if the request path contains null bytes
			if strings.Contains(req.URL.Path, "\x00") {
				assert.Equal(t, 400, resp.StatusCode)
				assert.Contains(t, body, "invalid request path")

				return
			}

			// dot segments are resolved before the split, so PATH_INFO isn't the fuzzed string
			if strings.Contains(req.URL.Path, "/.") {
				return
			}

			// The fuzzed string must be present in the path
			assert.Contains(t, body, fmt.Sprintf("[PATH_INFO] => /%s", fuzzedString))
			assert.Contains(t, body, fmt.Sprintf("[PATH_TRANSLATED] => %s", filepath.Join(absPath, fuzzedString)))

			// Headers should always be present even if empty
			assert.Contains(t, body, fmt.Sprintf("[CONTENT_TYPE] => %s", fuzzedString))
			assert.Contains(t, body, fmt.Sprintf("[HTTP_FUZZED] => %s", fuzzedString))
		}, &testOptions{workerScript: "request-headers.php"})
	})
}

// FuzzResponseHeaders exercises add_response_header (frankenphp.c), FrankenPHP's
// own copy of the response header list into a PHP array. The header line is
// base64-encoded so arbitrary bytes reach it unmangled by HTTP transport.
func FuzzResponseHeaders(f *testing.F) {
	f.Add("X-Foo: bar")
	f.Add("X-Foo:bar")
	f.Add("X-Foo :  bar  ")
	f.Add(":no-name")
	f.Add("no-colon-at-all")
	f.Add("X-Foo: ")
	f.Add("")
	f.Add(strings.Repeat("X-Foo: bar", 1000))

	f.Fuzz(func(t *testing.T, headerLine string) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			encoded := base64.StdEncoding.EncodeToString([]byte(headerLine))
			req := httptest.NewRequest("GET", "http://example.com/fuzz-response-header.php?h="+url.QueryEscape(encoded), nil)
			body, resp := testRequest(req, handler, t)

			assert.Equal(t, 200, resp.StatusCode)
			assert.True(t, json.Valid([]byte(body)), "frankenphp_response_headers() must always return valid JSON, got: %s", body)
		}, nil)
	})
}

// FuzzPersistZvalRoundtrip exercises zval.h's persistent_zval_persist/
// _to_request/_free recursive tree walk: FrankenPHP's own mechanism for
// carrying values across the request/persistent memory boundary (used by
// worker state), not php-src itself. Nesting depth and width are
// fuzzer-controlled, since unbounded native recursion (no depth guard) is
// the interesting bug class here, not the value shapes themselves.
func FuzzPersistZvalRoundtrip(f *testing.F) {
	// Check the compiled-in hook once, not in every seed's concurrent requests.
	func() {
		require.NoError(f, frankenphp.Init())
		defer frankenphp.Shutdown()

		root, err := fastabs.FastAbs("./testdata")
		require.NoError(f, err)
		req := httptest.NewRequest("GET", "http://example.com/fuzz-persist-roundtrip.php", nil)
		req, err = frankenphp.NewRequestWithContext(req, frankenphp.WithRequestDocumentRoot(root, false))
		require.NoError(f, err)
		w := httptest.NewRecorder()
		require.NoError(f, frankenphp.ServeHTTP(w, req))
		require.Equal(f, http.StatusOK, w.Code)
		if w.Body.String() == "SKIP" {
			f.Skip("FRANKENPHP_TEST not set; skipping persistent_zval roundtrip fuzzing")
		}
	}()

	f.Add(0, 1)
	f.Add(1, 1)
	f.Add(10, 2)
	f.Add(100, 1)
	f.Add(1000, 1)
	f.Add(-1, -1)

	f.Fuzz(func(t *testing.T, depth, width int) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			req := httptest.NewRequest("GET", fmt.Sprintf("http://example.com/fuzz-persist-roundtrip.php?depth=%d&width=%d", depth, width), nil)
			body, resp := testRequest(req, handler, t)

			if body == "SKIP" {
				t.Skip("FRANKENPHP_TEST not set; skipping persistent_zval roundtrip fuzzing")
			}

			assert.Equal(t, 200, resp.StatusCode)
			assert.NotContains(t, body, "MISMATCH", "roundtrip changed the value for depth=%d width=%d", depth, width)
		}, nil)
	})
}

func TestSessionHandlerReset_worker(t *testing.T) {
	runTest(t, func(_ func(http.ResponseWriter, *http.Request), ts *httptest.Server, i int) {
		// Request 1: Set a custom session handler and start session
		resp1, err := http.Get(ts.URL + "/session-handler.php?action=set_handler_and_start&value=test1")
		assert.NoError(t, err)
		body1, _ := io.ReadAll(resp1.Body)
		_ = resp1.Body.Close()

		body1Str := string(body1)
		assert.Contains(t, body1Str, "HANDLER_SET_AND_STARTED")
		assert.Contains(t, body1Str, "session.save_handler=user")

		// Request 2: Start session without setting a custom handler
		// The user handler from request 1 is preserved (mod_user_names persist),
		// so session_start() should work without crashing.
		resp2, err := http.Get(ts.URL + "/session-handler.php?action=start_without_handler")
		assert.NoError(t, err)
		body2, _ := io.ReadAll(resp2.Body)
		_ = resp2.Body.Close()

		body2Str := string(body2)

		// session_start() should succeed (handlers are preserved)
		assert.Contains(t, body2Str, "SESSION_START_RESULT=true",
			"session_start() should succeed.\nResponse: %s", body2Str)

		// No errors or exceptions should occur
		assert.NotContains(t, body2Str, "ERROR:",
			"No errors expected.\nResponse: %s", body2Str)
		assert.NotContains(t, body2Str, "EXCEPTION:",
			"No exceptions expected.\nResponse: %s", body2Str)

	}, &testOptions{
		workerScript:       "session-handler.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
		realServer:         true,
	})
}

func TestSessionHandlerPreLoopPreserved_worker(t *testing.T) {
	runTest(t, func(_ func(http.ResponseWriter, *http.Request), ts *httptest.Server, i int) {
		// Request 1: Check that the pre-loop session handler is preserved
		resp1, err := http.Get(ts.URL + "/worker-with-session-handler.php?action=check")
		assert.NoError(t, err)
		body1, _ := io.ReadAll(resp1.Body)
		_ = resp1.Body.Close()

		body1Str := string(body1)
		t.Logf("Request 1 response: %s", body1Str)
		assert.Contains(t, body1Str, "HANDLER_PRESERVED",
			"Session handler set before loop should be preserved")
		assert.Contains(t, body1Str, "save_handler=user",
			"session.save_handler should remain 'user'")

		// Request 2: Use the session - should work with pre-loop handler
		resp2, err := http.Get(ts.URL + "/worker-with-session-handler.php?action=use_session")
		assert.NoError(t, err)
		body2, _ := io.ReadAll(resp2.Body)
		_ = resp2.Body.Close()

		body2Str := string(body2)
		t.Logf("Request 2 response: %s", body2Str)
		assert.Contains(t, body2Str, "SESSION_OK",
			"Session should work with pre-loop handler.\nResponse: %s", body2Str)
		assert.NotContains(t, body2Str, "ERROR:",
			"No errors expected.\nResponse: %s", body2Str)
		assert.NotContains(t, body2Str, "EXCEPTION:",
			"No exceptions expected.\nResponse: %s", body2Str)

		// Request 3: Check handler is still preserved after using session
		resp3, err := http.Get(ts.URL + "/worker-with-session-handler.php?action=check")
		assert.NoError(t, err)
		body3, _ := io.ReadAll(resp3.Body)
		_ = resp3.Body.Close()

		body3Str := string(body3)
		t.Logf("Request 3 response: %s", body3Str)
		assert.Contains(t, body3Str, "HANDLER_PRESERVED",
			"Session handler should still be preserved after use")

	}, &testOptions{
		workerScript:       "worker-with-session-handler.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
		realServer:         true,
	})
}

func TestSessionNoLeakBetweenRequests_worker(t *testing.T) {
	runTest(t, func(_ func(http.ResponseWriter, *http.Request), ts *httptest.Server, i int) {
		// Client A: Set a secret value in session
		clientA := &http.Client{}
		resp1, err := clientA.Get(ts.URL + "/session-leak.php?action=set&value=secret_A&client_id=clientA")
		assert.NoError(t, err)
		body1, _ := io.ReadAll(resp1.Body)
		_ = resp1.Body.Close()

		body1Str := string(body1)
		t.Logf("Client A set session: %s", body1Str)
		assert.Contains(t, body1Str, "SESSION_SET")
		assert.Contains(t, body1Str, "secret=secret_A")

		// Client B: Check that session is empty (no cookie, should not see Client A's data)
		clientB := &http.Client{}
		resp2, err := clientB.Get(ts.URL + "/session-leak.php?action=check_empty")
		assert.NoError(t, err)
		body2, _ := io.ReadAll(resp2.Body)
		_ = resp2.Body.Close()

		body2Str := string(body2)
		t.Logf("Client B check empty: %s", body2Str)
		assert.Contains(t, body2Str, "SESSION_CHECK")
		assert.Contains(t, body2Str, "SESSION_EMPTY=true",
			"Client B should have empty session, not see Client A's data.\nResponse: %s", body2Str)
		assert.NotContains(t, body2Str, "secret_A",
			"Client A's secret should not leak to Client B.\nResponse: %s", body2Str)

		// Client C: Read session without cookie (should also be empty)
		clientC := &http.Client{}
		resp3, err := clientC.Get(ts.URL + "/session-leak.php?action=get")
		assert.NoError(t, err)
		body3, _ := io.ReadAll(resp3.Body)
		_ = resp3.Body.Close()

		body3Str := string(body3)
		t.Logf("Client C get session: %s", body3Str)
		assert.Contains(t, body3Str, "SESSION_READ")
		assert.Contains(t, body3Str, "secret=NOT_FOUND",
			"Client C should not find any secret.\nResponse: %s", body3Str)
		assert.Contains(t, body3Str, "client_id=NOT_FOUND",
			"Client C should not find any client_id.\nResponse: %s", body3Str)

	}, &testOptions{
		workerScript:       "session-leak.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
		realServer:         true,
	})
}

func TestSessionSIDNoLeakBetweenRequests_worker(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/session-leak.php?action=sid&start=1", handler, t)
		id, _, _ := strings.Cut(strings.TrimPrefix(body, "session_id="), "\n")
		require.NotEmpty(t, id, body)
		assert.Contains(t, body, "SID='PHPSESSID="+id+"'")

		body, _ = testGet("http://example.com/session-leak.php?action=sid", handler, t)
		assert.NotContains(t, body, id)
		assert.Contains(t, body, "SID=''")
	}, &testOptions{
		workerScript:       "session-leak.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
	})
}

func TestUserDefinedSID_worker(t *testing.T) {
	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		for range 2 {
			body, _ := testGet("http://example.com/worker-user-sid.php", handler, t)
			assert.Equal(t, "site-A", body)
		}

		body, _ := testGet("http://example.com/worker-user-sid.php?start=1", handler, t)
		require.True(t, strings.HasPrefix(body, "PHPSESSID="), body)

		next, _ := testGet("http://example.com/worker-user-sid.php", handler, t)
		assert.Empty(t, next)
	}, &testOptions{
		workerScript:       "worker-user-sid.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
	})
}

func TestPreviousRequestCodeDoesNotWriteToNextClient_worker(t *testing.T) {
	// with "E", $_ENV is filled from the environment
	for _, variablesOrder := range []string{"GPCS", "EGPCS"} {
		t.Run(variablesOrder, func(t *testing.T) {
			phpIni := map[string]string{"variables_order": variablesOrder}

			runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
				body, _ := testGet("http://example.com/worker-cross-request-output.php?session=alice", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php?tenant=erin", handler, t)
				assert.Equal(t, "done\nwrite tenant: erin\n", body)

				// objects stored in superglobals are destroyed before the next request starts
				body, _ = testGet("http://example.com/worker-cross-request-output.php?superglobals", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php?destroyed", handler, t)
				assert.Equal(t, "destroyed: cookie,files,get,post,request,server\nsession: unset\nenv: env\ndone\ndestroyed env\n", body)

				// $_SESSION set between two requests is released before the next one
				body, _ = testGet("http://example.com/worker-cross-request-output.php?between=dave", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php?destroyed", handler, t)
				assert.Equal(t, "destroyed: dave\nsession: unset\nenv: none\ndone\n", body)

				// a header callback registered between two requests is released before the next one
				body, _ = testGet("http://example.com/worker-cross-request-output.php?header_callback=hugo", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php?destroyed", handler, t)
				assert.Equal(t, "destroyed: hugo\nsession: unset\nenv: none\ndone\n", body)

				// an exception thrown while releasing superglobals never reaches the next client
				body, _ = testGet("http://example.com/worker-cross-request-output.php?throw=frank", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php", handler, t)
				assert.Equal(t, "done\n", body)

				// a destructor can put data back into superglobals that were already released
				body, _ = testGet("http://example.com/worker-cross-request-output.php?move=gina", handler, t)
				assert.Equal(t, "done\n", body)

				body, _ = testGet("http://example.com/worker-cross-request-output.php?destroyed", handler, t)
				assert.Equal(t, "destroyed: moved gina\nsession: unset\nenv: none\ndone\n", body)
			}, &testOptions{workerScript: "worker-cross-request-output.php", nbWorkers: 1, nbParallelRequests: 1, phpIni: phpIni})
		})
	}
}

func TestStateSetBetweenRequestsIsReleased_worker(t *testing.T) {
	const script = "http://example.com/worker-between-requests-state.php?"
	number := func(t *testing.T, handler func(http.ResponseWriter, *http.Request), query string) int {
		body, _ := testGet(script+query, handler, t)
		n, err := strconv.Atoi(body)
		require.NoError(t, err, body)

		return n
	}

	// sapi_activate() forgets these without releasing them
	for _, between := range []string{"header", "status_line", "content_type"} {
		t.Run(between, func(t *testing.T) {
			runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
				before := number(t, handler, "memory")
				testGet(script+"between="+between, handler, t)
				assert.Less(t, number(t, handler, "memory")-before, 1<<20)
			}, &testOptions{workerScript: "worker-between-requests-state.php", nbWorkers: 1, nbParallelRequests: 1})
		})
	}

	// sapi_activate() forgets the body php://input created
	t.Run("input", func(t *testing.T) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			before := number(t, handler, "temp_streams")
			testGet(script+"between=input", handler, t)
			assert.Equal(t, before, number(t, handler, "temp_streams"))
		}, &testOptions{workerScript: "worker-between-requests-state.php", nbWorkers: 1, nbParallelRequests: 1})
	})

	// the URL rewriter and session states are reset when a request ends, not when the next one starts
	t.Run("rewrite", func(t *testing.T) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			testGet(script+"between=rewrite", handler, t)
			body, _ := testGet(script+"rewrite", handler, t)
			assert.Equal(t, `<form action="/next"><input type="hidden" name="current" value="request" /></form>`, body)
		}, &testOptions{workerScript: "worker-between-requests-state.php", nbWorkers: 1, nbParallelRequests: 1})
	})

	t.Run("session", func(t *testing.T) {
		runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
			testGet(script+"between=session", handler, t)
			req := httptest.NewRequest(http.MethodGet, script+"session", nil)
			req.AddCookie(&http.Cookie{Name: "PHPSESSID", Value: "client"})
			body, _ := testRequest(req, handler, t)
			assert.Equal(t, "client", body)
		}, &testOptions{
			workerScript:       "worker-between-requests-state.php",
			nbWorkers:          1,
			nbParallelRequests: 1,
			phpIni: map[string]string{
				// unquoted, the "~" of Windows short paths is an ini operator
				"session.save_path": `"` + filepath.ToSlash(t.TempDir()) + `"`,
				// strict mode would replace the unknown ids, it defaults to on since PHP 8.6
				"session.use_strict_mode": "0",
			},
		})
	})
}

func TestSessionNoLeakAfterExit_worker(t *testing.T) {
	runTest(t, func(_ func(http.ResponseWriter, *http.Request), ts *httptest.Server, i int) {
		// Client A: Set a secret value in session and call exit(1)
		clientA := &http.Client{}
		resp1, err := clientA.Get(ts.URL + "/session-leak.php?action=set_and_exit&value=exit_secret&client_id=exitClient")
		assert.NoError(t, err)
		body1, _ := io.ReadAll(resp1.Body)
		_ = resp1.Body.Close()

		body1Str := string(body1)
		t.Logf("Client A set and exit: %s", body1Str)
		// The response may be incomplete due to exit(1)
		assert.Contains(t, body1Str, "BEFORE_EXIT")

		// Client B: Check that session is empty (should not see Client A's data)
		// Retry until the worker has restarted after exit(1)
		clientB := &http.Client{}
		var body2Str string
		assert.Eventually(t, func() bool {
			resp2, err := clientB.Get(ts.URL + "/session-leak.php?action=check_empty")
			if err != nil {
				return false
			}
			body2, _ := io.ReadAll(resp2.Body)
			_ = resp2.Body.Close()
			body2Str = string(body2)
			return strings.Contains(body2Str, "SESSION_CHECK")
		}, 2*time.Second, 10*time.Millisecond, "Worker did not restart in time after exit(1)")

		t.Logf("Client B check empty after exit: %s", body2Str)
		assert.Contains(t, body2Str, "SESSION_EMPTY=true",
			"Client B should have empty session after Client A's exit(1).\nResponse: %s", body2Str)
		assert.NotContains(t, body2Str, "exit_secret",
			"Client A's secret should not leak to Client B after exit(1).\nResponse: %s", body2Str)

		// Client C: Try to read session (should also be empty)
		clientC := &http.Client{}
		resp3, err := clientC.Get(ts.URL + "/session-leak.php?action=get")
		assert.NoError(t, err)
		body3, _ := io.ReadAll(resp3.Body)
		_ = resp3.Body.Close()

		body3Str := string(body3)
		t.Logf("Client C get session after exit: %s", body3Str)
		assert.Contains(t, body3Str, "SESSION_READ")
		assert.Contains(t, body3Str, "secret=NOT_FOUND",
			"Client C should not find any secret after exit(1).\nResponse: %s", body3Str)

	}, &testOptions{
		workerScript:       "session-leak.php",
		nbWorkers:          1,
		nbParallelRequests: 1,
		realServer:         true,
	})
}

func TestOpcachePreload_module(t *testing.T) {
	testOpcachePreload(t, &testOptions{env: map[string]string{"TEST": "123"}, realServer: true})
}

func TestOpcachePreload_worker(t *testing.T) {
	testOpcachePreload(t, &testOptions{workerScript: "preload-check.php", env: map[string]string{"TEST": "123"}, realServer: true})
}

func testOpcachePreload(t *testing.T, opts *testOptions) {
	if frankenphp.Version().VersionID <= 80300 {
		t.Skip("This test is only supported in PHP 8.3 and above")
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("opcache.preload is not supported on Windows")
		return
	}

	cwd, _ := os.Getwd()
	preloadScript := cwd + "/testdata/preload.php"

	u, err := user.Current()
	require.NoError(t, err)

	// use opcache.log_verbosity_level:4 for debugging
	opts.phpIni = map[string]string{
		"opcache.enable":       "1",
		"opcache.preload":      preloadScript,
		"opcache.preload_user": u.Username,
	}

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, i int) {
		if body, _ := testGet("http://example.com/ini.php?key=opcache.enable", handler, t); body == "opcache.enable:" {
			t.Skip("OPcache is not loaded")
		}

		body, _ := testGet("http://example.com/preload-check.php", handler, t)
		assert.Equal(t, "I am preloaded", body)
	}, opts)
}

// Validate reports what Init() would refuse, without starting anything
func TestValidateReportsDeclarationErrors(t *testing.T) {
	assert.NoError(t, frankenphp.Validate(
		frankenphp.WithNumThreads(2),
		frankenphp.WithWorkers("worker", "testdata/worker.php", 1),
	))

	assert.ErrorContains(t, frankenphp.Validate(
		frankenphp.WithWorkers("worker", "testdata/not-a-worker.php", 1),
	), "worker filename is invalid")

	assert.ErrorContains(t, frankenphp.Validate(
		frankenphp.WithWorkers("same", "testdata/worker.php", 1),
		frankenphp.WithWorkers("same", "testdata/index.php", 1),
	), "two workers cannot have the same name")

	assert.ErrorContains(t, frankenphp.Validate(
		frankenphp.WithWorkers("one", "testdata/worker.php", 1),
		frankenphp.WithWorkers("two", "testdata/worker.php", 1),
	), "two global workers cannot have the same filename")

	server, err := frankenphp.NewServer(testDataDir)
	require.NoError(t, err)
	matchAll := frankenphp.WithWorkerMatcher(func(*http.Request) bool { return true })

	assert.ErrorContains(t, frankenphp.Validate(
		frankenphp.WithServer(server),
		frankenphp.WithWorkers("one", "testdata/worker.php", 1, frankenphp.WithWorkerServerScope(server)),
		frankenphp.WithWorkers("two", "testdata/worker.php", 1, frankenphp.WithWorkerServerScope(server)),
	), "two workers in a server cannot have the same filename")

	assert.NoError(t, frankenphp.Validate(
		frankenphp.WithServer(server),
		frankenphp.WithWorkers("one", "testdata/worker.php", 1, frankenphp.WithWorkerServerScope(server)),
		frankenphp.WithWorkers("two", "testdata/worker.php", 1, frankenphp.WithWorkerServerScope(server), matchAll),
	))

	assert.ErrorContains(t, frankenphp.Validate(
		frankenphp.WithNumThreads(2),
		frankenphp.WithMaxThreads(1),
	), "max_threads")
}

func TestOutOfMemory_module(t *testing.T) { testOutOfMemory(t, &testOptions{}) }
func TestOutOfMemory_worker(t *testing.T) {
	testOutOfMemory(t, &testOptions{workerScript: "out-of-memory.php", nbWorkers: 1})
}
func testOutOfMemory(t *testing.T, opts *testOptions) {
	if os.Getenv("USE_ZEND_ALLOC") == "0" {
		t.Skip("memory_limit is not enforced without the Zend allocator")
	}

	var buf fmt.Stringer
	opts.nbParallelRequests = 1
	opts.initOpts = []frankenphp.Option{frankenphp.WithNumThreads(2)}
	opts.phpIni = map[string]string{"memory_limit": "8M"}
	opts.logger, buf = newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		body, _ := testGet("http://example.com/out-of-memory.php?hard_limit", handler, t)
		hardLimit := body == "true"

		body, _ = testGet("http://example.com/out-of-memory.php?exhaust", handler, t)
		assert.Contains(t, body, "Allowed memory size of 8388608 bytes exhausted")
		body, _ = testGet("http://example.com/out-of-memory.php", handler, t)
		assert.Equal(t, "ok", body)

		// $_GET is populated before the script runs; its copies (4 in worker mode) must cross memory_limit but stay under the hard limit (twice memory_limit), past which PHP exits
		body, _ = testGet("http://example.com/out-of-memory.php?q="+strings.Repeat("a", 3<<20), handler, t)
		if hardLimit {
			assert.Contains(t, body, "Allowed memory size of 8388608 bytes exhausted")
		}
		body, _ = testGet("http://example.com/out-of-memory.php", handler, t)
		assert.Equal(t, "ok", body)
		assert.NotContains(t, buf.String(), "Restarting unhealthy thread")
	}, opts)
}

func TestOutOfMemoryDuringRequestStartup(t *testing.T) {
	if os.Getenv("USE_ZEND_ALLOC") == "0" {
		t.Skip("memory_limit is not enforced without the Zend allocator")
	}

	logger, buf := newTestLogger(t)

	runTest(t, func(handler func(http.ResponseWriter, *http.Request), _ *httptest.Server, _ int) {
		// the first iteration fails the thread's first request, before any module's RINIT ran on it (MallocScribble=1 or MALLOC_PERTURB_ makes a regression crash reliably)
		for range 5 {
			// $_POST is populated before the script runs; it must cross memory_limit but stay under the hard limit (twice memory_limit), past which PHP exits
			req := httptest.NewRequest(http.MethodPost, "http://example.com/out-of-memory.php", strings.NewReader("a="+strings.Repeat("a", 5<<20)))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			_, resp := testRequest(req, handler, t)
			assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)

			body, _ := testGet("http://example.com/out-of-memory.php", handler, t)
			assert.Equal(t, "ok", body)
		}
	}, &testOptions{
		nbParallelRequests: 1,
		logger:             logger,
		initOpts:           []frankenphp.Option{frankenphp.WithNumThreads(1)},
		requestOpts:        []frankenphp.RequestOption{frankenphp.WithRequestEnv(map[string]string{"FOO": "bar"})},
		phpIni:             map[string]string{"memory_limit": "8M", "post_max_size": "16M", "display_errors": "0"},
	})

	assert.NotContains(t, buf.String(), "Restarting unhealthy thread")
}

func TestEmptyProcessEnvironmentLifecycle(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestEmptyProcessEnvironmentLifecycleChild$", "-test.v")
	cmd.Env = append(os.Environ(), "FRANKENPHP_EMPTY_ENV_CHILD=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestEmptyProcessEnvironmentLifecycleChild(t *testing.T) {
	if os.Getenv("FRANKENPHP_EMPTY_ENV_CHILD") != "1" {
		t.Skip("helper subprocess for TestEmptyProcessEnvironmentLifecycle")
	}

	os.Clearenv()

	checkOnce := func() {
		require.NoError(t, frankenphp.Init(
			frankenphp.WithNumThreads(1),
			frankenphp.WithPhpIni(map[string]string{"variables_order": "EGPCS"}),
		))
		defer frankenphp.Shutdown()

		for range 2 {
			req := httptest.NewRequest(http.MethodGet, "http://example.com/empty-env.php", nil)
			req, err := frankenphp.NewRequestWithContext(req, frankenphp.WithRequestDocumentRoot(testDataDir, false))
			require.NoError(t, err)
			w := httptest.NewRecorder()
			require.NoError(t, frankenphp.ServeHTTP(w, req))
			require.Equal(t, http.StatusOK, w.Code)

			var res map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			assert.Equal(t, []any{}, res["getenv"])
			assert.Equal(t, []any{}, res["env"])
			assert.Equal(t, "CGI/1.1", res["gateway_interface"])
			assert.Equal(t, "FrankenPHP", res["server_software"])
			assert.Equal(t, "", res["auth_type"])
			assert.Equal(t, "", res["remote_ident"])
			assert.Nil(t, res["mutated_server"])
		}
	}

	// Run across an in-process Shutdown/Init cycle to verify the empty immutable
	// snapshots remain valid after restart.
	checkOnce()
	checkOnce()
}

func TestImmutableServerEnvBaseScenarios(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestImmutableServerEnvBaseScenariosChild$", "-test.v")
	env := append(os.Environ(),
		"FRANKENPHP_IMMUTABLE_BASE_CHILD=1",
		// Collide with static CGI keys to verify CGI defaults still win over OS env.
		"GATEWAY_INTERFACE=from-os-env",
		"SERVER_SOFTWARE=from-os-env",
	)
	for i := range 50 {
		env = append(env, fmt.Sprintf("IMMUTABLE_TEST_VAR_%d=val_%d", i, i))
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestImmutableServerEnvBaseScenariosChild(t *testing.T) {
	if os.Getenv("FRANKENPHP_IMMUTABLE_BASE_CHILD") != "1" {
		t.Skip("helper subprocess for TestImmutableServerEnvBaseScenarios")
	}

	for _, tc := range []struct {
		name           string
		worker         bool
		variablesOrder string
		jit            string
		expectEnv      bool
	}{
		{"regular_EGPCS_jit1", false, "EGPCS", "1", true},
		{"regular_EGPCS_jit0", false, "EGPCS", "0", true},
		{"regular_GPCS_jit1", false, "GPCS", "1", false},
		{"regular_S_jit0", false, "S", "0", false},
		{"worker_EGPCS_jit1", true, "EGPCS", "1", true},
		{"worker_EGPCS_jit0", true, "EGPCS", "0", true},
		{"worker_GPCS_jit1", true, "GPCS", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initOpts := []frankenphp.Option{
				frankenphp.WithPhpIni(map[string]string{
					"variables_order":  tc.variablesOrder,
					"auto_globals_jit": tc.jit,
				}),
			}
			script := "/server-env-scenarios.php"
			if tc.worker {
				script = "/worker-server-env-scenarios.php"
				initOpts = append(initOpts,
					frankenphp.WithNumThreads(2),
					frankenphp.WithWorkers("immutable-base", filepath.Join(testDataDir, "worker-server-env-scenarios.php"), 1),
				)
			} else {
				initOpts = append(initOpts, frankenphp.WithNumThreads(1))
			}

			require.NoError(t, frankenphp.Init(initOpts...))
			defer frankenphp.Shutdown()

			for _, reqCase := range []struct {
				name       string
				numHeaders int
				auth       bool
				prepEnv    map[string]string
			}{
				// Exercises small (<= base_size>>1), medium (fast dup), and large (> base_size) HashTable classes,
				// plus Basic Auth and per-request prepared_env override/isolation.
				{"0_headers", 0, false, nil},
				{"10_headers_fast_dup", 10, false, nil},
				{"80_headers_overflow", 80, false, nil},
				{"basic_auth_and_prepared_env", 10, true, map[string]string{"PREPARED_OVERRIDE": "req-only", "SERVER_SOFTWARE": "override-sw"}},
				{"post_mutation_isolation", 10, false, nil},
			} {
				req := httptest.NewRequest(http.MethodGet, "http://example.com"+script, nil)
				for i := range reqCase.numHeaders {
					req.Header.Set(fmt.Sprintf("X-Custom-%d", i), fmt.Sprintf("hv-%d", i))
				}
				if reqCase.auth {
					req.SetBasicAuth("alice", "secret")
				}
				reqOpts := []frankenphp.RequestOption{frankenphp.WithRequestDocumentRoot(testDataDir, false)}
				if reqCase.prepEnv != nil {
					reqOpts = append(reqOpts, frankenphp.WithRequestEnv(reqCase.prepEnv))
				}
				req, err := frankenphp.NewRequestWithContext(req, reqOpts...)
				require.NoError(t, err)

				w := httptest.NewRecorder()
				require.NoError(t, frankenphp.ServeHTTP(w, req))
				require.Equal(t, http.StatusOK, w.Code)

				var res map[string]any
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.Equal(t, "CGI/1.1", res["gateway_interface"], reqCase.name)
				if reqCase.prepEnv != nil {
					assert.Equal(t, "override-sw", res["server_software"], reqCase.name)
					assert.Equal(t, "req-only", res["prepared_override"], reqCase.name)
					assert.Equal(t, "req-only", res["prepared_getenv"], reqCase.name)
				} else {
					assert.Equal(t, "FrankenPHP", res["server_software"], reqCase.name)
					assert.Nil(t, res["prepared_override"], reqCase.name)
					assert.Equal(t, false, res["prepared_getenv"], reqCase.name)
				}
				assert.Equal(t, "", res["auth_type"], reqCase.name)
				assert.Equal(t, "", res["remote_ident"], reqCase.name)
				assert.Equal(t, true, res["has_request_time"], reqCase.name)
				assert.Equal(t, "val_0", res["os_var_0"], reqCase.name)
				assert.Equal(t, "val_49", res["os_var_49"], reqCase.name)
				if tc.expectEnv {
					assert.Equal(t, "val_0", res["env_var_0"], reqCase.name)
					assert.GreaterOrEqual(t, int(res["env_count"].(float64)), 50, reqCase.name)
				} else {
					assert.Nil(t, res["env_var_0"], reqCase.name)
					if !tc.worker {
						assert.Equal(t, float64(0), res["env_count"], reqCase.name)
					}
				}
				if reqCase.auth {
					assert.Equal(t, "alice", res["php_auth_user"], reqCase.name)
					assert.Equal(t, "secret", res["php_auth_pw"], reqCase.name)
					assert.Equal(t, "alice", res["remote_user"], reqCase.name)
				} else {
					assert.Nil(t, res["php_auth_user"], reqCase.name)
					assert.Nil(t, res["php_auth_pw"], reqCase.name)
				}
				if reqCase.numHeaders > 0 {
					assert.Equal(t, "hv-0", res["custom_header_0"], reqCase.name)
				} else {
					assert.Nil(t, res["custom_header_0"], reqCase.name)
				}
				if reqCase.numHeaders >= 80 {
					assert.Equal(t, "hv-79", res["custom_header_79"], reqCase.name)
				} else {
					assert.Nil(t, res["custom_header_79"], reqCase.name)
				}
				assert.Nil(t, res["mutated_server"], reqCase.name)
				// In worker mode, $_ENV and putenv() intentionally persist across requests; in regular mode both reset.
				if !tc.worker {
					assert.Nil(t, res["mutated_env"], reqCase.name)
					assert.Equal(t, false, res["putenv_leak"], reqCase.name)
				}
			}
		})
	}
}
