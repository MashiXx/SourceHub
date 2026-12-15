package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"sourcehub/internal/execx"
)

var (
	ErrGitNotFound = errors.New("không tìm thấy git. Hãy cài Git ≥ 2.30 từ https://git-scm.com/download/win")
	ErrGitTooOld   = errors.New("phiên bản git quá cũ (cần ≥ 2.30). Hãy cập nhật từ https://git-scm.com/download/win")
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
		return path, "", fmt.Errorf("%w: %v", ErrGitNotFound, err)
	}
	major, minor, ok := parseGitVersion(out)
	if !ok {
		return path, strings.TrimSpace(out), fmt.Errorf("không đọc được phiên bản git: %q", strings.TrimSpace(out))
	}
	version = fmt.Sprintf("%d.%d", major, minor)
	if m := verRe.FindStringSubmatch(out); m != nil {
		version = m[0][len("git version "):]
	}
	if major < 2 || (major == 2 && minor < 30) {
		return path, version, ErrGitTooOld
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
