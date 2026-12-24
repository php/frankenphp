package caddy_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dunglas/frankenphp/internal/fastabs"

	"github.com/caddyserver/caddy/v2/caddytest"
	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestartWorkerViaAdminApi(t *testing.T) {
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				worker ../testdata/worker-with-counter.php 1
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php
			}
		}
		`, "caddyfile")

	// make sure workers are not still running from any previous tests
	assertAdminResponse(t, tester, "POST", "workers/restart", http.StatusOK, "workers restarted successfully\n")

	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:1")
	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:2")

	assertAdminResponse(t, tester, "POST", "workers/restart", http.StatusOK, "workers restarted successfully\n")

	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:1")
}

func TestRestartWorkerViaAdminApiReportsSkippedRestart(t *testing.T) {
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				worker ../testdata/worker-with-counter.php 1
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php
			}
		}
		`, "caddyfile")

	// stands in for a config reload, during which FrankenPHP restarts
	frankenphp.Shutdown()

	assertAdminResponse(t, tester, "POST", "workers/restart", http.StatusServiceUnavailable, "")
}

func TestShowTheCorrectThreadDebugStatus(t *testing.T) {
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				# one thread for regular requests, one per worker
				num_threads 1
				max_threads 6
				worker ../testdata/worker-with-counter.php 1
				worker ../testdata/index.php 1
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php
			}
		}
		`, "caddyfile")

	// Regular threads finish their startup transition asynchronously.
	require.Eventually(t, func() bool {
		threads := frankenphp.DebugState().ThreadDebugStates
		return len(threads) == 3 && threads[0].State == "ready"
	}, 5*time.Second, 10*time.Millisecond, "regular PHP thread did not become ready")

	debugState := getDebugState(t, tester)

	// assert that the correct threads are present in the thread info
	assert.Equal(t, debugState.ThreadDebugStates[0].State, "ready")
	assert.Contains(t, debugState.ThreadDebugStates[1].Name, "worker-with-counter.php")
	assert.Contains(t, debugState.ThreadDebugStates[2].Name, "index.php")
	assert.Equal(t, debugState.ReservedThreadCount, 3)
	assert.Len(t, debugState.ThreadDebugStates, 3)
}

func TestThreadDebugStateMetricsAfterRequests(t *testing.T) {
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				num_threads 2
				worker ../testdata/worker-with-counter.php 1
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php
			}
		}
		`, "caddyfile")

	// make a few requests so counters are populated
	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:1")
	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:2")
	tester.AssertGetResponse("http://localhost:"+testPort+"/", http.StatusOK, "requests:3")

	debugState := getDebugState(t, tester)

	hasRequestCount := false
	for _, ts := range debugState.ThreadDebugStates {
		if ts.RequestCount > 0 {
			hasRequestCount = true
			assert.Greater(t, ts.MemoryUsage, int64(0), "thread %d (%s) should report memory usage", ts.Index, ts.Name)
		}
	}
	assert.True(t, hasRequestCount, "at least one thread should have RequestCount > 0 after serving requests")
}

