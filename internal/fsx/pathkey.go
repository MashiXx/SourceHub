package fsx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// CaseInsensitive reports whether the volume holding p compares file names
// case-insensitively. Windows is always case-insensitive; elsewhere it is
// probed (see probeCaseInsensitive). A variable so tests can simulate a
// case-sensitive or -insensitive volume on any OS.
var CaseInsensitive = probeCaseInsensitive

func probeCaseInsensitive(p string) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	// Nearest existing ancestor, then look for a name with letters to case-swap.
	cur := filepath.Clean(p)
	for {
		fi, err := os.Lstat(cur)
		if err == nil {
			if name := filepath.Base(cur); name != "" && name != "." && !os.IsPathSeparator(name[0]) {
				if sw := swapCase(name); sw != name {
					other, err := os.Lstat(filepath.Join(filepath.Dir(cur), sw))
					return err == nil && os.SameFile(fi, other)
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			// Nothing probeable: macOS volumes default to case-insensitive, Linux to sensitive.
			return runtime.GOOS == "darwin"
		}
		cur = parent
	}
}

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}

// PathKey is the canonical identity of a path: cleaned, and lower-cased only
// when its volume is case-insensitive (so /r/Foo and /r/foo are two
// repositories on a case-sensitive volume, one on a case-insensitive one).
func PathKey(p string) string {
	p = filepath.Clean(p)
	if CaseInsensitive(p) {
		return strings.ToLower(p)
	}
	return p
}

// SamePath reports whether a and b name the same path under PathKey.
func SamePath(a, b string) bool { return PathKey(a) == PathKey(b) }
