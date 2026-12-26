package frankenphp

// #include "frankenphp.h"
import "C"
import (
	"log/slog"
	"time"

	"github.com/dunglas/frankenphp/internal/state"
)

// representation of a non-worker PHP thread
// executes PHP scripts in a web context
// implements the threadHandler interface
type regularThread struct {
	fc           *frankenPHPContext
	state        *state.ThreadState
	thread       *phpThread
	requestCount int
}

var (
	regularThreads    threadPool
	numRegularThreads int
)

func init() {
	regularThreads.reset(0)
}

func convertToRegularThread(thread *phpThread) {
	thread.setHandler(&regularThread{
		thread: thread,
		state:  thread.state,
	}, &regularThreads)
}

// beforeScriptExecution returns the name of the script or an empty string on shutdown
func (handler *regularThread) beforeScriptExecution() string {
	switch handler.state.Get() {
	case state.TransitionRequested:
		regularThreads.detach(handler.thread)
		return handler.thread.transitionToNewHandler()

	case state.TransitionComplete:
		handler.thread.updateContext(false)
		handler.state.Set(state.Ready)

		return handler.waitForRequest()
	case state.Ready:
		return handler.waitForRequest()
	case state.Rebooting, state.ForceRebooting:
		return ""
	case state.RebootReady:
		handler.requestCount = 0
		handler.thread.requestStarted = time.Time{}
		handler.state.Set(state.Ready)
		return handler.waitForRequest()

	case state.ShuttingDown:
		regularThreads.detach(handler.thread)
		// signal to stop
		return ""
	}

	panic("unexpected state: " + handler.state.Name())
}

func (handler *regularThread) afterScriptExecution(_ int) {
	handler.thread.requestCount.Add(1)
	handler.afterRequest()
}

func (handler *regularThread) frankenPHPContext() *frankenPHPContext {
	return handler.fc
}

func (handler *regularThread) name() string {
	return "Regular PHP Thread"
}

func (handler *regularThread) drain() {}

func (handler *regularThread) waitForRequest() string {
	// max_requests reached: restart the thread to clean up all ZTS state
	if maxRequestsPerThread > 0 && handler.requestCount >= maxRequestsPerThread {
		if globalLogger.Enabled(globalCtx, slog.LevelDebug) {
			globalLogger.LogAttrs(globalCtx, slog.LevelDebug, "max requests reached, restarting thread",
				slog.Int("thread", handler.thread.threadIndex),
				slog.Int("max_requests", maxRequestsPerThread),
			)
		}

		if handler.thread.reboot() {
			return ""
		}
	}

	handler.state.MarkAsWaiting(true)

	fc := handler.thread.nextRequest(&regularThreads)
	if fc == nil {
		return handler.beforeScriptExecution()
	}

	handler.requestCount++
	handler.thread.contextMu.Lock()
	handler.fc = fc
	handler.thread.contextMu.Unlock()
	handler.state.MarkAsWaiting(false)

	return fc.scriptFilename
}

func (handler *regularThread) afterRequest() {
	handler.fc.closeContext()
	handler.thread.contextMu.Lock()
	handler.fc = nil
	handler.thread.contextMu.Unlock()
}
