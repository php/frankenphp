package frankenphp

import (
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEnsureLeadingSlash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		expected string
	}{
		{"/index.php", "/index.php"},
		{"index.php", "/index.php"},
		{"/", "/"},
		{"", ""},
		{"/path/to/script.php", "/path/to/script.php"},
		{"path/to/script.php", "/path/to/script.php"},
		{"/index.php/path/info", "/index.php/path/info"},
		{"index.php/path/info", "/index.php/path/info"},
	}

	for _, tt := range tests {
		t.Run(tt.input+"-"+tt.expected, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, ensureLeadingSlash(tt.input), "ensureLeadingSlash(%q)", tt.input)
		})
	}
}

// TestSanitizedPathJoin covers the common join/traversal behaviour on every
// platform: whatever the request path, the result must stay inside root.
func TestSanitizedPathJoin(t *testing.T) {
	t.Parallel()

	const root = "/var/www"

	tests := []struct {
		name     string
		reqPath  string
		expected string
	}{
		{"leading slash", "/index.php", filepath.Join(root, "index.php")},
		{"multiple leading slashes", "///index.php", filepath.Join(root, "index.php")},
		{"multiple root slashes", "//", filepath.Clean(root) + separator},
		{"rooted nested traversal", "//foo/../../bar/", filepath.Join(root, "bar") + separator},
		{"no leading slash", "index.php", filepath.Join(root, "index.php")},
		{"nested", "/foo/bar/index.php", filepath.Join(root, "foo", "bar", "index.php")},
		{"empty req path returns root", "", filepath.Clean(root)},
		{"root req path returns root", "/", filepath.Clean(root)},
		{"trailing slash preserved", "/sub/", filepath.Join(root, "sub") + separator},
		{"dot segments collapsed", "/foo/./bar", filepath.Join(root, "foo", "bar")},
		// Traversal attempts must never escape root; the "../" segments are
		// stripped and the result is re-anchored under root.
		{"parent traversal contained", "../../etc/passwd", filepath.Join(root, "etc", "passwd")},
		{"rooted parent traversal contained", "/../../etc/passwd", filepath.Join(root, "etc", "passwd")},
		{"traversal up to root", "/../..", filepath.Clean(root)},
		{"mid-path traversal contained", "foo/../../bar", filepath.Join(root, "bar")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := sanitizedPathJoin(root, tt.reqPath)
			assert.Equal(t, tt.expected, got, "sanitizedPathJoin(%q, %q)", root, tt.reqPath)
		})
	}
}

// TestSanitizedPathJoinEmptyRoot guards the documented default: an empty root
// is treated as the current directory.
func TestSanitizedPathJoinEmptyRoot(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "index.php", sanitizedPathJoin("", "index.php"))
}

// Caddy path matchers treat "\" as a regular byte on POSIX: turning it into a
// separator would execute a script that path-scoped rules never matched.
func TestSanitizedPathJoinPOSIXBackslash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a separator on Windows")
	}

	t.Parallel()

	assert.Equal(t, `/var/www/admin\panel.php`, sanitizedPathJoin("/var/www", `/admin\panel.php`))
}

// TestSanitizedPathJoinWindowsTraversal guards against path traversal on
// Windows, where the previous filepath.Clean("/"+reqPath) treated a leading
// "//" as a UNC/volume prefix, so drive- and UNC-prefixed request paths
// survived cleaning and pointed SCRIPT_FILENAME outside the document root.
// filepath.IsLocal must now reject them and fall back to root. It only runs
// on Windows because filepath's volume handling is OS-specific.
func TestSanitizedPathJoinWindowsTraversal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific volume/UNC handling")
	}

	t.Parallel()

	const root = `C:\inetpub\wwwroot`

	// Each of these is non-local on Windows and must collapse to root, never to
	// a path with a drive letter or UNC share that escapes the document root.
	payloads := []string{
		`..\..\..\Windows\win.ini`,                      // backslash traversal, the canonical vector
		`..\..\..\..\..\..\..\..\..\..\Windows\win.ini`, // deeper than root, must still not escape
		`c:/Windows/win.ini`,                            // drive-relative
		`C:\Windows\win.ini`,                            // drive-absolute
		`\\server\share\evil.php`,                       // UNC share
	}

	for _, p := range payloads {
		got := sanitizedPathJoin(root, p)
		assert.Equalf(t, root, got, "payload %q must not escape root", p)
		assert.Falsef(t, strings.Contains(got, ".."), "payload %q left a traversal segment", p)
	}
}

func TestSplitRemoteAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		addr     string
		wantIP   string
		wantPort string
	}{
		{"ipv4 with port", "1.2.3.4:5", "1.2.3.4", "5"},
		{"ipv6 bracketed with port", "[::1]:443", "::1", "443"},
		{"ipv6 zone bracketed with port", "[fe80::1%eth0]:443", "fe80::1%eth0", "443"},
		{"ipv4 without port", "192.168.0.1", "192.168.0.1", ""},
		{"empty", "", "", ""},
		{"only colon", ":", "", ""},
		// Must not panic: would crash the process via the cgo callback.
		{"lone open bracket", "[", "[", ""},
		{"open bracket with port", "[:9000", "[", "9000"},
		{"empty brackets", "[]", "", ""},
		{"opening bracket with colon", "[:", "[", ""},
		{"unterminated bracket with port", "[::1:80", "[::1", "80"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ip, port := splitRemoteAddr(tt.addr)
			assert.Equal(t, tt.wantIP, ip, "splitRemoteAddr(%q) ip", tt.addr)
			assert.Equal(t, tt.wantPort, port, "splitRemoteAddr(%q) port", tt.addr)
		})
	}
}

func TestHasWindowsShortName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path     string
		expected bool
	}{
		{"/index.php", false},
		{"/UPLOAD~1.PHP", true},
		{"/upload~1.php", true},
		{"/UPLOA~12/index.php", true},
		{`/uploads\UPLOAD~1.PHP`, true},
		{"/UPLOAD~1.PHP. ", true},
		{"/~1.php", false},
		{"/UPLOAD~.php", false},
		{"/UPLOAD~1A.php", false},
		{"/LONGNAME~1/index.php", false},
		{"/UPLOAD~1.PHPX", false},
		{"/a+b~1.php", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, hasWindowsShortName(tt.path))
		})
	}
}

func TestInvalidWindowsScriptPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path     string
		expected bool
	}{
		{"/index.php", false},
		{"/admin/tool.php", false},
		{"/a b/c.d-e_f~g.php", false},
		{"/ünïcode/日本.php", false},
		{"/index.php::$DATA", true},
		{"/UPLOAD~1.PHP", true},
		{"/admi>/tool.php", true},
		{"/admi</tool.php", true},
		{`/admi"/tool.php`, true},
		{"/uploads/a<.php", true},
		{"/admi|/tool.php", true},
		{"/admi?/tool.php", true},
		{"/admi*/tool.php", true},
		{"/admi\x1f/tool.php", true},
		{"/admi\x00/tool.php", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, invalidWindowsScriptPath(tt.path))
		})
	}
}

func TestMergeSlashes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"/", "/"},
		{"//", "/"},
		{"/a/b", "/a/b"},
		{"//a", "/a"},
		{"/a//b///c/", "/a/b/c/"},
		{"a////", "a/"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, mergeSlashes(tt.input))
		})
	}
}

func TestCleanRequestPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		expected string
	}{
		{"/index.php", "/index.php"},
		{"index.php", "index.php"},
		{"/index.php/path//info/", "/index.php/path//info/"},
		{"/.well-known/a.php", "/.well-known/a.php"},
		{"/a.php/...", "/a.php/..."},
		{"/admin/a.php/../../b.php", "/b.php"},
		{"/admin/a.php//../../b.php", "/b.php"},
		{"/admin/a.php/./../../b.php/", "/b.php/"},
		{"/a.php/info/../", "/a.php/"},
		{"/a.php/..", "/"},
		{"/a.php/../", "/"},
		{"/../../a.php", "/a.php"},
		{`/admin/a.php/..\..\b.php`, `/admin/a.php/..\..\b.php`},
		{"/admin/a.php/.../../../tool.php", "/admin/tool.php"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, cleanRequestPath(tt.input, false))
		})
	}
}

func TestCleanRequestPathWindows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		expected string
	}{
		{"/index.php", "/index.php"},
		{"/admin./tool.php", "/admin./tool.php"},
		{`/admin/a.php/..\..\b.php`, "/b.php"},
		{"/admin/a.php/.../../../tool.php", "/tool.php"},
		{"/admin/a.php/.. ./../../tool.php", "/tool.php"},
		{"/admin/a.php./../tool.php", "/admin/tool.php"},
		{"/a.php/info. /", "/a.php/info. /"},
		{"/a.php/./info. /", "/a.php/info/"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, cleanRequestPath(tt.input, true))
		})
	}
}

func TestEscapedPathSelectsAnotherScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		target   string
		expected bool
	}{
		{"/index.php", false},
		{"/a%20b.php/info", false},
		{"/index.php/a%2fb", false},
		{"/index.php/a%2f..%2fb", false},
		{"/admin/../index.php", false},
		{"/public/tool.php%2f..%2f..%2fadmin%2ftool.php", true},
		{"/public/tool.php/..%2f..%2fadmin/tool.php", true},
		{"/public/%2e%2e/admin/tool.php", true},
		{"/public%2f..%2fadmin/tool.php", true},
		{"/%2Fadm%20panel/tool.php", true},
		{"/adm%20panel%2f/tool.php", true},
		{"//hello%2Ephp", false},
		{"/index.php/a%2f%2fb", false},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()

			u, err := url.ParseRequestURI(tt.target)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tt.expected, escapedPathSelectsAnotherScript(u, nil, false))
		})
	}
}

func TestEscapedPathSelectsAnotherScriptWindows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		target   string
		expected bool
	}{
		{`/dir\index.php`, false},
		{`/dir\index.php\info`, false},
		{"/dir%5Cindex.php/info", false},
		{"/index.php/a%5C..%5Cb", false},
		{`/public/tool.php\..\..\admin\tool.php`, true},
		{"/public/tool.php%5C..%5C..%5Cadmin%5Ctool.php", true},
		{"/public/tool.php%2f..%2f..%2fadmin%2ftool.php", true},
		{"/%5Cadm%20panel/tool.php", true},
		{"/dir%2e/index.php", true},
		{"/dir%2e/./index.php", true},
		{"/dir%2E%2fx/./index.php", true},
		{"/admin%2Ftool.php%2Fx/%20/../public/y.php", true},
		{"/admin%2Ftool.php%2Fx/%2e/../public/y.php", true},
		{"/admin%2Ftool.php%2Fx/%2E%20./../public/y.php", true},
		{"/admin%5Ctool.php%5Cx/%20/../public/y.php", true},
		{"/x/%2e%20/../admin/tool.php", true},
		{"/public//%2e%20/../admin/tool.php", true},
		{"/public/.../../admin/tool.php", true},
		{"/index.php/releases/v1./current/../notes", false},
		{"/x/%2e%20/a/../../admin/tool.php", true},
		{"/admin%2Ftool.php%2Fx%2Fy/%2e%2e/../public/y.php", true},
		{"/admin%2Ftool.php%2Fx%2Fy/.%2e/../public/y.php", true},
		{"/admin%2Ftool.php%2Fx/%20/a%2Fb/../../public/y.php", true},
		{"/admin%5Ctool.php%5Cx/%2e/a%5Cb/../../public/y.php", true},
		{"/my%20folder/index.php", false},
		{"/articles/caf%C3%A9/index.php", false},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()

			u, err := url.ParseRequestURI(tt.target)
			if !assert.NoError(t, err) {
				return
			}
			assert.Equal(t, tt.expected, escapedPathSelectsAnotherScript(u, nil, true))
		})
	}
}

func BenchmarkEscapedPathSelectsAnotherScriptWindows(b *testing.B) {
	for _, target := range []string{"/index.php", "/articles/caf%C3%A9/index.php", "/my%20folder/index.php"} {
		u, _ := url.ParseRequestURI(target)

		b.Run(target, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				escapedPathSelectsAnotherScript(u, nil, true)
			}
		})
	}
}

