package memory

import (
	"math"
	"runtime/debug"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func setMemoryLimit(t *testing.T, limit int64, explicit bool) {
	if explicit {
		t.Setenv("GOMEMLIMIT", strconv.FormatInt(limit, 10))
	} else {
		t.Setenv("GOMEMLIMIT", "")
	}
	previous := debug.SetMemoryLimit(limit)
	t.Cleanup(func() { debug.SetMemoryLimit(previous) })
}

func TestAvailableIsTheSystemMemoryWithoutLimit(t *testing.T) {
	setMemoryLimit(t, math.MaxInt64, false)

	assert.Equal(t, TotalSysMemory(), Available())
}

func TestAvailableIsTheMemoryLimitWhenLower(t *testing.T) {
	if total := TotalSysMemory(); total != 0 && total <= 512<<20 {
		t.Skip("the system memory is lower than the limit")
	}
	setMemoryLimit(t, 512<<20, true)

	assert.Equal(t, uint64(512<<20), Available())
}

func TestAvailableIsTheSystemMemoryWhenTheLimitIsHigher(t *testing.T) {
	total := TotalSysMemory()
	if total == 0 || total > math.MaxInt64/2 {
		t.Skip("the system memory is unknown")
	}
	setMemoryLimit(t, int64(total)*2, true)

	assert.Equal(t, total, Available())
}

func TestAvailableIgnoresAnImplicitLimitWithoutTheSystemMemory(t *testing.T) {
	if TotalSysMemory() != 0 {
		t.Skip("the system memory is known")
	}
	setMemoryLimit(t, 512<<20, false)

	assert.Zero(t, Available())
}
