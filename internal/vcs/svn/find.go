package svn

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"sourcehub/internal/apperr"
)

// Minimum supported svn version (1.8: wc format, --xml details, moved-from/to).
const minMajor, minMinor = 1, 8

var lookPath = exec.LookPath

// versionOf is replaceable in tests; it goes through execx.Runner so no
// console window flashes.
var versionOf = func(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := NewRunner(path).Run(ctx, "", "--version", "--quiet")
	return string(out), err
}

// FindSVN locates svn on PATH and checks it is ≥ 1.8. (A bundled portable svn
// can be tried by the caller when this returns ErrSVNNotFound.)
func FindSVN() (path, version string, err error) {
	path, err = lookPath("svn")
	if err != nil {
		return "", "", ErrSVNNotFound
	}
	out, err := versionOf(path)
	if err != nil {
		return path, "", apperr.Wrap(ErrSVNNotFound.Code, err)
	}
	version = strings.TrimSpace(out)
	major, minor, ok := parseVersion(version)
	if !ok {
		return path, version, apperr.New(ErrSVNVersionUnknown.Code, "output", version)
	}
	if major < minMajor || (major == minMajor && minor < minMinor) {
		return path, version, apperr.New(ErrSVNTooOld.Code, "version", version,
			"required", fmt.Sprintf("%d.%d", minMajor, minMinor))
	}
	return path, version, nil
}
