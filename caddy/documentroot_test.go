package caddy_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caddyserver/caddy/v2/caddytest"
	"github.com/stretchr/testify/require"
)

func documentRootTree(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	for name, body := range map[string]string{
		"tenants/a/index.php":       "<?php echo 'tenant a';",
		"tenant-a/public/index.php": "<?php echo 'tenant a';",
		"tenants/shared.php":        "<?php echo 'SECRET';",
		"private/secret.php":        "<?php echo 'SECRET';",
		"private/public/secret.php": "<?php echo 'SECRET';",
	} {
		p := filepath.Join(base, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	}

	return base
}

func assertNotServed(t *testing.T, tester *caddytest.Tester, path, tenant string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://localhost:"+testPort+path, nil)
	require.NoError(t, err)
	req.Header.Set("X-Tenant", tenant)
	resp, err := tester.Client.Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.NotContains(t, string(body), "SECRET", "tenant %q path %q: status %d", tenant, path, resp.StatusCode)
}

func TestDocumentRootPlaceholderEscape(t *testing.T) {
	base := documentRootTree(t)

	for name, tc := range map[string]struct {
		site   string
		path   string
		tenant string
	}{
		"php root, dot-dot": {
			site: "route {\nphp {\nroot " + strconv.Quote(base+"/tenants/{http.request.header.X-Tenant}") + "\n}\n}",
			path: "/private/secret.php", tenant: "..",
		},
		"php_server root, dot-dot": {
			site: "php_server {\nroot " + strconv.Quote(base+"/tenants/{http.request.header.X-Tenant}") + "\n}",
			path: "/private/secret.php", tenant: "..",
		},
		// The advisory's own reproduction: root set by Caddy's root directive.
		"root directive + php_server, dot-dot": {
			site: "root * " + strconv.Quote(base+"/tenants/{http.request.header.X-Tenant}") + "\nphp_server",
			path: "/private/secret.php", tenant: "..",
		},
		"root directive + php, dot-dot": {
			site: "root * " + strconv.Quote(base+"/tenants/{http.request.header.X-Tenant}") + "\nroute {\nphp\n}",
			path: "/private/secret.php", tenant: "..",
		},
		// A placeholder inside a segment must not open the parent directory.
		"php root, placeholder mid-segment": {
			site: "route {\nphp {\nroot " + strconv.Quote(base+"/tenant-{http.request.header.X-Tenant}/public") + "\n}\n}",
			path: "/secret.php", tenant: "/../private",
		},
		"php root, encoded dot-dot in query": {
			site: "route {\nphp {\nroot " + strconv.Quote(base+"/tenants/{http.request.uri.query.tenant}") + "\n}\n}",
			path: "/private/secret.php?tenant=%2e%2e",
		},
	} {
		t.Run(name, func(t *testing.T) {
			tester := caddytest.NewTester(t)
			initTestServer(t, tester, `
				{
					skip_install_trust
					admin localhost:2999
				}
				http://localhost:`+testPort+` {
					`+tc.site+`
				}
			`, "caddyfile")

			assertNotServed(t, tester, tc.path, tc.tenant)
		})
	}
}

// A root that starts with a placeholder has no fixed part to check against.
func TestDocumentRootPlaceholderOutsideWorkingDirectory(t *testing.T) {
	testdata, err := filepath.Abs("../testdata")
	require.NoError(t, err)
	t.Setenv("FRANKENPHP_TEST_ROOT", testdata)

	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			route {
				php {
					root {env.FRANKENPHP_TEST_ROOT}
				}
			}
		}
	`, "caddyfile")

	tester.AssertGetResponse("http://localhost:"+testPort+"/hello.php", http.StatusOK, "Hello from PHP")
}

func TestDocumentRootInheritedPlaceholderOutsideWorkingDirectory(t *testing.T) {
	repository, err := filepath.Abs("..")
	require.NoError(t, err)

	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			root * `+strconv.Quote(repository)+`
			route {
				php {
					root {http.vars.root}/testdata
				}
			}
		}
	`, "caddyfile")

	tester.AssertGetResponse("http://localhost:"+testPort+"/hello.php", http.StatusOK, "Hello from PHP")
}

