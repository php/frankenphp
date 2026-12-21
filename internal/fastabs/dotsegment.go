package fastabs

import (
	"os"
	"path/filepath"
	"strings"
)

// HasDotSegment reports whether a segment of path resolves to "." or "..".
func HasDotSegment(path string) bool {
	start := 0
	for i := 0; i <= len(path); i++ {
		if i < len(path) && !os.IsPathSeparator(path[i]) {
			continue
		}

		if isDot(path[start:i]) {
			return true
		}
		start = i + 1
	}

	return false
}

// ClimbsAfterStart reports whether a ".." segment follows anything other than leading ".." segments.
// A leading run is allowed because nothing fixed sits above it.
func ClimbsAfterStart(path string) bool {
	leading := true
	start := 0
	for i := 0; i <= len(path); i++ {
		if i < len(path) && !os.IsPathSeparator(path[i]) {
			continue
		}

		segment := path[start:i]
		start = i + 1

		switch {
		case isDotDot(segment):
			if !leading {
				return true
			}
		case segment != "" || i > 0:
			leading = false
		}
	}

	return false
}

func isDot(segment string) bool {
	if filepath.Separator == '\\' {
		// Windows drops trailing dots and spaces, so "..." and ". " are dot segments too
		return strings.HasPrefix(segment, ".") && strings.Trim(segment, ". ") == ""
	}

	return segment == "." || segment == ".."
}

func isDotDot(segment string) bool {
	if filepath.Separator == '\\' {
		return strings.HasPrefix(segment, "..") && strings.Trim(segment, ". ") == ""
	}

	return segment == ".."
}
