package frankenphp

import (
	"io"
	"math/rand/v2"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dunglas/frankenphp/internal/memory"
	"github.com/dunglas/frankenphp/internal/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testDataPath, _ = filepath.Abs("./testdata")

func setupGlobals(t *testing.T) {
	t.Helper()

	t.Cleanup(Shutdown)

	resetGlobals()
}

func TestStartAndStopTheMainThreadWithOneInactiveThread(t *testing.T) {
	_, err := initPHPThreads(1, 1, nil) // boot 1 thread
	assert.NoError(t, err)

	assert.Len(t, phpThreads, 1)
	assert.Equal(t, 0, phpThreads[0].threadIndex)
	assert.True(t, phpThreads[0].state.Is(state.Inactive))

	drainPHPThreads()

	assert.Nil(t, phpThreads)
}

func TestTransitionRegularThreadToWorkerThread(t *testing.T) {
	setupGlobals(t)

	_, err := initPHPThreads(1, 1, nil)
	assert.NoError(t, err)

	// transition to regular thread
	convertToRegularThread(phpThreads[0])
	assert.IsType(t, &regularThread{}, phpThreads[0].handler)

	// transition to worker thread
	worker := getDummyWorker(t, "transition-worker-1.php")
	convertToWorkerThread(phpThreads[0], worker)
	assert.IsType(t, &workerThread{}, phpThreads[0].handler)
	assert.Len(t, worker.threads, 1)

	// transition back to inactive thread
	convertToInactiveThread(phpThreads[0])
	assert.IsType(t, &inactiveThread{}, phpThreads[0].handler)
	assert.Len(t, worker.threads, 0)

	drainPHPThreads()
	assert.Nil(t, phpThreads)
}

func TestTransitionAThreadBetween2DifferentWorkers(t *testing.T) {
	setupGlobals(t)

	_, err := initPHPThreads(1, 1, nil)
	assert.NoError(t, err)
	firstWorker := getDummyWorker(t, "transition-worker-1.php")
	secondWorker := getDummyWorker(t, "transition-worker-2.php")

	// convert to first worker thread
	convertToWorkerThread(phpThreads[0], firstWorker)
	firstHandler := phpThreads[0].handler.(*workerThread)
	assert.Same(t, firstWorker, firstHandler.worker)
	assert.Len(t, firstWorker.threads, 1)
	assert.Len(t, secondWorker.threads, 0)

	// convert to second worker thread
	convertToWorkerThread(phpThreads[0], secondWorker)
	secondHandler := phpThreads[0].handler.(*workerThread)
	assert.Same(t, secondWorker, secondHandler.worker)
	assert.Len(t, firstWorker.threads, 0)
	assert.Len(t, secondWorker.threads, 1)

	drainPHPThreads()
	assert.Nil(t, phpThreads)
}

// try all possible handler transitions
// takes around 200ms and is supposed to force race conditions
func TestTransitionThreadsWhileDoingRequests(t *testing.T) {
	setupGlobals(t)

	var (
		isDone        atomic.Bool
		wg            sync.WaitGroup
		transitionsWG sync.WaitGroup
	)

	numThreads := 10
	numRequestsPerThread := 100
	worker1Path := filepath.Join(testDataPath, "transition-worker-1.php")
	worker1Name := "worker-1"
	worker2Path := filepath.Join(testDataPath, "transition-worker-2.php")
	worker2Name := "worker-2"

	assert.NoError(t, Init(
		WithNumThreads(numThreads),
		WithWorkers(worker1Name, worker1Path, 1,
			WithWorkerEnv(map[string]string{"ENV1": "foo"}),
			WithWorkerWatchMode([]string{}),
			WithWorkerMaxFailures(0),
		),
		WithWorkers(worker2Name, worker2Path, 1,
			WithWorkerEnv(map[string]string{"ENV1": "foo"}),
			WithWorkerWatchMode([]string{}),
			WithWorkerMaxFailures(0),
		),
	))

	// try all possible permutations of transition, transition every ms
	transitions := allPossibleTransitions(worker1Path, worker2Path)
	transitionsWG.Add(numThreads)
	for i := range numThreads {
		go func(thread *phpThread, start int) {
			defer transitionsWG.Done()
			for {
				for j := start; j < len(transitions); j++ {
					if isDone.Load() {
						return
					}
					transitions[j](thread)
					time.Sleep(time.Millisecond)
				}
				start = 0
			}
		}(phpThreads[i], i)
	}

	// randomly do requests to the 3 endpoints
	wg.Add(numThreads)
	for i := range numThreads {
		go func(i int) {
			for range numRequestsPerThread {
				switch rand.IntN(3) {
				case 0:
					assertRequestBody(t, "http://localhost/transition-worker-1.php", "Hello from worker 1")
				case 1:
					assertRequestBody(t, "http://localhost/transition-worker-2.php", "Hello from worker 2")
				case 2:
					assertRequestBody(t, "http://localhost/transition-regular.php", "Hello from regular thread")
				}
			}
			wg.Done()
		}(i)
	}

	// we are finished as soon as all 1000 requests are done
	wg.Wait()
	isDone.Store(true)
	// wait for transition goroutines to exit before Shutdown to avoid them
	// racing with a subsequent test's initPHPThreads via mainThread.state
	transitionsWG.Wait()
}

// Test https://github.com/php/frankenphp/issues/2469
// A request queued for a thread when the server reloads must be served
// by the new threads, not rejected with ErrMaxWaitTimeExceeded.
func TestQueuedRequestSurvivesReload(t *testing.T) {
	t.Cleanup(Shutdown)

	initOpts := []Option{
		WithNumThreads(1),
		WithMaxThreads(1),
		WithMaxWaitTime(5 * time.Second),
	}
	assert.NoError(t, Init(initOpts...))

	doRequest := func(query string) error {
		r := httptest.NewRequest("GET", "http://localhost/sleep.php?"+query, nil)
		w := httptest.NewRecorder()
		req, err := NewRequestWithContext(r, WithRequestDocumentRoot(testDataPath, false))
		if err != nil {
			return err
		}

		return ServeHTTP(w, req)
	}

	// Occupy the single PHP thread so the next request has to wait in the queue.
	started := make(chan struct{})
	go func() {
		close(started)
		_ = doRequest("sleep=800")
	}()
	<-started
	time.Sleep(100 * time.Millisecond)

	queued := make(chan error, 1)
	go func() {
		queued <- doRequest("sleep=0")
	}()

	// Wait until the second request is genuinely queued waiting for a thread.
	deadline := time.Now().Add(2 * time.Second)
	for queuedRegularThreads.Load() == 0 {
		if !assert.True(t, time.Now().Before(deadline), "request was never queued") {
			return
		}
		time.Sleep(time.Millisecond)
	}

	// Reload while the request is queued, exactly like the Caddy module does.
	Shutdown()
	assert.NoError(t, Init(initOpts...))

	select {
	case err := <-queued:
		assert.NoError(t, err, "a queued request must not be rejected by a reload")
	case <-time.After(15 * time.Second):
		t.Fatal("the queued request never completed after the reload")
	}
}

func TestFinishBootingAWorkerScript(t *testing.T) {
	setupGlobals(t)

	_, err := initPHPThreads(1, 1, nil)
	assert.NoError(t, err)

	// boot the worker
	worker := getDummyWorker(t, "transition-worker-1.php")
	convertToWorkerThread(phpThreads[0], worker)
	phpThreads[0].state.WaitFor(state.Ready)

	dummyFC := phpThreads[0].handler.(*workerThread).dummyFrankenPHPContext
	assert.NotNil(t, dummyFC)
	assert.NotNil(t, dummyFC.ctx)
	assert.Nil(t, phpThreads[0].handler.(*workerThread).workerFrankenPHPContext)
	assert.False(
		t,
		phpThreads[0].handler.(*workerThread).isBootingScript,
		"isBootingScript should be false after the worker thread is ready",
	)

	drainPHPThreads()
	assert.Nil(t, phpThreads)
}

func TestReturnAnErrorIf2WorkersHaveTheSameFileName(t *testing.T) {
	resetGlobals()
	workers = []*worker{}
	workersByName = map[string]*worker{}
	globalWorkersByPath = map[string]*worker{}
	w, err1 := newWorker(workerOpt{fileName: testDataPath + "/index.php"})
	assert.NoError(t, err1)
	workers = append(workers, w)
	workersByName[w.name] = w
	globalWorkersByPath[w.fileName] = w
	_, err2 := newWorker(workerOpt{fileName: testDataPath + "/index.php"})
	assert.Error(t, err2, "two workers cannot have the same filename")
}

func TestReturnAnErrorIf2ModuleWorkersHaveTheSameName(t *testing.T) {
	resetGlobals()
	workers = []*worker{}
	workersByName = map[string]*worker{}
	w, err1 := newWorker(workerOpt{fileName: testDataPath + "/index.php", name: "workername"})
	assert.NoError(t, err1)
	workers = append(workers, w)
	workersByName[w.name] = w
	_, err2 := newWorker(workerOpt{fileName: testDataPath + "/hello.php", name: "workername"})
	assert.Error(t, err2, "two workers cannot have the same name")
}

func getDummyWorker(t *testing.T, fileName string) *worker {
	t.Helper()

	if workers == nil {
		workers = []*worker{}
	}

	worker, _ := newWorker(workerOpt{
		fileName: testDataPath + "/" + fileName,
		num:      1,
	})
	workers = append(workers, worker)

	return worker
}

func assertRequestBody(t *testing.T, url string, expected string) {
	r := httptest.NewRequest("GET", url, nil)
	w := httptest.NewRecorder()

	req, err := NewRequestWithContext(r, WithRequestDocumentRoot(testDataPath, false))
	assert.NoError(t, err)
	err = ServeHTTP(w, req)
	assert.NoError(t, err)
	resp := w.Result()
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, expected, string(body))
}

