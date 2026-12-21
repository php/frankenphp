package fastabs

import (
	"path/filepath"
	"testing"
)

func TestHasDotSegment(t *testing.T) {
	for path, want := range map[string]bool{
		"a":       false,
		"a..b":    false,
		".hidden": false,
		"":        false,
		"a/b":     false,
		".":       true,
		"..":      true,
		"../a":    true,
		"a/..":    true,
		"a/./b":   true,
		"/../etc": true,
	} {
		if got := HasDotSegment(filepath.FromSlash(path)); got != want {
			t.Errorf("HasDotSegment(%q) = %t, want %t", path, got, want)
		}
	}
}

func TestClimbsAfterStart(t *testing.T) {
	for path, want := range map[string]bool{
		"/srv/tenants/a":           false,
		"/srv/tenants/":            false,
		"/srv/tenants/.":           false,
		"/srv/app/public/./a":      false,
		"/srv/tenants/a..b":        false,
		"../testdata":              false,
		"../../apps/a":             false,
		"./public":                 false,
		"/../etc":                  false,
		"/srv/tenants/..":          true,
		"/srv/tenants/../private":  true,
		"/srv/tenant-x/../public":  true,
		"/srv/tenants//../private": true,
		"../testdata/../private":   true,
		"./..":                     true,
		"./../private":             true,
	} {
		if got := ClimbsAfterStart(filepath.FromSlash(path)); got != want {
			t.Errorf("ClimbsAfterStart(%q) = %t, want %t", path, got, want)
		}
	}
}

func BenchmarkClimbsAfterStart(b *testing.B) {
	for b.Loop() {
		ClimbsAfterStart("/srv/tenants/a/public")
	}
}

func BenchmarkHasDotSegment(b *testing.B) {
	for b.Loop() {
		HasDotSegment("tenant-a")
	}
}