func TestSplitPos(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		splitPath []string
		wantPos   int
	}{
		{
			name:      "simple php extension",
			path:      "/path/to/script.php",
			splitPath: []string{".php"},
			wantPos:   19,
		},
		{
			name:      "php extension with path info",
			path:      "/path/to/script.php/some/path",
			splitPath: []string{".php"},
			wantPos:   19,
		},
		{
			name:      "case insensitive match",
			path:      "/path/to/script.PHP",
			splitPath: []string{".php"},
			wantPos:   19,
		},
		{
			name:      "mixed case match",
			path:      "/path/to/script.PhP/info",
			splitPath: []string{".php"},
			wantPos:   19,
		},
		{
			name:      "no match",
			path:      "/path/to/script.txt",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "empty split path",
			path:      "/path/to/script.php",
			splitPath: []string{},
			wantPos:   0,
		},
		{
			name:      "multiple split paths first match",
			path:      "/path/to/script.php",
			splitPath: []string{".php", ".phtml"},
			wantPos:   19,
		},
		{
			name:      "multiple split paths second match",
			path:      "/path/to/script.phtml",
			splitPath: []string{".php", ".phtml"},
			wantPos:   21,
		},
		// Unicode case-folding tests (security fix for GHSA-g966-83w7-6w38)
		// U+023A (Ⱥ) lowercases to U+2C65 (ⱥ), which has different UTF-8 byte length
		// Ⱥ: 2 bytes (C8 BA), ⱥ: 3 bytes (E2 B1 A5)
		{
			name:      "unicode path with case-folding length expansion",
			path:      "/ȺȺȺȺshell.php",
			splitPath: []string{".php"},
			wantPos:   18, // correct position in original string
		},
		{
			name:      "unicode path with extension after expansion chars",
			path:      "/ȺȺȺȺshell.php/path/info",
			splitPath: []string{".php"},
			wantPos:   18,
		},
		{
			name:      "unicode in filename with multiple php occurrences",
			path:      "/ȺȺȺȺshell.php.txt.php",
			splitPath: []string{".php"},
			wantPos:   26, // the first .php doesn't end a segment, the last one does
		},
		{
			name:      "unicode filename split at a segment boundary",
			path:      "/ȺȺȺȺshell.php/txt.php",
			splitPath: []string{".php"},
			wantPos:   18, // should match first .php, not be confused by byte offset shift
		},
		{
			name:      "unicode case insensitive extension",
			path:      "/ȺȺȺȺshell.PHP",
			splitPath: []string{".php"},
			wantPos:   18,
		},
		{
			name:      "unicode in middle of path",
			path:      "/path/Ⱥtest/script.php",
			splitPath: []string{".php"},
			wantPos:   23, // Ⱥ is 2 bytes, so path is 23 bytes total, .php ends at byte 23
		},
		{
			name:      "unicode only in directory not filename",
			path:      "/Ⱥ/script.php",
			splitPath: []string{".php"},
			wantPos:   14,
		},
		// Additional Unicode characters that expand when lowercased
		// U+0130 (İ - Turkish capital I with dot) lowercases to U+0069 + U+0307
		{
			name:      "turkish capital I with dot",
			path:      "/İtest.php",
			splitPath: []string{".php"},
			wantPos:   11,
		},
		// Ensure standard ASCII still works correctly
		{
			name:      "ascii only path with case variation",
			path:      "/PATH/TO/SCRIPT.PHP/INFO",
			splitPath: []string{".php"},
			wantPos:   19,
		},
		{
			name:      "path at root",
			path:      "/index.php",
			splitPath: []string{".php"},
			wantPos:   10,
		},
		// Regression tests for GHSA-xxjp-cjxr-2x6m: the split has to end the
		// path or a whole path segment, otherwise ".php" embedded in a
		// filename splits inside it and executes a script the router never
		// matched (e.g. one a deny rule or a WAF protects).
		{
			name:      "extension in middle of filename must not match",
			path:      "/test.php.bak",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "extension inside a segment is skipped for a later one",
			path:      "/uploads/a.php.txt/b.php",
			splitPath: []string{".php"},
			wantPos:   24,
		},
		{
			name:      "any byte after the extension skips that occurrence",
			path:      "/a.phpx/b.php",
			splitPath: []string{".php"},
			wantPos:   13,
		},
		{
			name:      "first extension ending a segment wins",
			path:      "/uploads/photos.php.php/avatar.jpg",
			splitPath: []string{".php"},
			wantPos:   23,
		},
		{
			name:      "a split with no boundary match falls through to the next split",
			path:      "/a.phpx/b.phtml",
			splitPath: []string{".php", ".phtml"},
			wantPos:   15,
		},
		// Regression tests for GHSA-3g8v-8r37-cgjm: an inner non-ASCII byte
		// caused the loop to break without resetting match=false, so a path
		// such as "/PoC-match-unset.¡.txt" was reported as ".php" matched.
		{
			name:      "non-ascii byte after dot must not match",
			path:      "/PoC-match-unset.¡.txt",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "non-ascii byte mid-extension must not match",
			path:      "/script.p\xc2\xa1p",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		// Regression tests for GHSA-v4h7-cj44-8fc8: search.IgnoreCase folded
		// Unicode equivalents (fullwidth, mathematical, circled letters,
		// fullwidth/small full-stop) onto ASCII ".php".
		{
			name:      "small full stop ﹒ in extension must not match",
			path:      "/shell﹒php",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "fullwidth full stop ． in extension must not match",
			path:      "/shell．php",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "fullwidth p in extension must not match",
			path:      "/shell.ｐhp",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "circled php must not match",
			path:      "/shell.ⓟⓗⓟ",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "mathematical sans-serif bold php must not match",
			path:      "/shell.\U0001D5FD\U0001D5F5\U0001D5FD",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "mathematical script php must not match",
			path:      "/shell.\U0001D4C5\U0001D4BD\U0001D4C5",
			splitPath: []string{".php"},
			wantPos:   -1,
		},
		{
			name:      "circled php with later real php still picks the real one",
			path:      "/shell.ⓟⓗⓟ.anything-after-payload.php",
			splitPath: []string{".php"},
			// "/shell." (7) + "ⓟⓗⓟ" (3*3 bytes) + ".anything-after-payload.php" (27) = 43
			wantPos: 43,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPos := splitPos(tt.path, tt.splitPath)
			assert.Equal(t, tt.wantPos, gotPos, "splitPos(%q, %v)", tt.path, tt.splitPath)

			// Verify that the split produces valid substrings
			if gotPos > 0 && gotPos <= len(tt.path) {
				scriptName := tt.path[:gotPos]
				pathInfo := tt.path[gotPos:]

				// The script name should end with one of the split extensions (case-insensitive)
				hasValidEnding := false
				for _, split := range tt.splitPath {
					if strings.HasSuffix(strings.ToLower(scriptName), split) {
						hasValidEnding = true

						break
					}
				}
				assert.True(t, hasValidEnding, "script name %q should end with one of %v", scriptName, tt.splitPath)

				// Original path should be reconstructable
				assert.Equal(t, tt.path, scriptName+pathInfo, "path should be reconstructable from split parts")
			}
		})
	}
}

