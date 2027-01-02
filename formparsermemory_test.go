package frankenphp

import (
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Go memory escapes memory_limit: it must stay proportional to the body
func TestParseMultipartMemory(t *testing.T) {
	limits := formLimits{maxInputVars: 1000, maxFileUploads: 20, maxMultipartBodyParts: -1, fileUploads: true}

	for _, tc := range []struct {
		name     string
		parts    int
		part     string
		maxRatio uint64
	}{
		{"fields", 1000, `Content-Disposition: form-data; name="a"` + "\r\n\r\n" + strings.Repeat("v", 8<<10), 2},
		// each file has 6 variable names and 2 protected ones
		{"long names of empty file inputs", 500, `Content-Disposition: form-data; name="` + strings.Repeat("n", 16<<10) + `"; filename=""` + "\r\n\r\n", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Repeat("--b\r\n"+tc.part+"\r\n", tc.parts) + "--b--\r\n"
			b := formBuffersPool.New().(*formBuffers)

			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			_, rejection := parseMultipart(b, strings.NewReader(body), "multipart/form-data; boundary=b", int64(len(body)), limits)
			runtime.GC()
			runtime.ReadMemStats(&after)

			require.Nil(t, rejection)
			require.NotEmpty(t, b.entries)
			ratio := (after.HeapAlloc - before.HeapAlloc) / uint64(len(body))
			t.Logf("retained %d times the body", ratio)
			assert.LessOrEqual(t, ratio, tc.maxRatio)
			runtime.KeepAlive(b)
			runtime.KeepAlive(body)
		})
	}
}
