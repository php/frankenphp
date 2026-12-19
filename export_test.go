package frankenphp

// TrackReadPostCalls toggles counting of go_read_post invocations for tests.
func TrackReadPostCalls(enabled bool) {
	readPostCallCount.Store(0)
	trackReadPostCalls.Store(enabled)
}

// ReadPostCallCount returns the number of go_read_post calls recorded since
// TrackReadPostCalls was enabled.
func ReadPostCallCount() int64 {
	return readPostCallCount.Load()
}
