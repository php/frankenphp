package frankenphp

import (
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/dunglas/frankenphp/internal/cpu"
	"github.com/dunglas/frankenphp/internal/state"
)

const (
	// requests have to be stalled for at least this amount of time before scaling
	minStallTime = 5 * time.Millisecond
	// time to check for CPU usage before scaling a single thread
	cpuProbeTime = 120 * time.Millisecond
	// do not scale over this amount of CPU usage
	maxCpuUsageForScaling = 0.8
	// downscale idle threads every x seconds
	downScaleCheckTime = 5 * time.Second
	// max amount of threads stopped in one iteration of downScaleCheckTime
	maxTerminationCount = 10
	// default time an autoscaled thread may be idle before being deactivated
	defaultMaxIdleTime = 5 * time.Second
)

var (
	ErrMaxThreadsReached       = errors.New("max amount of overall threads reached")
	errMaxWorkerThreadsReached = errors.New("max amount of worker threads reached")

	maxIdleTime       = defaultMaxIdleTime
	scaleChan         chan *frankenPHPContext
	autoScaledThreads = []*phpThread{}
	scalingMu         = new(sync.RWMutex)
)

func initAutoScaling(mainThread *phpMainThread) {
	if mainThread.maxThreads <= mainThread.numThreads {
		return
	}

	// reused across reloads so queued requests aren't orphaned on a stale channel
	if scaleChan == nil {
		scaleChan = make(chan *frankenPHPContext)
	}

	done := mainThread.done
	mstate := mainThread.state

	scalingMu.Lock()
	maxScaledThreads := mainThread.maxThreads - mainThread.numThreads
	autoScaledThreads = make([]*phpThread, 0, maxScaledThreads)
	scalingMu.Unlock()

	go startUpscalingThreads(maxScaledThreads, scaleChan, done, mstate)
	go startDownScalingThreads(done)
}

func addRegularThread() (*phpThread, error) {
	thread, err := inactivePHPThread()
	if err != nil {
		return nil, err
	}
	convertToRegularThread(thread)
	thread.state.WaitFor(state.Ready, state.Inactive, state.Reserved) // stable states

	return thread, nil
}

func addWorkerThread(worker *worker) (*phpThread, error) {
	if worker.isAtThreadLimit() {
		return nil, errMaxWorkerThreadsReached
	}

	thread, err := inactivePHPThread()
	if err != nil {
		return nil, err
	}
	convertToWorkerThread(thread, worker)
	thread.state.WaitFor(state.Ready, state.Inactive, state.Reserved) // stable states

	return thread, nil
}

// a thread whose reboot failed stays listed until the next downscale check, and its slot can be reused before that
func trackAutoScaledThread(thread *phpThread) {
	if !slices.Contains(autoScaledThreads, thread) {
		autoScaledThreads = append(autoScaledThreads, thread)
	}
}

// reportTotalThreads must be called with scalingMu held; threads lost to a failed reboot are not counted.
func reportTotalThreads() {
	started := mainThread.numThreads - missingThreads(numRegularThreads, regularThreads.snapshot())
	for _, w := range workers {
		started -= missingThreads(w.num, w.threads.snapshot())
	}

	for _, thread := range autoScaledThreads {
		if !thread.state.Is(state.Reserved) {
			started++
		}
	}

	metrics.TotalThreads(started)
}

func missingThreads(size int, pool []*phpThread) int {
	for _, thread := range pool {
		if !slices.Contains(autoScaledThreads, thread) {
			size--
		}
	}

	return max(0, size)
}

// raising max_threads doesn't help when the OS refuses to create threads
func scalingFailureMessage(err error) string {
	if errors.Is(err, ErrThreadCreation) {
		return "could not start a new PHP thread"
	}

	return "could not increase max_threads, consider raising this limit"
}

// scaleWorkerThread adds a worker PHP thread automatically
func scaleWorkerThread(worker *worker, done chan struct{}, mstate *state.ThreadState) {
	// probe CPU usage before acquiring the lock (avoids holding lock during 120ms sleep)
	if !cpu.ProbeCPUs(cpuProbeTime, maxCpuUsageForScaling, done) {
		return
	}

	scalingMu.Lock()
	defer scalingMu.Unlock()

	if !mstate.Is(state.Ready) {
		return
	}

	thread, err := addWorkerThread(worker)
	if err != nil {
		if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
			globalLogger.LogAttrs(globalCtx, slog.LevelWarn, scalingFailureMessage(err), slog.String("worker", worker.name), slog.Any("error", err))
		}

		return
	}

	trackAutoScaledThread(thread)
	reportTotalThreads()

	if globalLogger.Enabled(globalCtx, slog.LevelInfo) {
		globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "upscaling worker thread", slog.String("worker", worker.name), slog.Int("thread", thread.threadIndex), slog.Int("num_threads", len(autoScaledThreads)))
	}
}