// TestSplitPosUnicodeSecurityRegression specifically tests the vulnerability
// described in GHSA-g966-83w7-6w38 where Unicode case-folding caused
// incorrect SCRIPT_NAME/PATH_INFO splitting
func TestSplitPosUnicodeSecurityRegression(t *testing.T) {
	// U+023A: Ⱥ (UTF-8: C8 BA). Lowercase is ⱥ (UTF-8: E2 B1 A5), longer in bytes.
	path := "/ȺȺȺȺshell.php/txt.php"
	split := []string{".php"}

	pos := splitPos(path, split)

	// The vulnerable code would return 22 (computed on lowercased string)
	// The correct code should return 18 (position in original string)
	expectedPos := strings.Index(path, ".php") + len(".php")
	assert.Equal(t, expectedPos, pos, "split position should match first .php in original string")
	assert.Equal(t, 18, pos, "split position should be 18, not 22")

	if pos > 0 && pos <= len(path) {
		scriptName := path[:pos]
		pathInfo := path[pos:]

		assert.Equal(t, "/ȺȺȺȺshell.php", scriptName, "script name should be the path up to first .php")
		assert.Equal(t, "/txt.php", pathInfo, "path info should be the remainder after first .php")
	}
}

// TestSplitPosSecurityRegressionUnicodeBypass guards against
// GHSA-3g8v-8r37-cgjm (uninitialized match flag on inner non-ASCII byte) and
// GHSA-v4h7-cj44-8fc8 (Unicode equivalence via search.IgnoreCase letting
// non-PHP files be picked up as the script). Every payload below produced a
// false positive in the vulnerable implementation; none must match here.
func TestSplitPosSecurityRegressionUnicodeBypass(t *testing.T) {
	t.Parallel()

	split := []string{".php"}
	payloads := []string{
		"/PoC-match-unset.¡.txt",                // GHSA-3g8v: match left set after IndexString fallback returned -1
		"/shell﹒php",                            // U+FE52 small full stop
		"/shell．php",                            // U+FF0E fullwidth full stop
		"/shell.ｐhp",                            // U+FF50 fullwidth p
		"/shell.pｈp",                            // U+FF48 fullwidth h
		"/shell.phｐ",                            // U+FF50 fullwidth p (trailing)
		"/shell.\U0001D5C1\U0001D5B5\U0001D5C1", // mathematical sans-serif p/h
		"/shell.\U0001D5FD\U0001D5F5\U0001D5FD", // mathematical sans-serif bold p/h
		"/shell.\U0001D4C5\U0001D4BD\U0001D4C5", // mathematical script p/h
		"/shell.ⓟⓗⓟ",                            // circled latin small
	}

	for _, p := range payloads {
		assert.Equalf(t, -1, splitPos(p, split), "payload %q must not be detected as .php", p)
	}
}