// create a mix of possible transitions of workers and regular threads
func allPossibleTransitions(worker1Path string, worker2Path string) []func(*phpThread) {
	return []func(*phpThread){
		convertToRegularThread,
		func(thread *phpThread) { thread.shutdown() },
		func(thread *phpThread) {
			if thread.state.Is(state.Reserved) {
				_ = thread.boot()
			}
		},
		func(thread *phpThread) { convertToWorkerThread(thread, globalWorkersByPath[worker1Path]) },
		convertToInactiveThread,
		func(thread *phpThread) { convertToWorkerThread(thread, globalWorkersByPath[worker2Path]) },
		convertToInactiveThread,
	}
}

func TestCorrectThreadCalculation(t *testing.T) {
	maxProcs := runtime.GOMAXPROCS(0) * 2
	oneWorkerThread := []workerOpt{{num: 1}}

	// default values
	testThreadCalculation(t, maxProcs, maxProcs, &opt{})
	testThreadCalculation(t, maxProcs, maxProcs, &opt{workers: oneWorkerThread})

	// num_threads is set: it counts the threads for regular requests, the
	// worker threads coming on top of it
	testThreadCalculation(t, 1, 1, &opt{numThreads: 1})
	testThreadCalculation(t, 3, 3, &opt{numThreads: 2, workers: oneWorkerThread})
	testThreadCalculation(t, 2, 2, &opt{numThreads: 1, workers: oneWorkerThread})
	testThreadCalculation(t, maxProcs+2, maxProcs+2, &opt{numThreads: 2, workers: []workerOpt{{}}})

	// max_threads is set
	testThreadCalculation(t, 1, 10, &opt{maxThreads: 10})
	testThreadCalculation(t, 2, 10, &opt{maxThreads: 10, workers: oneWorkerThread})
	testThreadCalculation(t, 6, 10, &opt{numThreads: 5, maxThreads: 10, workers: oneWorkerThread})

	// automatic max_threads
	testThreadCalculation(t, 1, -1, &opt{maxThreads: -1})
	testThreadCalculation(t, 2, -1, &opt{maxThreads: -1, workers: oneWorkerThread})
	testThreadCalculation(t, 2, -1, &opt{numThreads: 2, maxThreads: -1})
	testThreadCalculation(t, 3, -1, &opt{numThreads: 2, maxThreads: -1, workers: oneWorkerThread})

	// max_threads should be thread minimum + sum of worker max_threads
	testThreadCalculation(t, 2, 6, &opt{workers: []workerOpt{{num: 1, maxThreads: 5}}})
	testThreadCalculation(t, 6, 9, &opt{workers: []workerOpt{{num: 1, maxThreads: 4}, {num: 4, maxThreads: 4}}})
	testThreadCalculation(t, 14, 18, &opt{numThreads: 10, workers: []workerOpt{{num: 1, maxThreads: 4}, {num: 3, maxThreads: 4}}})

	// max_threads should remain equal to overall max_threads
	testThreadCalculation(t, 2, 5, &opt{maxThreads: 5, workers: []workerOpt{{num: 1, maxThreads: 3}}})
	testThreadCalculation(t, 3, 5, &opt{maxThreads: 5, workers: []workerOpt{{num: 1, maxThreads: 4}, {num: 1, maxThreads: 4}}})

	// a background worker counts like any worker, with one thread unless told otherwise
	oneBackgroundWorker := []workerOpt{{isBackgroundWorker: true}}
	testThreadCalculation(t, maxProcs, maxProcs, &opt{workers: oneBackgroundWorker})
	testThreadCalculation(t, 2, 2, &opt{numThreads: 1, workers: oneBackgroundWorker})
	testThreadCalculation(t, 2, 4, &opt{maxThreads: 4, workers: oneBackgroundWorker})
	testThreadCalculationError(t, &opt{numThreads: 1, maxThreads: 1, workers: oneBackgroundWorker})

	// a worker never eats into num_threads, so there is no floor to miss;
	// max_threads still has to fit what starts
	testThreadCalculationError(t, &opt{numThreads: 1, maxThreads: 1, workers: oneWorkerThread})

	// not enough max_threads
	testThreadCalculationError(t, &opt{numThreads: 2, maxThreads: 1})
	testThreadCalculationError(t, &opt{maxThreads: 1, workers: oneWorkerThread})

	// worker max_threads is bigger than overall max_threads
	testThreadCalculationError(t, &opt{maxThreads: 5, workers: []workerOpt{{num: 1, maxThreads: 10}}})

	// worker max_threads is smaller than num_threads
	testThreadCalculationError(t, &opt{workers: []workerOpt{{num: 3, maxThreads: 2}}})
}