// scaleRegularThread adds a regular PHP thread automatically
func scaleRegularThread(done chan struct{}, mstate *state.ThreadState) {
	// probe CPU usage before acquiring the lock (avoids holding lock during 120ms sleep)
	if !cpu.ProbeCPUs(cpuProbeTime, maxCpuUsageForScaling, done) {
		return
	}

	scalingMu.Lock()
	defer scalingMu.Unlock()

	if !mstate.Is(state.Ready) {
		return
	}

	thread, err := addRegularThread()
	if err != nil {
		if globalLogger.Enabled(globalCtx, slog.LevelWarn) {
			globalLogger.LogAttrs(globalCtx, slog.LevelWarn, scalingFailureMessage(err), slog.Any("error", err))
		}

		return
	}

	trackAutoScaledThread(thread)
	reportTotalThreads()

	if globalLogger.Enabled(globalCtx, slog.LevelInfo) {
		globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "upscaling regular thread", slog.Int("thread", thread.threadIndex), slog.Int("num_threads", len(autoScaledThreads)))
	}
}

func startUpscalingThreads(maxScaledThreads int, scale chan *frankenPHPContext, done chan struct{}, mstate *state.ThreadState) {
	for {
		scalingMu.Lock()
		scaledThreadCount := len(autoScaledThreads)
		scalingMu.Unlock()
		if scaledThreadCount >= maxScaledThreads {
			// we have reached max_threads, check again later
			select {
			case <-done:
				return
			case <-time.After(downScaleCheckTime):
				continue
			}
		}

		select {
		case fc := <-scale:
			timeSinceStalled := time.Since(fc.startedAt)

			// if the request has not been stalled long enough, wait and repeat
			if timeSinceStalled < minStallTime {
				select {
				case <-done:
					return
				case <-time.After(minStallTime - timeSinceStalled):
					continue
				}
			}

			// if the request has been stalled long enough, scale
			if fc.worker == nil {
				scaleRegularThread(done, mstate)
				continue
			}

			if fc.worker.stopped.Load() {
				continue
			}

			// check for max worker threads here again in case requests overflowed while waiting
			if fc.worker.isAtThreadLimit() {
				if globalLogger.Enabled(globalCtx, slog.LevelInfo) {
					globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "cannot scale worker thread, max threads reached for worker", slog.String("worker", fc.worker.name))
				}

				continue
			}

			scaleWorkerThread(fc.worker, done, mstate)
		case <-done:
			return
		}
	}
}

func startDownScalingThreads(done chan struct{}) {
	for {
		select {
		case <-done:
			return
		case <-time.After(downScaleCheckTime):
			deactivateThreads(done)
		}
	}
}

// deactivateThreads checks all threads and removes those that have been inactive for too long
func deactivateThreads(done chan struct{}) {
	stoppedThreadCount := 0
	scalingMu.Lock()
	defer scalingMu.Unlock()

	// a tick that waited for the lock while threads were drained must not read the globals shutdown resets
	select {
	case <-done:
		return
	default:
	}

	defer reportTotalThreads()
	for i, thread := range slices.Backward(autoScaledThreads) {
		// the thread might have been stopped otherwise, remove it
		if thread.state.Is(state.Reserved) {
			autoScaledThreads = slices.Delete(autoScaledThreads, i, i+1)
			continue
		}

		waitTime := thread.state.WaitTime()
		if stoppedThreadCount > maxTerminationCount || waitTime == 0 {
			continue
		}

		// convert threads to inactive if they have been idle for too long
		if thread.state.Is(state.Ready) && waitTime > maxIdleTime.Milliseconds() {
			convertToInactiveThread(thread)
			stoppedThreadCount++
			autoScaledThreads = slices.Delete(autoScaledThreads, i, i+1)

			if globalLogger.Enabled(globalCtx, slog.LevelInfo) {
				globalLogger.LogAttrs(globalCtx, slog.LevelInfo, "downscaling thread", slog.Int("thread", thread.threadIndex), slog.Int64("wait_time", waitTime), slog.Int("num_threads", len(autoScaledThreads)))
			}

			continue
		}

		// TODO: Completely stopping threads is more memory efficient
		// Some PECL extensions like #1296 will prevent threads from fully stopping (they leak memory)
		// Reactivate this if there is a better solution or workaround
		// if thread.state.Is(state.Inactive) && waitTime > maxThreadIdleTime.Milliseconds() {
		// 	logger.LogAttrs(nil, slog.LevelDebug, "auto-stopping thread", slog.Int("thread", thread.threadIndex))
		// 	thread.shutdown()
		// 	stoppedThreadCount++
		// 	autoScaledThreads = slices.Delete(autoScaledThreads, i, i+1)
		// 	continue
		// }
	}
}
