package frankenphp_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebPharIgnoresQueryString(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "build.php"), []byte(`<?php
$phar = new Phar(__DIR__.'/app.phar');
$phar->addFromString('index.php', '<?php echo "index";');
$phar->addFromString('secret.php', '<?php echo "secret";');
$phar->addFromString('path-info.php', '<?php echo $_SERVER["PATH_INFO"];');
$phar->setStub('<?php $_SERVER; Phar::webPhar(); __HALT_COMPILER();');
$dual = new Phar(__DIR__.'/dual.phar');
$dual->addFromString('cli.php', '<?php echo "cli";');
$dual->addFromString('web.php', '<?php echo "web";');
$dual->setStub(Phar::createDefaultStub('cli.php', 'web.php'));
echo "built";
`), 0o644))

	server, err := frankenphp.NewServer(root, frankenphp.WithServerSplitPath([]string{".phar", ".php"}))
	require.NoError(t, err)
	initServers(t, frankenphp.WithServer(server), frankenphp.WithPhpIni(map[string]string{"phar.readonly": "0"}))

	require.Equal(t, "built", serverGet(t, server, "http://example.com/build.php"))

	assert.Equal(t, "secret", serverGet(t, server, "http://example.com/app.phar/secret.php?.phps"), "the query string must not turn the entry into a source listing")
	assert.Equal(t, "index", serverGet(t, server, "http://example.com/app.phar/index.php?/../secret.php"), "the query string must not select the entry")
	assert.Equal(t, "/a", serverGet(t, server, "http://example.com/app.phar/path-info.php/a?"+strings.Repeat("q", 64)), "PATH_INFO must not be read past its end")
	assert.Equal(t, "/AAAA", serverGet(t, server, "http://example.com/app.phar/path-info.php/%41%41%41%41"))

	assert.Equal(t, "web", serverGet(t, server, "http://example.com/dual.phar/web.php"))
	for _, u := range []string{"/app.phar/secret.php%3F.phps", "/app.phar/secret.php%3Fx", "/app.phar/path-info.php/%3F%3F%3F%3F", "/dual.phar/%3F"} {
		w := httptest.NewRecorder()
		assert.ErrorIs(t, server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://example.com"+u, nil)), frankenphp.ErrInvalidRequestPath, u)
		assert.Equal(t, http.StatusBadRequest, w.Code, u)
	}
}
