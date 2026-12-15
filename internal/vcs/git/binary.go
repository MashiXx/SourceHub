package git

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"sourcehub/internal/execx"

	"sourcehub/internal/apperr"
)

var (
	ErrGitNotFound = apperr.New("git_not_found")
	ErrGitTooOld   = apperr.New("git_too_old")
)

// versionOf is replaceable in tests. It goes through execx.Runner so the
// console window stays hidden (CREATE_NO_WINDOW) like every other git call.
var versionOf = func(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := execx.Runner{Bin: path}.Run(ctx, "", "--version")
	return string(out), err
}

var lookPath = exec.LookPath

// FindGit locates git on PATH and checks it is ≥ 2.30.
func FindGit() (path string, version string, err error) {
	path, err = lookPath("git")
	if err != nil {
		return "", "", ErrGitNotFound
	}
	out, err := versionOf(path)
	if err != nil {
		return path, "", apperr.Wrap("git_not_found", err)
	}
	major, minor, ok := parseGitVersion(out)
	if !ok {
		return path, strings.TrimSpace(out), apperr.New("git_version_unreadable", "output", strings.TrimSpace(out))
	}
	version = fmt.Sprintf("%d.%d", major, minor)
	if m := verRe.FindStringSubmatch(out); m != nil {
		version = m[0][len("git version "):]
	}
	if major < 2 || (major == 2 && minor < 30) {
		return path, version, apperr.New("git_too_old", "version", version)
	}
	return path, version, nil
}

var verRe = regexp.MustCompile(`git version (\d+)\.(\d+)[^\s]*`)

func parseGitVersion(s string) (major, minor int, ok bool) {
	m := verRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, true
}
