package frankenphp_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEarlyDataIsMarked(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "index.php"), []byte("<?php echo json_encode([$_SERVER['HTTP_EARLY_DATA'] ?? null, getallheaders()['Early-Data'] ?? null]);"), 0o644))
	server, err := frankenphp.NewServer(root)
	require.NoError(t, err)
	initServers(t, frankenphp.WithServer(server))

	for _, tc := range []struct {
		name              string
		handshakeComplete bool
		header            string
		want              string
	}{
		{"early data", false, "", `["1","1"]`},
		{"early data with a forged marker", false, "0", `["1","1"]`},
		{"handshake complete", true, "", `[null,null]`},
		{"marked by a proxy", true, "1", `["1","1"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://example.com/index.php", nil)
			req.TLS.HandshakeComplete = tc.handshakeComplete
			if tc.header != "" {
				req.Header.Set("Early-Data", tc.header)
			}
			headers := req.Header.Clone()

			body, _ := serverRequest(t, server, req)
			assert.Equal(t, tc.want, body)
			assert.Equal(t, headers, req.Header, "the headers of the caller must not change")
		})
	}
}
