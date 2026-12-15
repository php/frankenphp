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

func TestRejectNULByteInDocumentRoot(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "avatar.gif"), []byte("GIF89a<?php echo 'executed';"), 0o644))

	require.NoError(t, frankenphp.Init())
	t.Cleanup(frankenphp.Shutdown)

	req, err := frankenphp.NewRequestWithContext(
		httptest.NewRequest(http.MethodGet, "http://example.com/index.php", nil),
		frankenphp.WithRequestDocumentRoot(dir+"/avatar.gif\x00/public", false),
	)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	_ = frankenphp.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.NotContains(t, w.Body.String(), "executed")
}
