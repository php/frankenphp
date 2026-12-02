package memory

import (
	"math"
	"os"
	"runtime/debug"
)

// Available returns the system memory capped by the Go memory limit, which Caddy derives from the container, or 0 if unknown.
func Available() uint64 {
	total := TotalSysMemory()
	limit := debug.SetMemoryLimit(-1)
	// without the system memory, only an explicit GOMEMLIMIT is meaningful: Caddy's own is a fraction of the RAM
	if limit <= 0 || limit == math.MaxInt64 || (total == 0 && os.Getenv("GOMEMLIMIT") == "") {
		return total
	}
	if total == 0 || uint64(limit) < total {
		return uint64(limit)
	}

	return total
}
