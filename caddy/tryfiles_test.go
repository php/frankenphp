package caddy

import (
	"net/http/httptest"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/stretchr/testify/assert"
)

func TestPickedDirIndex(t *testing.T) {
	for name, tc := range map[string]struct {
		index, path, relative, remainder string
		want                             bool
	}{
		"directory":             {"index.php", "/dir", "/dir/index.php", "", true},
		"root dot":              {"index.php", "/dir", "dir/index.php", "", true},
		"nested":                {"index.php", "/a/b", "/a/b/index.php", "", true},
		"line feed":             {"index.php", "/dir\nname", "/dir\nname/index.php", "", true},
		"unclean path":          {"index.php", "//example.com/../dir", "/dir/index.php", "", true},
		"dot slash index":       {"./index.php", "/dir", "/dir/index.php", "", true},
		"absolute index":        {"/index.php", "/dir", "/dir/index.php", "", true},
		"percent index":         {"f%20.php", "/dir", "/dir/f%20.php", "", true},
		"trailing slash":        {"index.php", "/dir/", "/dir/index.php", "", false},
		"direct index request":  {"index.php", "/dir/index.php", "/dir/index.php", "", false},
		"direct percent index":  {"f%20.php", "/dir/f%20.php", "/dir/f%20.php", "", false},
		"path info":             {"index.php", "/dir/index.php/info", "/dir/index.php", "/info", false},
		"front controller":      {"index.php", "/some-path", "/index.php", "", false},
		"front controller root": {"index.php", "/some-path", "index.php", "", false},
		"static file":           {"index.php", "/robots.txt", "/robots.txt", "", false},
		"placeholder index":     {"{http.vars.idx}", "/dir", "/dir/custom.php", "", true},
		"dot segment to root":   {"index.php", "/foo/..", "/index.php", "", false},
		"dot":                   {"index.php", "/.", "/index.php", "", false},
		"dot segment to dir":    {"index.php", "/dir/sub/..", "/dir/index.php", "", true},
		"backslash segment":     {"index.php", "/\n\t\r\\example.com/../dir", "/dir/index.php", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			repl := caddy.NewEmptyReplacer()
			repl.Set("http.matchers.file.relative", tc.relative)
			repl.Set("http.matchers.file.remainder", tc.remainder)
			repl.Set("http.vars.idx", "custom.php")

			r := httptest.NewRequest("GET", "http://example.com/", nil)
			r.URL.Path = tc.path

			assert.Equal(t, tc.want, pickedDirIndex(r, repl, tc.index))
		})
	}

	t.Run("no file match", func(t *testing.T) {
		r := httptest.NewRequest("GET", "http://example.com/dir", nil)

		assert.False(t, pickedDirIndex(r, caddy.NewEmptyReplacer(), "index.php"))
	})
}

func BenchmarkPickedDirIndex(b *testing.B) {
	repl := caddy.NewEmptyReplacer()
	repl.Set("http.matchers.file.relative", "/index.php")
	repl.Set("http.matchers.file.remainder", "")
	r := httptest.NewRequest("GET", "http://example.com/some/path", nil)
	b.ReportAllocs()

	for b.Loop() {
		pickedDirIndex(r, repl, "index.php")
	}
}
