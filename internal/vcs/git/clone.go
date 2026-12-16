package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

// scpLike matches git's scp-style address: [user@]host:path (host has no slash,
// and a single letter before ":" is a Windows drive, not a host).
var scpLike = regexp.MustCompile(`^([A-Za-z0-9._-]+@)?[A-Za-z0-9._-]{2,}:[^/\\:][^:]*$|^[A-Za-z0-9._-]+@[A-Za-z0-9._-]+:.+$`)

// ValidateCloneSource accepts https://, http://, ssh://, git://, file://,
// scp-style git@host:path and local paths. Anything starting with "-" (an
// option for git) and transport helpers like "ext::" are refused.
func ValidateCloneSource(src string) error {
	s := strings.TrimSpace(src)
	bad := apperr.New("invalid_clone_url", "url", src)
	if s == "" || strings.HasPrefix(s, "-") || strings.Contains(s, "::") {
		return bad
	}
	if i := strings.Index(s, "://"); i > 0 {
		switch strings.ToLower(s[:i]) {
		case "https", "http", "ssh", "git", "file":
			return nil
		}
		return bad
	}
	if len(s) >= 2 && s[1] == ':' { // C:\path
		return nil
	}
	if scpLike.MatchString(s) {
		return nil
	}
	if strings.ContainsAny(s, " \t\r\n") && !strings.ContainsAny(s, `/\`) {
		return bad
	}
	// Local path (absolute or relative).
	return nil
}

// CloneFolderName derives the default folder name from a clone source: the last
// path segment without ".git" and trailing slashes. "" when there is none.
func CloneFolderName(src string) string {
	s := strings.TrimSpace(src)
	s = strings.TrimRight(s, `/\`)
	if i := strings.IndexAny(s, "?#"); i >= 0 && strings.Contains(s, "://") {
		s = s[:i]
	}
	if i := strings.LastIndexAny(s, `/\:`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(s, ".git")
	return strings.TrimSpace(s)
}

// cloneStream runs git for Clone; replaced in tests.
var cloneStream = func(ctx context.Context, r execx.Runner, dir string, progress func(string), args ...string) error {
	return r.Stream(ctx, dir, progress, args...)
}

// Clone clones src into dir (absolute or relative; must not exist or be an
// empty directory), reporting git's progress lines. recursive adds
// --recurse-submodules. On failure or cancel the clone's leftovers are
// removed: a directory Clone created is deleted; a pre-existing empty
// directory stays (emptied again). A non-empty directory is refused before
// anything happens and never touched.
func Clone(ctx context.Context, r execx.Runner, src, dir string, recursive bool, progress func(string)) error {
	if err := ValidateCloneSource(src); err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	existed := false
	if fi, err := os.Stat(abs); err == nil {
		if !fi.IsDir() || !dirEmpty(abs) {
			return apperr.New("dir_not_empty", "dir", abs)
		}
		existed = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	args := withBase([]string{"clone", "--progress"})
	if recursive {
		args = append(args, "--recurse-submodules")
	}
	args = append(args, "--", strings.TrimSpace(src), abs)
	err = cloneStream(ctx, r, "", progress, args...)
	if err == nil {
		return nil
	}
	// git removes what it created on its own failures but cannot when killed.
	if existed {
		removeContents(abs)
	} else {
		_ = os.RemoveAll(abs)
	}
	var ce *execx.CmdError
	if errors.As(err, &ce) && ctx.Err() == nil && isAuthFailure(ce.Stderr) {
		return apperr.Wrap("git_auth_failed", err, "url", redactURL(src))
	}
	return err
}

func removeContents(dir string) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range es {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

func dirEmpty(dir string) bool {
	es, err := os.ReadDir(dir)
	return err == nil && len(es) == 0
}

var authMarkers = []string{
	"authentication failed",
	"could not read username",
	"could not read password",
	"terminal prompts disabled",
	"permission denied (publickey",
	"invalid username or password",
	"returned error: 401",
	"returned error: 403",
	"http basic: access denied",
}

// isAuthFailure reports whether git's stderr says credentials were missing or refused.
func isAuthFailure(stderr string) bool {
	l := strings.ToLower(stderr)
	for _, m := range authMarkers {
		if strings.Contains(l, m) {
			return true
		}
	}
	return false
}

// redactURL drops user:password@ from an http(s) URL before it is shown.
func redactURL(u string) string {
	i := strings.Index(u, "://")
	if i < 0 {
		return u
	}
	rest := u[i+3:]
	if at := strings.Index(rest, "@"); at >= 0 && !strings.Contains(rest[:at], "/") {
		return u[:i+3] + rest[at+1:]
	}
	return u
}

// Init runs `git init` in dir (created when missing); git applies the user's
// init.defaultBranch. A dir that already is a repository root (has .git) is
// refused with already_repo; a dir merely inside another repository is
// allowed (nested repositories are legal in git).
func Init(ctx context.Context, r execx.Runner, dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(abs, ".git")); err == nil {
		return apperr.New("already_repo", "dir", abs)
	}
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
		return apperr.New("dir_not_empty", "dir", abs)
	}
	_, err = r.Run(ctx, "", withBase([]string{"init", "-q", "--", abs})...)
	return err
}