func TestAutoScaleWorkerThreads(t *testing.T) {
	wg := sync.WaitGroup{}
	maxTries := 10
	requestsPerTry := 200
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				max_threads 10
				# one thread for regular requests, one for the worker
				num_threads 1
				worker ../testdata/sleep.php {
					num 1
					max_threads 3
				}
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite sleep.php
				php
			}
		}
		`, "caddyfile")

	// spam an endpoint that simulates IO
	endpoint := "http://localhost:" + testPort + "/?sleep=2&work=1000"
	amountOfThreads := getNumThreads(t, tester)

	// try to spawn the additional threads by spamming the server
	for range maxTries {
		wg.Add(requestsPerTry)
		for range requestsPerTry {
			go func() {
				// deferred so a t.Fatalf from a failed request doesn't leak the WaitGroup
				defer wg.Done()
				tester.AssertGetResponse(endpoint, http.StatusOK, "slept for 2 ms and worked for 1000 iterations")
			}()
		}
		wg.Wait()

		amountOfThreads = getNumThreads(t, tester)
		if amountOfThreads > 2 || t.Failed() {
			break
		}
	}

	assert.NotEqual(t, amountOfThreads, 2, "at least one thread should have been auto-scaled")
	assert.LessOrEqual(t, amountOfThreads, 4, "at most 3 max_threads + 1 regular thread should be present")
}

// Note this test requires at least 2x40MB available memory for the process
func TestAutoScaleRegularThreadsOnAutomaticThreadLimit(t *testing.T) {
	wg := sync.WaitGroup{}
	maxTries := 10
	requestsPerTry := 200
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				max_threads auto
				num_threads 1
				php_ini memory_limit 40M # a reasonable limit for the test
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				php
			}
		}
		`, "caddyfile")

	// spam an endpoint that simulates IO
	endpoint := "http://localhost:" + testPort + "/sleep.php?sleep=2&work=1000"
	amountOfThreads := getNumThreads(t, tester)

	// try to spawn the additional threads by spamming the server
	for range maxTries {
		wg.Add(requestsPerTry)
		for range requestsPerTry {
			go func() {
				// deferred so a t.Fatalf from a failed request doesn't leak the WaitGroup
				defer wg.Done()
				tester.AssertGetResponse(endpoint, http.StatusOK, "slept for 2 ms and worked for 1000 iterations")
			}()
		}
		wg.Wait()

		amountOfThreads = getNumThreads(t, tester)
		if amountOfThreads > 1 || t.Failed() {
			break
		}
	}

	// assert that there are now more threads present
	assert.NotEqual(t, amountOfThreads, 1)
}

func assertAdminResponse(t *testing.T, tester *caddytest.Tester, method string, path string, expectedStatus int, expectedBody string) {
	adminUrl := "http://localhost:2999/frankenphp/"
	r, err := http.NewRequest(method, adminUrl+path, nil)
	assert.NoError(t, err)
	if expectedBody == "" {
		_ = tester.AssertResponseCode(r, expectedStatus)
		return
	}
	_, _ = tester.AssertResponse(r, expectedStatus, expectedBody)
}

func getAdminResponseBody(t *testing.T, tester *caddytest.Tester, method string, path string) string {
	adminUrl := "http://localhost:2999/frankenphp/"
	r, err := http.NewRequest(method, adminUrl+path, nil)
	assert.NoError(t, err)
	resp := tester.AssertResponseCode(r, http.StatusOK)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	bytes, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)

	return string(bytes)
}

func getDebugState(t *testing.T, tester *caddytest.Tester) frankenphp.FrankenPHPDebugState {
	t.Helper()
	threadStates := getAdminResponseBody(t, tester, "GET", "threads")

	var debugStates frankenphp.FrankenPHPDebugState
	err := json.Unmarshal([]byte(threadStates), &debugStates)
	assert.NoError(t, err)

	return debugStates
}

func getNumThreads(t *testing.T, tester *caddytest.Tester) int {
	t.Helper()
	return len(getDebugState(t, tester).ThreadDebugStates)
}

