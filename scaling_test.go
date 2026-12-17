package frankenphp

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dunglas/frankenphp/internal/state"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestScaleARegularThreadUpAndDown(t *testing.T) {
	t.Cleanup(Shutdown)

	assert.NoError(t, Init(
		WithNumThreads(1),
		WithMaxThreads(2),
	))

	autoScaledThread := phpThreads[1]

	// scale up
	scaleRegularThread(mainThread.done, mainThread.state)
	assert.Equal(t, state.Ready, autoScaledThread.state.Get())
	assert.IsType(t, &regularThread{}, autoScaledThread.handler)

	// on down-scale, the thread will be marked as inactive
	setLongWaitTime(t, autoScaledThread)
	deactivateThreads(mainThread.done)
	assert.IsType(t, &inactiveThread{}, autoScaledThread.handler)
}

func TestTotalThreadsMetricFollowsAutoScaling(t *testing.T) {
	t.Cleanup(Shutdown)

	m := NewPrometheusMetrics(prometheus.NewRegistry())
	assert.NoError(t, Init(
		WithNumThreads(1),
		WithMaxThreads(2),
		WithMetrics(m),
	))
	assert.Equal(t, float64(1), testutil.ToFloat64(m.totalThreads))

	autoScaledThread := phpThreads[1]

	// scale up: the autoscaled thread is counted
	scaleRegularThread(mainThread.done, mainThread.state)
	assert.Equal(t, state.Ready, autoScaledThread.state.Get())
	assert.Equal(t, float64(2), testutil.ToFloat64(m.totalThreads))

	// scale down: back to num_threads
	setLongWaitTime(t, autoScaledThread)
	deactivateThreads(mainThread.done)
	assert.IsType(t, &inactiveThread{}, autoScaledThread.handler)
	assert.Equal(t, float64(1), testutil.ToFloat64(m.totalThreads))
}

func TestScaleAWorkerThreadUpAndDown(t *testing.T) {
	t.Cleanup(Shutdown)

	workerName := "worker1"
	workerPath := filepath.Join(testDataPath, "transition-worker-1.php")
	// one thread for regular requests, one for the worker, one to scale into
	assert.NoError(t, Init(
		WithNumThreads(1),
		WithMaxThreads(3),
		WithWorkers(workerName, workerPath, 1,
			WithWorkerEnv(map[string]string{}),
			WithWorkerWatchMode([]string{}),
			WithWorkerMaxFailures(0),
		),
	))

	autoScaledThread := phpThreads[2]

	// scale up
	scaleWorkerThread(workersByName[workerName], mainThread.done, mainThread.state)
	assert.Equal(t, state.Ready, autoScaledThread.state.Get())

	// on down-scale, the thread will be marked as inactive
	setLongWaitTime(t, autoScaledThread)
	deactivateThreads(mainThread.done)
	assert.IsType(t, &inactiveThread{}, autoScaledThread.handler)
}

func TestMaxIdleTimePreventsEarlyDeactivation(t *testing.T) {
	t.Cleanup(Shutdown)

	assert.NoError(t, Init(
		WithNumThreads(1),
		WithMaxThreads(2),
		WithMaxIdleTime(time.Hour),
	))

	autoScaledThread := phpThreads[1]

	// scale up
	scaleRegularThread(mainThread.done, mainThread.state)
	assert.Equal(t, state.Ready, autoScaledThread.state.Get())

	// set wait time to 30 minutes (less than 1 hour max idle time)
	autoScaledThread.state.SetWaitTime(time.Now().Add(-30 * time.Minute))
	deactivateThreads(mainThread.done)
	assert.IsType(t, &regularThread{}, autoScaledThread.handler, "thread should still be active after 30min with 1h max idle time")

	// set wait time to over 1 hour (exceeds max idle time)
	autoScaledThread.state.SetWaitTime(time.Now().Add(-time.Hour - time.Minute))
	deactivateThreads(mainThread.done)
	assert.IsType(t, &inactiveThread{}, autoScaledThread.handler, "thread should be deactivated after exceeding max idle time")
}

func setLongWaitTime(t *testing.T, thread *phpThread) {
	t.Helper()

	thread.state.SetWaitTime(time.Now().Add(-time.Hour))
}

func TestTotalThreadsMetricFollowsFailedReboot(t *testing.T) {
	workerPath := filepath.Join(testDataPath, "worker-with-counter.php")

	for _, tc := range []struct {
		name   string
		opts   []Option
		path   string
		thread func() *phpThread
	}{
		{"regular", []Option{WithNumThreads(1)}, "hello.php", func() *phpThread { return regularThreads.items[0] }},
		{"worker", []Option{WithNumThreads(2), WithWorkers("worker", workerPath, 1)}, "worker-with-counter.php", func() *phpThread { return workers[0].threads.items[0] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewPrometheusMetrics(prometheus.NewRegistry())
			assert.NoError(t, Init(append(tc.opts, WithMaxRequests(1), WithMaxWaitTime(10*time.Second), WithMetrics(m))...))
			total := testutil.ToFloat64(m.totalThreads)

			var failing atomic.Bool
			failing.Store(true)
			original := newCThread
			newCThread = func(threadIndex int) bool { return !failing.Load() && original(threadIndex) }
			t.Cleanup(func() { newCThread = original })
			t.Cleanup(Shutdown)

			thread := tc.thread()
			assert.NotEmpty(t, serveTestRequest(t, tc.path))
			thread.state.WaitFor(state.Reserved)
			assert.Eventually(t, func() bool { return testutil.ToFloat64(m.totalThreads) == total-1 }, 5*time.Second, 10*time.Millisecond)

			failing.Store(false)
			assert.NotEmpty(t, serveTestRequest(t, tc.path))
			assert.Eventually(t, func() bool { return testutil.ToFloat64(m.totalThreads) == total }, 5*time.Second, 10*time.Millisecond)

			Shutdown()
		})
	}
}

func TestTotalThreadsMetricSkipsFailedAutoScaledThread(t *testing.T) {
	m := NewPrometheusMetrics(prometheus.NewRegistry())
	assert.NoError(t, Init(WithNumThreads(1), WithMaxThreads(2), WithMetrics(m)))
	original := newCThread
	t.Cleanup(func() { newCThread = original })
	t.Cleanup(Shutdown)

	autoScaledThread := phpThreads[1]
	scaleRegularThread(mainThread.done, mainThread.state)
	assert.Equal(t, float64(2), testutil.ToFloat64(m.totalThreads))

	newCThread = func(threadIndex int) bool {
		return threadIndex != autoScaledThread.threadIndex && original(threadIndex)
	}
	assert.True(t, RestartWorkers())
	autoScaledThread.state.WaitFor(state.Reserved)
	assert.Eventually(t, func() bool { return testutil.ToFloat64(m.totalThreads) == 1 }, 2*time.Second, 10*time.Millisecond)
}

func TestDeactivateThreadsSkipsAfterDrain(t *testing.T) {
	t.Cleanup(Shutdown)

	assert.NoError(t, Init(WithNumThreads(1), WithMaxThreads(2)))
	autoScaledThread := phpThreads[1]
	scaleRegularThread(mainThread.done, mainThread.state)
	setLongWaitTime(t, autoScaledThread)

	done := make(chan struct{})
	close(done)
	deactivateThreads(done)
	assert.IsType(t, &regularThread{}, autoScaledThread.handler)
}
