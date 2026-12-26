package frankenphp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func submitUntilBlocked(p *threadPool, fc *frankenPHPContext) <-chan error {
	result := make(chan error, 1)
	go func() { result <- p.handleRequest(fc) }()
	synctest.Wait()
	return result
}

func TestSchedulerQueue(t *testing.T) {
	old := maxWaitTime.Swap(0)
	t.Cleanup(func() { maxWaitTime.Store(old) })

	for _, tc := range []struct {
		name        string
		fast, scale bool
	}{
		{"channel", false, false},
		{"FIFO", true, false},
		{"channel/scale", false, true},
		{"FIFO/scale", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testWorkerQueue(t, tc.fast, tc.scale) })
		})
	}
}

func testWorkerQueue(t *testing.T, fast, scalable bool) {
	t.Helper()
	w := &worker{stopped: make(chan struct{}), maxThreads: 1}
	p := &w.threads
	p.requestChan = make(chan *frankenPHPContext)
	var scale chan *frankenPHPContext
	if scalable {
		scale = make(chan *frankenPHPContext)
	}
	p.config.Store(&dispatchConfig{metrics: nullMetrics{}, scale: scale})
	thread := &phpThread{}
	submit := func() (*frankenPHPContext, context.CancelFunc, <-chan error) {
		p.queue.fast.Store(fast)
		ctx, cancel := context.WithCancel(t.Context())
		fc := &frankenPHPContext{ctx: ctx, worker: w, startedAt: time.Now(), responseWriter: httptest.NewRecorder()}
		return fc, cancel, submitUntilBlocked(p, fc)
	}

	// Removing the middle request must preserve the order of its neighbours.
	first, cancelFirst, a := submit()
	middle, cancelMiddle, b := submit()
	last, cancelLast, c := submit()
	defer cancelLast()
	require.EqualValues(t, 3, p.queuedRequests.Load())
	cancelMiddle()
	require.NoError(t, <-b)
	require.EqualValues(t, 2, p.queuedRequests.Load())
	require.Nil(t, middle.prev)
	require.Nil(t, middle.next)
	if fast {
		require.NotNil(t, first.queueWait)
		require.Same(t, last, first.next)
		require.Same(t, first, last.prev)
	} else {
		require.Nil(t, p.queue.head)
		require.Nil(t, p.queue.tail)
	}
	require.Same(t, first, thread.nextRequest(p))
	cancelFirst()
	synctest.Wait()
	require.Empty(t, a, "accepted request still belongs to PHP")
	first.closeContext()
	require.NoError(t, <-a)
	require.Same(t, last, thread.nextRequest(p))
	last.closeContext()
	require.NoError(t, <-c)
	require.Zero(t, p.queuedRequests.Load())

	maxWaitTime.Store(int64(time.Second))
	timed, cancelTimed, timeout := submit()
	defer cancelTimed()
	require.ErrorIs(t, <-timeout, ErrMaxWaitTimeExceeded)
	require.Equal(t, http.StatusServiceUnavailable, timed.responseWriter.(*httptest.ResponseRecorder).Code)
	require.Zero(t, p.queuedRequests.Load())

	// A detached thread can be replaced. Pickup ends scaling and the
	// queue timeout, but PHP retains the writer until completion.
	accepted, cancelAccepted, finished := submit()
	defer cancelAccepted()
	if scalable {
		require.Same(t, accepted, <-scale)
	}
	require.Same(t, accepted, thread.nextRequest(p))
	synctest.Wait()
	require.Zero(t, p.queuedRequests.Load())
	select {
	case <-scale:
		t.Fatal("accepted request still asks for a thread")
	default:
	}
	time.Sleep(2 * time.Second)
	synctest.Wait()
	require.Empty(t, finished)
	accepted.closeContext()
	require.NoError(t, <-finished)

	maxWaitTime.Store(0)
	_, cancelPending, stopped := submit()
	defer cancelPending()
	close(w.stopped)
	require.ErrorIs(t, <-stopped, ErrNotRunning)
	require.Zero(t, p.queuedRequests.Load())
}

