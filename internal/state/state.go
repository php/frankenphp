package state

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

type State int

const (
	// lifecycle States of a thread
	Reserved State = iota // stable
	Booting
	BootRequested
	ShuttingDown
	Done

	// these States are 'stable' and safe to transition from at any time
	Inactive // stable
	Ready    // stable

	// States necessary for transitioning between different handlers
	TransitionRequested
	TransitionInProgress
	TransitionComplete

	// thread is exiting the C loop for a full ZTS restart (max_requests)
	Rebooting
	ForceRebooting
	// C thread has exited and ZTS state is cleaned up, ready to spawn a new C thread
	RebootReady
	// all threads are yielding for main thread reboot
	YieldingForReboot
)

func (s State) String() string {
	switch s {
	case Reserved:
		return "reserved"
	case Booting:
		return "booting"
	case BootRequested:
		return "boot requested"
	case ShuttingDown:
		return "shutting down"
	case Done:
		return "done"
	case Inactive:
		return "inactive"
	case Ready:
		return "ready"
	case TransitionRequested:
		return "transition requested"
	case TransitionInProgress:
		return "transition in progress"
	case TransitionComplete:
		return "transition complete"
	case Rebooting:
		return "rebooting"
	case ForceRebooting:
		return "rebooting (force)"
	case RebootReady:
		return "reboot ready"
	case YieldingForReboot:
		return "yielding for reboot"
	default:
		return "unknown"
	}
}

type ThreadState struct {
	// currentState is written under mu and read lock-free via atomic loads.
	currentState atomic.Int32
	mu           sync.RWMutex
	subscribers  []stateSubscriber
	// how long threads have been waiting in stable states (unix ms, 0 = not waiting)
	waitingSince atomic.Int64
}

type stateSubscriber struct {
	states []State
	ch     chan struct{}
}

func NewThreadState() *ThreadState {
	ts := &ThreadState{
		subscribers: []stateSubscriber{},
		mu:          sync.RWMutex{},
	}
	ts.currentState.Store(int32(Reserved))
	return ts
}

func (ts *ThreadState) Is(state State) bool {
	return State(ts.currentState.Load()) == state
}

func (ts *ThreadState) CompareAndSwap(compareTo State, swapTo State) bool {
	ts.mu.Lock()
	ok := State(ts.currentState.Load()) == compareTo
	if ok {
		ts.currentState.Store(int32(swapTo))
		ts.notifySubscribers(swapTo)
	}
	ts.mu.Unlock()

	return ok
}

func (ts *ThreadState) Name() string {
	return ts.Get().String()
}

func (ts *ThreadState) Get() State {
	return State(ts.currentState.Load())
}

func (ts *ThreadState) Set(nextState State) {
	ts.mu.Lock()
	ts.currentState.Store(int32(nextState))
	ts.notifySubscribers(nextState)
	ts.mu.Unlock()
}

func (ts *ThreadState) notifySubscribers(nextState State) {
	if len(ts.subscribers) == 0 {
		return
	}

	n := 0
	for _, sub := range ts.subscribers {
		if !slices.Contains(sub.states, nextState) {
			ts.subscribers[n] = sub
			n++
			continue
		}
		close(sub.ch)
	}

	ts.subscribers = ts.subscribers[:n]
}

// WaitFor blocks until the thread reaches a certain state
func (ts *ThreadState) WaitFor(states ...State) {
	ts.mu.Lock()
	if slices.Contains(states, State(ts.currentState.Load())) {
		ts.mu.Unlock()

		return
	}

	sub := stateSubscriber{
		states: states,
		ch:     make(chan struct{}),
	}
	ts.subscribers = append(ts.subscribers, sub)
	ts.mu.Unlock()
	<-sub.ch
}

func (ts *ThreadState) WaitForStateWithTimeout(timeout time.Duration, states ...State) bool {
	ts.mu.Lock()
	if slices.Contains(states, State(ts.currentState.Load())) {
		ts.mu.Unlock()

		return true
	}

	sub := stateSubscriber{
		states: states,
		ch:     make(chan struct{}),
	}
	ts.subscribers = append(ts.subscribers, sub)
	ts.mu.Unlock()

	select {
	case <-sub.ch:
		return true
	case <-time.After(timeout):
		ts.mu.Lock()
		// remove subscriber so there is no leak potential
		ts.subscribers = slices.DeleteFunc(ts.subscribers, func(s stateSubscriber) bool {
			return sub.ch == s.ch
		})
		ts.mu.Unlock()
		return false
	}
}

// RequestSafeStateChange safely requests a state change from a different goroutine
// returns false if the thread is already reserved, shutting down, or done
func (ts *ThreadState) RequestSafeStateChange(nextState State) bool {
	ts.mu.Lock()
	switch State(ts.currentState.Load()) {
	// disallow state changes when already shutting down or done
	case Reserved, ShuttingDown, Done:
		ts.mu.Unlock()

		return false
	// ready and inactive are stable states to transition from
	case Ready, Inactive:
		ts.currentState.Store(int32(nextState))
		ts.notifySubscribers(nextState)
		ts.mu.Unlock()

		return true
	}
	ts.mu.Unlock()

	// Done too: a thread that ends on its own goes ShuttingDown then Done without
	// being stable again, and only Done means its C side is gone
	ts.WaitFor(Ready, Inactive, Reserved, Done)

	return ts.RequestSafeStateChange(nextState)
}

// MarkAsWaiting hints that the thread reached a stable state and is waiting for requests or shutdown
func (ts *ThreadState) MarkAsWaiting(isWaiting bool) {
	if isWaiting {
		ts.waitingSince.Store(time.Now().UnixMilli())
	} else {
		ts.waitingSince.Store(0)
	}
}

// IsInWaitingState returns true if a thread is waiting for a request or shutdown
func (ts *ThreadState) IsInWaitingState() bool {
	return ts.waitingSince.Load() != 0
}

// WaitTime returns the time since the thread is waiting in a stable state in ms
func (ts *ThreadState) WaitTime() int64 {
	since := ts.waitingSince.Load()
	if since == 0 {
		return 0
	}
	return time.Now().UnixMilli() - since
}

func (ts *ThreadState) SetWaitTime(t time.Time) {
	ts.waitingSince.Store(t.UnixMilli())
}
