package frankenphp_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// the threads that never ran a script delete the timer PHP created for them too
func TestIdleThreadsDeleteTheirTimer(t *testing.T) {
	if !frankenphp.Config().ZendMaxExecutionTimers {
		t.Skip("PHP is built without Zend Max Execution Timers")
	}
	timers := func() int {
		b, err := os.ReadFile("/proc/self/timers")
		if err != nil {
			t.Skipf("the timers of the process can't be listed: %s", err)
		}

		return len(regexp.MustCompile(`(?m)^ID:`).FindAll(b, -1))
	}

	before := timers()
	require.NoError(t, frankenphp.Init(frankenphp.WithNumThreads(4)))
	t.Cleanup(frankenphp.Shutdown)
	assert.Equal(t, before+4, timers())

	frankenphp.Shutdown()
	assert.Equal(t, before, timers())
}