func TestSchedulerIdle(t *testing.T) {
	old := maxWaitTime.Swap(-1)
	t.Cleanup(func() { maxWaitTime.Store(old) })
	synctest.Test(t, func(t *testing.T) {
		p := &threadPool{}
		p.config.Store(&dispatchConfig{metrics: nullMetrics{}, immediate: true})
		thread := &phpThread{requestChan: make(chan *frankenPHPContext)}
		p.attach(thread)

		// After the cold start, an uncontended yield permits one immediate
		// handoff. Every idle handoff must beat the expired queue timeout.
		for _, uncontended := range []bool{false, true, false, true} {
			received := make(chan *frankenPHPContext, 1)
			go func() { received <- thread.nextRequest(p) }()
			synctest.Wait()
			ctx, cancel := context.WithCancel(t.Context())
			fc := &frankenPHPContext{ctx: ctx, startedAt: time.Now()}
			result := submitUntilBlocked(p, fc)
			require.Len(t, received, 1)
			require.Same(t, fc, <-received)
			require.Nil(t, fc.done)
			cancel()
			synctest.Wait()
			require.Empty(t, result)
			fc.closeContext()
			require.NoError(t, <-result)
			require.Equal(t, uncontended, p.queue.uncontended)
			require.Zero(t, p.queue.idle)
			require.Nil(t, p.queue.head)
			require.Nil(t, p.queue.tail)
		}
	})
}

func TestSchedulerTakenBeforePark(t *testing.T) {
	p := &threadPool{}
	fc := &frankenPHPContext{ctx: t.Context(), dispatch: &dispatchConfig{metrics: nullMetrics{}}}
	fc.completion.Add(1)
	require.True(t, p.offer(fc))
	require.Same(t, fc, p.queue.take())
	fc.closeContext()
	// A late sender must keep the original completion signal and must
	// not leave an entry in the queue gauge after PHP has finished.
	wait, err := p.waitForThread(fc, true)
	require.NoError(t, err)
	require.True(t, wait)
	fc.completion.Wait()
	require.Nil(t, fc.done)
	require.Zero(t, p.queuedRequests.Load())
}

// A returning thread and a sender cancelling a request race for sole ownership.
func TestSchedulerOfferOwnership(t *testing.T) {
	for range 1000 {
		p := &threadPool{}
		fc := &frankenPHPContext{done: make(chan any)}
		p.offer(fc)
		received := make(chan *frankenPHPContext, 1)
		go func() { received <- p.queue.take() }()
		cancelled := p.queue.withdraw(fc)
		require.Equal(t, !cancelled, <-received == fc)
		require.Nil(t, p.queue.head)
		require.Nil(t, p.queue.tail)
	}
}

func TestSchedulerParking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &threadPool{requestChan: make(chan *frankenPHPContext)}
		p.config.Store(&dispatchConfig{metrics: nullMetrics{}})
		p.queue.fast.Store(true)
		// The worker checked the queue but has not begun receiving yet.
		require.Nil(t, p.queue.take())
		fc := &frankenPHPContext{ctx: t.Context(), done: make(chan any), startedAt: time.Now()}
		result := submitUntilBlocked(p, fc)
		require.EqualValues(t, 1, p.queuedRequests.Load())
		require.Nil(t, p.queue.head)
		require.Same(t, fc, <-p.requestChan)
		p.queue.unpark()
		fc.closeContext()
		require.NoError(t, <-result)
		require.Zero(t, p.queue.idle)
		require.Zero(t, p.queuedRequests.Load())
	})
}

func TestSchedulerTransition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &threadPool{requestChan: make(chan *frankenPHPContext, 1)}
		thread := &phpThread{drainChan: make(chan struct{})}
		first, second, queued := &frankenPHPContext{}, &frankenPHPContext{}, &frankenPHPContext{}
		p.queuedRequests.Add(1)
		p.requestChan <- queued
		p.offer(first)
		p.offer(second)
		require.Same(t, first, thread.nextRequest(p))
		require.False(t, p.queue.fast.Load())
		// A full offer queue cannot keep older channel senders waiting forever.
		require.Same(t, queued, thread.nextRequest(p))
		require.True(t, p.queue.fast.Load())
		time.Sleep(directPickupInterval)
		// A long request disables new offers but must leave existing ones reachable.
		require.Same(t, second, thread.nextRequest(p))
		require.False(t, p.queue.fast.Load())
		pending := &frankenPHPContext{}
		p.offer(pending)
		p.requestChan <- queued
		close(thread.drainChan)
		require.Nil(t, thread.nextRequest(p))
		require.True(t, p.queue.withdraw(pending))
		require.Same(t, queued, <-p.requestChan)
	})
}

func TestRegularOfferSurvivesPoolReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &threadPool{}
		p.reset(1)
		p.config.Store(&dispatchConfig{metrics: nullMetrics{}})
		p.queue.fast.Store(true)
		fc := &frankenPHPContext{ctx: t.Context(), startedAt: time.Now()}
		result := submitUntilBlocked(p, fc)
		require.Same(t, fc, p.queue.head)
		require.NotNil(t, fc.queueWait)
		require.Equal(t, fc.done, fc.queueWait)

		// A reload can enable scaling while a fixed-pool request waits.
		p.reset(1)
		p.config.Store(&dispatchConfig{metrics: nullMetrics{}, scale: make(chan *frankenPHPContext)})
		thread := &phpThread{}
		require.Same(t, fc, thread.nextRequest(p))
		require.Zero(t, p.queuedRequests.Load())
		synctest.Wait()
		require.Empty(t, result)
		fc.closeContext()
		require.NoError(t, <-result)
	})
}

func startDeferredWorker(t *testing.T, name, script string, num int, opts ...Option) (Workers, *worker) {
	t.Helper()
	api, option := WithExtensionWorkers(name, script, num)
	require.NoError(t, Init(append(opts, option)...))
	t.Cleanup(Shutdown)
	w := api.(*extensionWorkers).internalWorker.Load()
	return api, w
}

func TestDeferredWorkerPool(t *testing.T) {
	api, w := startDeferredWorker(t, "pool", "testdata/transition-worker-1.php", 4, WithNumThreads(1), WithMaxRequests(31))
	for range 3 {
		var group sync.WaitGroup
		for range 32 {
			group.Go(func() {
				for range 20 {
					out := httptest.NewRecorder()
					if err := api.SendRequest(out, httptest.NewRequest("GET", "http://example.test/pool", nil)); err != nil || out.Body.String() != "Hello from worker 1" {
						t.Errorf("error %v body %q", err, out.Body.String())
						return
					}
				}
			})
		}
		group.Wait()
		require.Nil(t, w.threads.queue.head)
		require.Nil(t, w.threads.queue.tail)
		require.Zero(t, w.threads.queuedRequests.Load())
		require.True(t, RestartWorkers())
	}
}

func TestDeferredWorkerLifecycle(t *testing.T) {
	api, w := startDeferredWorker(t, "messages", "testdata/message-worker.php", 1, WithNumThreads(2), WithMaxRequests(2))

	for i := range 6 {
		if i == 3 {
			require.True(t, RestartWorkers())
		}
		msg, err := api.SendMessage(t.Context(), "hello", nil)
		require.NoError(t, err)
		require.Equal(t, "received message: hello", msg)
	}
	assertRequestBody(t, "http://localhost/transition-regular.php", "Hello from regular thread")
	Shutdown()
	require.ErrorIs(t, w.handleRequest(&frankenPHPContext{}), ErrNotRunning)
}

// Hold the worker inside an actual PHP write while another request queues.
type deferredWorkerWriter struct {
	*httptest.ResponseRecorder
	writing chan struct{}
	release chan struct{}
}

func (w *deferredWorkerWriter) Write(data []byte) (int, error) {
	select {
	case w.writing <- struct{}{}:
	default:
	}
	<-w.release

	return w.ResponseRecorder.Write(data)
}

func TestDeferredWorkerQueueDuringRestart(t *testing.T) {
	api, w := startDeferredWorker(t, "http", "testdata/transition-worker-1.php", 1, WithNumThreads(1))
	drain := w.threads.snapshot()[0].drainChan

	writer := &deferredWorkerWriter{httptest.NewRecorder(), make(chan struct{}, 1), make(chan struct{})}
	release := sync.OnceFunc(func() { close(writer.release) })
	defer release()
	send := func(rw http.ResponseWriter, path string) <-chan error {
		result := make(chan error, 1)
		go func() { result <- api.SendRequest(rw, httptest.NewRequest("GET", "http://example.test/"+path, nil)) }()
		return result
	}
	first := send(writer, "first")
	select {
	case <-writer.writing:
	case <-time.After(3 * time.Second):
		t.Fatal("first request never reached the writer")
	}

	out := httptest.NewRecorder()
	second := send(out, "second")
	require.Eventually(t, func() bool { return w.threads.queuedRequests.Load() == 1 }, 3*time.Second, time.Millisecond)
	restarted := make(chan bool, 1)
	go func() { restarted <- RestartWorkers() }()
	select {
	case <-drain:
	case <-time.After(3 * time.Second):
		t.Fatal("restart did not start draining the worker")
	}
	release()
	require.True(t, <-restarted)
	require.NoError(t, <-first)
	require.NoError(t, <-second)
	require.Equal(t, "Hello from worker 1", out.Body.String())
}
