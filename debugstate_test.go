package frankenphp_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/require"
)

func TestDebugStateDuringRestarts(t *testing.T) {
	var (
		stop atomic.Bool
		wg   sync.WaitGroup
	)

	defer func() {
		stop.Store(true)
		wg.Wait()
	}()

	for range 4 {
		wg.Go(func() {
			for !stop.Load() {
				frankenphp.DebugState()
				frankenphp.Thread(0)
			}
		})
	}

	for range 300 {
		require.NoError(t, frankenphp.Init(frankenphp.WithNumThreads(16)))
		frankenphp.Shutdown()
	}
}