func testThreadCalculation(t *testing.T, expectedNumThreads int, expectedMaxThreads int, o *opt) {
	t.Helper()

	_, err := calculateMaxThreads(o)
	assert.NoError(t, err, "no error should be returned")
	assert.Equal(t, expectedNumThreads, o.numThreads, "num_threads must be correct")
	assert.Equal(t, expectedMaxThreads, o.maxThreads, "max_threads must be correct")
}

func testThreadCalculationError(t *testing.T, o *opt) {
	t.Helper()

	_, err := calculateMaxThreads(o)
	assert.Error(t, err, "configuration must error")
}

// in a container, the memory limit of Go, which Caddy derives from the cgroup, caps the memory of the host
func TestAutomaticMaxThreadsHonorsTheGoMemoryLimit(t *testing.T) {
	if total := memory.TotalSysMemory(); total != 0 && total < 640<<20 {
		t.Skip("the system memory is lower than the limit")
	}
	t.Setenv("GOMEMLIMIT", "640MiB")
	previous := debug.SetMemoryLimit(640 << 20)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })

	assert.NoError(t, Init(WithNumThreads(2), WithMaxThreads(-1), WithPhpIni(map[string]string{"memory_limit": "64M"})))
	defer Shutdown()

	assert.Equal(t, 10, mainThread.maxThreads, "640 MB for threads of 64 MB")
}