// FuzzSplitPos guards the byte/rune-boundary arithmetic behind the Unicode
// case-folding bypasses above (GHSA-3g8v-8r37-cgjm, GHSA-v4h7-cj44-8fc8):
// splitPos must never return an out-of-bounds position, whatever bytes are
// thrown at it.
func FuzzSplitPos(f *testing.F) {
	f.Add("/path/to/script.php", ".php")
	f.Add("/path/to/script.php/some/path", ".php")
	f.Add("/ȺȺȺȺshell.php.txt.php", ".php")
	f.Add("/shell﹒php", ".php")
	f.Add("/uploads/a.php.txt/b.php", ".php")
	f.Add("", "")

	f.Fuzz(func(t *testing.T, path, splitMarker string) {
		pos := splitPos(path, []string{splitMarker})
		if pos < -1 || pos > len(path) {
			t.Fatalf("splitPos(%q, %q) returned out-of-bounds position %d for a %d-byte path", path, splitMarker, pos, len(path))
		}

		// GHSA-xxjp-cjxr-2x6m: a split inside a filename executes a script the
		// router never matched, so any position returned must end the path or
		// a whole path segment.
		if pos > 0 && pos != len(path) && path[pos] != '/' {
			t.Fatalf("splitPos(%q, %q) returned %d, which splits inside the %q segment", path, splitMarker, pos, path)
		}
	})
}

// FuzzSanitizedPathJoin checks that the request path can never escape root,
// however it's mangled.
func FuzzSanitizedPathJoin(f *testing.F) {
	f.Add("/var/www/html", "/index.php")
	f.Add("/var/www/html", "../../etc/passwd")
	f.Add("/var/www/html", "..\\..\\windows\\win.ini")
	f.Add("", "/../../../etc/passwd")
	f.Add("/var/www/html", "")

	f.Fuzz(func(t *testing.T, root, reqPath string) {
		result := sanitizedPathJoin(root, reqPath)

		cleanRoot := root
		if cleanRoot == "" {
			cleanRoot = "."
		}
		rel, err := filepath.Rel(cleanRoot, result)
		if err != nil {
			// Different volumes on Windows and the like: not a traversal, just
			// an unrelated path, but it must still not happen for a plain root.
			return
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("sanitizedPathJoin(%q, %q) = %q escapes root", root, reqPath, result)
		}
	})
}

// FuzzSplitRemoteAddr guards against panics: it's called from a cgo
// callback, so a panic here would crash the process.
func FuzzSplitRemoteAddr(f *testing.F) {
	f.Add("1.2.3.4:5")
	f.Add("[::1]:443")
	f.Add("[fe80::1%eth0]:443")
	f.Add("[")
	f.Add("[:9000")
	f.Add("")

	f.Fuzz(func(t *testing.T, remoteAddr string) {
		splitRemoteAddr(remoteAddr)
	})
}