func TestAddModuleWorkerViaAdminApi(t *testing.T) {
	// Initialize a server with admin API enabled
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				php
			}
		}
		`, "caddyfile")

	// Get initial debug state to check number of workers
	initialDebugState := getDebugState(t, tester)
	initialWorkerCount := 0
	for _, thread := range initialDebugState.ThreadDebugStates {
		if strings.HasPrefix(thread.Name, "Worker PHP Thread") {
			initialWorkerCount++
		}
	}

	// Create a Caddyfile configuration with a module worker
	workerConfig := `
	{
		skip_install_trust
		admin localhost:2999
		http_port ` + testPort + `
	}

	localhost:` + testPort + ` {
		route {
			root ../testdata
			php {
				worker ../testdata/worker-with-counter.php 1
			}
		}
	}
	`

	// Send the configuration to the admin API
	adminUrl := "http://localhost:2999/load"
	r, err := http.NewRequest("POST", adminUrl, bytes.NewBufferString(workerConfig))
	assert.NoError(t, err)
	r.Header.Set("Content-Type", "text/caddyfile")
	resp := tester.AssertResponseCode(r, http.StatusOK)
	defer func() { require.NoError(t, resp.Body.Close()) }()

	// Get the updated debug state to check if the worker was added
	updatedDebugState := getDebugState(t, tester)
	updatedWorkerCount := 0
	workerFound := false
	filename, _ := fastabs.FastAbs("../testdata/worker-with-counter.php")
	for _, thread := range updatedDebugState.ThreadDebugStates {
		if strings.HasPrefix(thread.Name, "Worker PHP Thread") {
			updatedWorkerCount++
			if thread.Name == "Worker PHP Thread - "+filename {
				workerFound = true
			}
		}
	}

	// Assert that the worker was added
	assert.Greater(t, updatedWorkerCount, initialWorkerCount, "Worker count should have increased")
	assert.True(t, workerFound, fmt.Sprintf("Worker with name %q should be found", "Worker PHP Thread - "+filename))

	// The /load above swaps the HTTP listener for the new config; a request
	// racing that swap can see a reset connection before the worker ever
	// receives it, so retry on connection-level failures only (a request
	// that reaches the worker always counts, so retrying past that point
	// would throw off the "requests:1" assertion below).
	workerURL := "http://localhost:" + testPort + "/worker-with-counter.php"
	var getResp *http.Response
	require.Eventually(t, func() bool {
		getResp, err = http.Get(workerURL)
		return err == nil
	}, 1*time.Second, 50*time.Millisecond)
	defer func() { require.NoError(t, getResp.Body.Close()) }()
	body, err := io.ReadAll(getResp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, getResp.StatusCode)
	assert.Equal(t, "requests:1", string(body))
}

func TestRegisteredModuleWorkerPoolsMustBeCorrect(t *testing.T) {
	tester := caddytest.NewTester(t)
	initServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999

			frankenphp {
				# one thread for regular requests, one per worker
				num_threads 1
				worker ../testdata/worker-with-env.php 1
			}
		}

		http://localhost:`+testPort+` {
			route {
				php {
					root ../testdata
					worker worker-with-counter.php 1 {
						match /matched*
					}
				}
				php {
					root ../testdata
					worker worker.php 1
				}
			}
		}
		`, "caddyfile")

	debugState := getDebugState(t, tester)

	worker1Path, _ := fastabs.FastAbs("../testdata/worker-with-env.php")
	worker2Path, _ := fastabs.FastAbs("../testdata/worker-with-counter.php")
	worker3Path, _ := fastabs.FastAbs("../testdata/worker.php")
	receivedThreadNames := make([]string, 0)
	for _, thread := range debugState.ThreadDebugStates {
		receivedThreadNames = append(receivedThreadNames, thread.Name)
	}

	assert.Len(t, receivedThreadNames, 4, "expected 4 threads to be present")
	assert.Contains(t, receivedThreadNames, "Regular PHP Thread", "expected a regular thread to be present")
	assert.Contains(t, receivedThreadNames, "Worker PHP Thread - "+worker1Path, "expected global worker to be present")
	assert.Contains(t, receivedThreadNames, "Worker PHP Thread - "+worker2Path, "expected module worker with \"match\" directive to be present")
	assert.Contains(t, receivedThreadNames, "Worker PHP Thread - "+worker3Path, "expected module worker without \"match\" directive to be present")
}

// Validate() must reject incorrect configs before Start() calls frankenphp.Shutdown()
func TestRejectedReloadKeepsThePreviousSiteServing(t *testing.T) {
	tester := caddytest.NewTester(t)
	initServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`

			frankenphp {
				worker ../testdata/worker-with-counter.php 1
			}
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php
			}
		}
		`, "caddyfile")

	workerURL := "http://localhost:" + testPort + "/worker-with-counter.php"
	servedBefore := countedRequests(t, workerURL)

	// the worker file does not exist, which Init() only reports once the
	// running configuration is gone
	rejected := `
	{
		skip_install_trust
		admin localhost:2999
		http_port ` + testPort + `

		frankenphp {
			worker ../testdata/not-a-worker.php 1
		}
	}

	localhost:` + testPort + ` {
		route {
			root ../testdata
			rewrite worker-with-counter.php
			php
		}
	}
	`

	r, err := http.NewRequest("POST", "http://localhost:2999/load", bytes.NewBufferString(rejected))
	require.NoError(t, err)
	r.Header.Set("Content-Type", "text/caddyfile")
	resp, err := http.DefaultClient.Do(r)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	// /load writes the adaptation warnings before loading, so the status is
	// already 200 when the error follows them in the body
	require.Contains(t, string(body), "invalid configuration: worker filename is invalid")

	// the runtime that served before the rejected reload still serves, and
	// it is the same one: its worker kept counting
	require.Equal(t, servedBefore+1, countedRequests(t, workerURL))
}