func TestContextAndLoggerMustNotBeNil(t *testing.T) {
	log, ctx := getLogger(0)
	assert.NotNil(t, log, "logger is defined if all threads are inactive")
	assert.NotNil(t, ctx, "context is defined if all threads are inactive")

	fc := newContextFromMessage(nil, nil, nil, &worker{})
	assert.NotNil(t, fc.logger, "logger is defined for message context")
	assert.NotNil(t, fc.ctx, "context is defined for message context")

	r := httptest.NewRequest("GET", "http://localhost/index.php", nil)
	fc, _ = newContextFromRequest(r, nil, fallbackServer)
	assert.NotNil(t, fc.logger, "logger is defined for request context")
	assert.NotNil(t, fc.ctx, "context is defined for request context")

	fc, _ = newWorkerDummyContext(&worker{})
	assert.NotNil(t, fc.logger, "logger is defined for worker dummy context")
	assert.NotNil(t, fc.ctx, "context is defined for worker dummy context")
}

func TestThreadCreationFailureAtStartup(t *testing.T) {
	original := newCThread
	newCThread = func(int) bool { return false }
	t.Cleanup(func() { newCThread = original })

	assert.ErrorIs(t, Init(WithNumThreads(2)), ErrThreadCreation)
}

func TestThreadCreationFailureWhenScaling(t *testing.T) {
	_, err := initPHPThreads(1, 2, nil)
	assert.NoError(t, err)
	convertToRegularThread(phpThreads[0])

	original := newCThread
	newCThread = func(int) bool { return false }
	assert.Nil(t, getInactivePHPThread())
	assert.True(t, phpThreads[1].state.Is(state.Reserved))

	newCThread = original
	assert.Same(t, phpThreads[1], getInactivePHPThread())

	drainPHPThreads()
}