// "." segments never climb, so a fixed root may keep them.
func TestDocumentRootInheritedFixedDotSegment(t *testing.T) {
	testdata, err := filepath.Abs("../testdata")
	require.NoError(t, err)

	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			root * `+strconv.Quote(testdata+"/.")+`
			php_server
		}
	`, "caddyfile")

	tester.AssertGetResponse("http://localhost:"+testPort+"/hello.php", http.StatusOK, "Hello from PHP")
}

// Relative roots: the client value must not climb above the working directory or the fixed "..".
func TestDocumentRootRelativePlaceholderEscape(t *testing.T) {
	repository, err := filepath.Abs("..")
	require.NoError(t, err)
	parentPath := "/" + filepath.Base(repository) + "/testdata/hello.php"

	for name, tc := range map[string]struct {
		site string
		path string
	}{
		"php root ./": {
			site: "route {\nphp {\nroot \"./{http.request.header.X-Tenant}\"\n}\n}",
			path: "/testdata/hello.php",
		},
		"root directive ./ + php_server": {
			site: "root * \"./{http.request.header.X-Tenant}\"\nphp_server",
			path: "/testdata/hello.php",
		},
		"php root ../": {
			site: "route {\nphp {\nroot \"../{http.request.header.X-Tenant}\"\n}\n}",
			path: parentPath,
		},
	} {
		t.Run(name, func(t *testing.T) {
			tester := caddytest.NewTester(t)
			initTestServer(t, tester, `
				{
					skip_install_trust
					admin localhost:2999
				}
				http://localhost:`+testPort+` {
					`+tc.site+`
				}
			`, "caddyfile")

			req, err := http.NewRequest(http.MethodGet, "http://localhost:"+testPort+tc.path, nil)
			require.NoError(t, err)
			req.Header.Set("X-Tenant", "..")
			resp, err := tester.Client.Do(req)
			require.NoError(t, err)
			body, _ := io.ReadAll(resp.Body)
			require.NoError(t, resp.Body.Close())
			require.NotContains(t, string(body), "Hello from PHP", "status %d", resp.StatusCode)
		})
	}
}

// Environment variables come from the operator, so their dot segments stay allowed.
func TestDocumentRootEnvPlaceholderDotDot(t *testing.T) {
	caddyDir, err := filepath.Abs(".")
	require.NoError(t, err)
	t.Setenv("FRANKENPHP_TEST_DIR", caddyDir)

	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			route {
				php {
					root {env.FRANKENPHP_TEST_DIR}/../testdata
				}
			}
		}
	`, "caddyfile")

	tester.AssertGetResponse("http://localhost:"+testPort+"/hello.php", http.StatusOK, "Hello from PHP")
}

// Unknown placeholders stay literal, as with ReplaceKnown, instead of opening the parent directory.
func TestDocumentRootUnknownPlaceholder(t *testing.T) {
	base := documentRootTree(t)

	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			route {
				php {
					root `+strconv.Quote(base+"/tenants/{frankenphp.test.unknown}")+`
				}
			}
		}
	`, "caddyfile")

	assertNotServed(t, tester, "/shared.php", "")
}

// A leading inherited root is a whole path: "." is fine there.
func TestDocumentRootLeadingVarsRootDot(t *testing.T) {
	tester := caddytest.NewTester(t)
	initTestServer(t, tester, `
		{
			skip_install_trust
			admin localhost:2999
		}
		http://localhost:`+testPort+` {
			root * .
			route {
				php {
					root {http.vars.root}/../testdata
				}
			}
		}
	`, "caddyfile")

	tester.AssertGetResponse("http://localhost:"+testPort+"/hello.php", http.StatusOK, "Hello from PHP")
}