// Validate() cannot see a worker declared in a php_server block: Caddy calls it
// before the modules provision, so Start() must reject those before shutting down
func TestRejectedReloadWithAModuleWorkerKeepsThePreviousSiteServing(t *testing.T) {
	tester := caddytest.NewTester(t)
	initServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
			http_port `+testPort+`
		}

		localhost:`+testPort+` {
			route {
				root ../testdata
				rewrite worker-with-counter.php
				php {
					worker ../testdata/worker-with-counter.php 1
				}
			}
		}
		`, "caddyfile")

	workerURL := "http://localhost:" + testPort + "/worker-with-counter.php"
	servedBefore := countedRequests(t, workerURL)

	rejected := `
	{
		skip_install_trust
		admin localhost:2999
		http_port ` + testPort + `
	}

	localhost:` + testPort + ` {
		route {
			root ../testdata
			rewrite worker-with-counter.php
			php {
				worker ../testdata/not-a-worker.php 1
			}
		}
	}
	`

	r, err := http.NewRequest("POST", "http://localhost:2999/load", bytes.NewBufferString(rejected))
	require.NoError(t, err)
	r.Header.Set("Content-Type", "text/caddyfile")
	resp, err := http.DefaultClient.Do(r)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Contains(t, string(body), "worker filename is invalid")
	require.Equal(t, servedBefore+1, countedRequests(t, workerURL))
}

// the number of requests testdata/worker-with-counter.php has served
func countedRequests(t *testing.T, workerURL string) int {
	t.Helper()

	resp, err := http.Get(workerURL)
	require.NoError(t, err)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	count, err := strconv.Atoi(strings.TrimPrefix(string(body), "requests:"))
	require.NoError(t, err, "unexpected worker response %q", body)

	return count
}

// the requests that wait for a busy worker when the configuration is reloaded get
// an answer
func TestReloadAnswersTheRequestsWaitingForAWorker(t *testing.T) {
	config := func(maxThreads string) string {
		return `
		{
			skip_install_trust
			admin localhost:2999
			http_port ` + testPort + `

			frankenphp {
				num_threads 1
				max_threads ` + maxThreads + `
				worker ../testdata/sleep.php 1
			}
		}

		localhost:` + testPort + ` {
			route {
				root ../testdata
				php
			}
		}
		`
	}
	tester := caddytest.NewTester(t)
	// no room to scale
	initServer(t, tester, config("2"), "caddyfile")

	client := &http.Client{Timeout: 10 * time.Second}
	get := func(query string) <-chan int {
		status := make(chan int, 1)
		go func() {
			resp, err := client.Get("http://localhost:" + testPort + "/sleep.php?" + query)
			if err != nil {
				status <- 0

				return
			}
			_ = resp.Body.Close()
			status <- resp.StatusCode
		}()

		return status
	}

	running := get("sleep=1000")
	time.Sleep(200 * time.Millisecond)
	// several, the thread may still take one when it stops
	waiting := make([]<-chan int, 5)
	for i := range waiting {
		waiting[i] = get("sleep=0")
	}
	time.Sleep(200 * time.Millisecond)

	resp, err := client.Post("http://localhost:2999/load", "text/caddyfile", strings.NewReader(config("3")))
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assert.Equal(t, http.StatusOK, <-running)
	for _, status := range waiting {
		assert.Equal(t, http.StatusServiceUnavailable, <-status)
	}
	assert.Equal(t, http.StatusOK, <-get("sleep=0"))
}