func failThreadCreation(t *testing.T, failures int64) *atomic.Int64 {
	t.Helper()

	var attempts atomic.Int64
	original := newCThread
	newCThread = func(threadIndex int) bool {
		if attempts.Add(1) <= failures {
			return false
		}

		return original(threadIndex)
	}
	t.Cleanup(func() { newCThread = original })

	return &attempts
}

func serveTestRequest(t *testing.T, path string) string {
	t.Helper()

	req := httptest.NewRequest("GET", "http://example.com/"+path, nil)
	fr, err := NewRequestWithContext(req, WithRequestDocumentRoot(testDataPath, false))
	assert.NoError(t, err)

	w := httptest.NewRecorder()
	assert.NoError(t, ServeHTTP(w, fr))
	body, _ := io.ReadAll(w.Result().Body)

	return string(body)
}

func TestRebootRetriesThreadCreation(t *testing.T) {
	assert.NoError(t, Init(WithNumThreads(1), WithMaxRequests(1)))
	attempts := failThreadCreation(t, 3)
	t.Cleanup(Shutdown)

	for range 3 {
		assert.Contains(t, serveTestRequest(t, "hello.php"), "Hello")
	}
	assert.Greater(t, attempts.Load(), int64(3))
}

func TestRebootThreadCreationFailure(t *testing.T) {
	workerPath := filepath.Join(testDataPath, "worker-with-counter.php")

	for _, tc := range []struct {
		name   string
		opts   []Option
		path   string
		thread func() *phpThread
	}{
		{"regular", []Option{WithNumThreads(1)}, "hello.php", func() *phpThread { return regularThreads[0] }},
		{"worker", []Option{WithNumThreads(2), WithWorkers("worker", workerPath, 1)}, "worker-with-counter.php", func() *phpThread { return workers[0].threads[0] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.NoError(t, Init(append(tc.opts, WithMaxRequests(1), WithMaxWaitTime(10*time.Second))...))

			var failing atomic.Bool
			failing.Store(true)
			original := newCThread
			newCThread = func(threadIndex int) bool { return !failing.Load() && original(threadIndex) }
			t.Cleanup(func() { newCThread = original })
			t.Cleanup(Shutdown)

			thread := tc.thread()
			assert.NotEmpty(t, serveTestRequest(t, tc.path))

			thread.state.WaitFor(state.Reserved)
			assert.NotContains(t, regularThreads, thread)
			for _, w := range workers {
				assert.NotContains(t, w.threads, thread)
			}

			failing.Store(false)
			assert.NotEmpty(t, serveTestRequest(t, tc.path), "requests must resume once threads can be created again")

			Shutdown()
		})
	}
}

// a background worker gets its thread back too
func TestRebootThreadCreationFailureBackgroundWorker(t *testing.T) {
	assert.NoError(t, Init(WithNumThreads(1), WithWorkers("basic", filepath.Join(testDataPath, "bgworker", "basic.php"), 1, WithWorkerBackground())))

	var failing atomic.Bool
	failing.Store(true)
	original := newCThread
	newCThread = func(threadIndex int) bool { return !failing.Load() && original(threadIndex) }
	t.Cleanup(func() { newCThread = original })
	t.Cleanup(Shutdown)

	w := workers[0]
	thread := w.threadsSnapshot()[0]
	RestartWorkers()
	thread.state.WaitFor(state.Reserved)
	assert.NotContains(t, w.threadsSnapshot(), thread)

	failing.Store(false)
	assert.Eventually(t, func() bool {
		threads := w.threadsSnapshot()

		return len(threads) == 1 && threads[0].state.Is(state.Ready)
	}, 10*time.Second, 10*time.Millisecond, "the pool must get its thread back once threads can be created again")
}

// threads given back to a pool after a failed reboot take the indexes the
// threads they replace held
func TestRebootThreadCreationFailureKeepsPoolIndexes(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, Init(WithNumThreads(1), WithWorkers("pool", filepath.Join(testDataPath, "bgworker", "pool-index.php"), 2,
		WithWorkerBackground(),
		WithWorkerEnv(map[string]string{"BG_SENTINEL_DIR": dir}),
	)))

	var failing atomic.Bool
	failing.Store(true)
	original := newCThread
	newCThread = func(threadIndex int) bool { return !failing.Load() && original(threadIndex) }
	t.Cleanup(func() { newCThread = original })
	t.Cleanup(Shutdown)

	threads := workers[0].threadsSnapshot()
	RestartWorkers()
	for _, thread := range threads {
		thread.state.WaitFor(state.Reserved)
	}
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.Mkdir(dir, 0o755))
	failing.Store(false)

	for i, want := range []string{"0/2", "1/2"} {
		assert.Eventually(t, func() bool {
			b, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(i)))

			return err == nil && string(b) == want
		}, 10*time.Second, 10*time.Millisecond, "index %d was not taken back", i)
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2)
}