func TestAssignedWorkerScriptPath(t *testing.T) {
	t.Parallel()
	sep := string(filepath.Separator)
	root := filepath.Join(sep, "var", "www")
	cases := []struct{ name, root, file string }{
		{"inside", root, root + sep + "index.php"},
		{"neighbor", root, root + "-other" + sep + "index.php"},
		{"exact", root, root},
		{"empty filename", root, ""},
		{"empty root", "", sep + "index.php"},
		{"empty paths", "", ""},
		{"trailing separator", root + sep, root + sep + sep + "index.php"},
		{"missing second separator", root + sep, root + sep + "index.php"},
		{"filesystem root", sep, sep + sep + "index.php"},
		{"unicode", root + sep + "приложение", root + sep + "приложение" + sep + "index.php"},
		{"binary", root + "\x00\xff", root + "\x00\xff" + sep + "index.php"},
		{"long root", strings.Repeat(root, 16), strings.Repeat(root, 16) + sep + "index.php"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			fc := frankenPHPContext{
				documentRoot: tt.root,
				request:      &http.Request{URL: &url.URL{Path: "/index.php/info"}},
				worker:       &worker{fileName: tt.file},
			}
			assert.NoError(t, splitCgiPath(&fc))
			assert.Equal(t, tt.file, fc.scriptFilename)
			if strings.HasPrefix(tt.file, tt.root+sep) {
				assert.Equal(t, filepath.ToSlash(strings.TrimPrefix(tt.file, tt.root)), fc.scriptName)
				assert.Equal(t, "/index.php", fc.docURI)
				assert.Equal(t, "/info", fc.pathInfo)
			} else {
				assert.Empty(t, fc.scriptName)
				assert.Empty(t, fc.docURI)
				assert.Empty(t, fc.pathInfo)
			}
		})
	}
}

func TestSplitRawHeader(t *testing.T) {
	for _, tc := range []struct {
		raw, key, value string
	}{
		{"Content-Type: application/json", "Content-Type", "application/json"},
		{"X-Request-Id: abc:def", "X-Request-Id", "abc:def"},
		{"Access-Control-Allow-Credentials: true", "Access-Control-Allow-Credentials", "true"},
		{"X-Test:   value", "X-Test", "value"},
		{"X-Test:\tvalue", "X-Test", "\tvalue"},
		{"X-Test:", "X-Test", ""},
		{"X-Test:   ", "X-Test", ""},
		{"X-Test: a\x00b", "X-Test", "a\x00b"},
		{": value", "", "value"},
		{"missing separator", "", ""},
		{"", "", ""},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			key, value := splitRawHeader(toUnsafeChar(tc.raw), len(tc.raw))
			assert.Equal(t, tc.key, key)
			assert.Equal(t, tc.value, value)
		})
	}
}

func TestSplitRawHeaderCanonical(t *testing.T) {
	for _, tc := range []struct {
		raw       string
		wantKey   string
		wantVal   string
		canonical bool
	}{
		{"Content-Type: application/json", "Content-Type", "application/json", true},
		{"content-type: application/json; charset=utf-8", "Content-Type", "application/json; charset=utf-8", true},
		{"ETag: \"abc\"", "Etag", "\"abc\"", true},
		{"WWW-Authenticate: Bearer", "Www-Authenticate", "Bearer", true},
		{"x-request-id: req-1", "X-Request-Id", "req-1", true},
		{"X-Powered-By: " + phpPoweredByValue, "X-Powered-By", phpPoweredByValue, true},
		{"X-Custom-Header: val", "X-Custom-Header", "val", false},
		{": value", "", "", false},
		{"missing separator", "", "", false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			key, val, canonical := splitRawHeaderCanonical(toUnsafeChar(tc.raw), len(tc.raw))
			assert.Equal(t, tc.wantKey, key)
			assert.Equal(t, tc.wantVal, val)
			assert.Equal(t, tc.canonical, canonical)
			if canonical {
				assert.Equal(t, http.CanonicalHeaderKey(key), key)
			}
		})
	}
}

func FuzzSplitRawHeader(f *testing.F) {
	for _, raw := range []string{"", "X-Test: value", "X-Test:\tvalue", "X-Test: a\x00b", "missing separator", ": value"} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		wantKey, wantValue, found := strings.Cut(raw, ":")
		if !found {
			wantKey, wantValue = "", ""
		} else {
			wantValue = strings.TrimLeft(wantValue, " ")
		}
		key, value := splitRawHeader(toUnsafeChar(raw), len(raw))
		if key != wantKey || value != wantValue {
			t.Fatalf("splitRawHeader(%q) = (%q, %q), want (%q, %q)", raw, key, value, wantKey, wantValue)
		}
	})
}

func BenchmarkInvalidWindowsScriptPath(b *testing.B) {
	for _, p := range []string{"/index.php", "/very/long/path/to/some/deeply/nested/application/entrypoint/index.php", "/ünïcode/日本/パス/index.php"} {
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				invalidWindowsScriptPath(p)
			}
		})
	}
}