// nothing waits for the first tick of a thread given back to a background
// worker after a failed reboot, Init() is over: neither may the next restart
// or Shutdown(), which a script crashing before that tick never reaches
func TestRestoredBackgroundWorkerThreadNeverTicks(t *testing.T) {
	runs := filepath.Join(t.TempDir(), "runs")
	assert.NoError(t, Init(WithNumThreads(1), WithWorkers("ready-once", filepath.Join(testDataPath, "bgworker", "ready-once.php"), 1,
		WithWorkerBackground(),
		WithWorkerEnv(map[string]string{"BG_COUNT_FILE": runs}),
	)))

	var failing atomic.Bool
	failing.Store(true)
	original := newCThread
	newCThread = func(threadIndex int) bool { return !failing.Load() && original(threadIndex) }
	t.Cleanup(func() { newCThread = original })
	shutDown := false
	t.Cleanup(func() {
		if !shutDown {
			Shutdown()
		}
	})

	thread := workers[0].threadsSnapshot()[0]
	RestartWorkers()
	thread.state.WaitFor(state.Reserved)
	failing.Store(false)

	// the thread the pool gets back runs the script again, which crashes before its first tick
	require.Eventually(t, func() bool {
		b, _ := os.ReadFile(runs)
		n, _ := strconv.Atoi(string(b))

		return n >= 3
	}, 10*time.Second, 10*time.Millisecond, "the pool did not get its thread back")

	// a hung step holds what a cleanup Shutdown() would wait for
	shutDown = true
	for _, step := range []struct {
		name string
		call func()
	}{
		{"RestartWorkers()", func() { RestartWorkers() }},
		{"Shutdown()", Shutdown},
	} {
		done := make(chan struct{})
		go func() {
			step.call()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s waits for the first tick of the restored thread", step.name)
		}
	}
}

func TestFailedRebootDoesNotBlockHandlerChange(t *testing.T) {
	assert.NoError(t, Init(WithNumThreads(1), WithMaxRequests(1)))

	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	original := newCThread
	newCThread = func(int) bool {
		once.Do(func() {
			close(entered)
			<-proceed
		})

		return false
	}
	t.Cleanup(func() { newCThread = original })
	t.Cleanup(Shutdown)

	thread := regularThreads[0]
	assert.NotEmpty(t, serveTestRequest(t, "hello.php"))
	<-entered

	changed := make(chan struct{})
	go func() {
		convertToInactiveThread(thread)
		close(changed)
	}()

	// wait until setHandler() holds handlerMu while the reboot is still pending
	for thread.handlerMu.TryRLock() {
		thread.handlerMu.RUnlock()
		runtime.Gosched()
	}
	close(proceed)

	select {
	case <-changed:
	case <-time.After(10 * time.Second):
		t.Fatal("setHandler() and the failed reboot deadlocked")
	}
}

func TestPoolRestored(t *testing.T) {
	configured, scaled := newPHPThread(0), newPHPThread(1)

	scalingMu.Lock()
	defer scalingMu.Unlock()
	t.Cleanup(func() { autoScaledThreads = nil })

	autoScaledThreads = []*phpThread{scaled}
	assert.True(t, poolRestored(1, []*phpThread{configured, scaled}), "an autoscaled thread that failed must not be restored")
	assert.Equal(t, []*phpThread{scaled}, autoScaledThreads)

	assert.True(t, poolRestored(1, []*phpThread{scaled}), "an autoscaled thread in a free slot must be kept")
	assert.Empty(t, autoScaledThreads, "the adopted thread must not be downscaled")

	assert.False(t, poolRestored(1, nil))
}

func TestReusedAutoScaledSlotIsTrackedOnce(t *testing.T) {
	thread := newPHPThread(0)

	scalingMu.Lock()
	defer scalingMu.Unlock()
	t.Cleanup(func() { autoScaledThreads = nil })

	// the slot of an autoscaled thread that failed to reboot, not yet removed by deactivateThreads()
	autoScaledThreads = []*phpThread{thread}
	trackAutoScaledThread(thread)
	assert.Equal(t, []*phpThread{thread}, autoScaledThreads)
}
