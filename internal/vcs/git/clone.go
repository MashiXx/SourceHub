package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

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

// Test hooks for cleanup.
var (
	cloneRemoveEntry = os.Remove
	cloneRemoveTree  = os.RemoveAll
	retryDelay       = 150 * time.Millisecond
)

// Clone clones src into dir (absolute or relative; must not exist or be an
// empty directory), reporting git's progress lines. recursive adds
// --recurse-submodules.
//
// The target is claimed before git runs: a missing dir is created with
// os.Mkdir (atomic, fails if something appeared meanwhile), an existing one
// must be empty. A non-empty dir is refused and never touched.
//
// On failure or cancel only what git wrote is removed (see cleanupClone):
// .git, the files of HEAD's tree and git-initialised submodules, then the dir
// itself if Clone created it and it is empty. Files anyone else added are
// never deleted. If something git wrote cannot be removed (e.g. a Windows
// handle still open) the error is clone_cleanup_failed carrying the path.
func Clone(ctx context.Context, r execx.Runner, src, dir string, recursive bool, progress func(string)) error {
	if err := ValidateCloneSource(src); err != nil {
		return apperr.New("invalid_clone_url", "url", redactURL(src))
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	created := false
	switch err := os.Mkdir(abs, 0o755); {
	case err == nil:
		created = true
	case errors.Is(err, fs.ErrExist):
		if fi, serr := os.Stat(abs); serr != nil || !fi.IsDir() || !dirEmpty(abs) {
			return apperr.New("dir_not_empty", "dir", abs)
		}
	default:
		return err
	}
	args := withBase(append(protocolArgs(true), "clone", "--progress"))
	if recursive {
		args = append(args, "--recurse-submodules")
	}
	args = append(args, "--", strings.TrimSpace(src), abs)
	r = withProtocolEnv(r)
	err = cloneStream(ctx, r, "", progress, args...)
	if err == nil {
		return nil
	}
	if left := cleanupClone(r, abs, created); left != "" {
		return apperr.Wrap("clone_cleanup_failed", err, "path", left)
	}
	var ce *execx.CmdError
	if errors.As(err, &ce) && ctx.Err() == nil && isAuthFailure(ce.Stderr) {
		return apperr.Wrap("git_auth_failed", err, "url", redactURL(src))
	}
	return err
}

// cleanupClone removes what a failed clone wrote into abs, never anything
// else, and returns the path of something it could not remove ("" if clean).
// Because abs was empty when git started, `.git` and the files of HEAD's
// tree can only come from git.
func cleanupClone(r execx.Runner, abs string, created bool) (left string) {
	note := func(p string, err error) {
		if err != nil && left == "" {
			left = p
		}
	}
	if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		out, lerr := r.Run(ctx, abs, "ls-tree", "-r", "-z", "HEAD")
		cancel()
		if lerr == nil {
			var dirs []string
			for _, rec := range strings.Split(string(out), "\x00") {
				tab := strings.IndexByte(rec, '\t')
				if tab < 0 {
					continue
				}
				p := filepath.Join(abs, filepath.FromSlash(rec[tab+1:]))
				if rel, rerr := filepath.Rel(abs, p); rerr != nil || rel == "." || strings.HasPrefix(rel, "..") {
					continue
				}
				if strings.HasPrefix(rec, "160000") { // submodule: remove only if git initialised it
					if _, gerr := os.Lstat(filepath.Join(p, ".git")); gerr == nil {
						note(p, retry(func() error { return cloneRemoveTree(p) }))
					} else {
						dirs = append(dirs, p)
					}
					continue
				}
				if err := retry(func() error { return gone(cloneRemoveEntry(p)) }); err != nil {
					note(p, err)
				}
				for d := filepath.Dir(p); d != abs && strings.HasPrefix(d, abs); d = filepath.Dir(d) {
					dirs = append(dirs, d)
				}
			}
			// Deepest first; os.Remove only removes empty directories.
			sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
			for _, d := range dirs {
				_ = cloneRemoveEntry(d)
			}
		}
		g := filepath.Join(abs, ".git")
		note(g, retry(func() error { return cloneRemoveTree(g) }))
	}
	if created && left == "" {
		if err := retry(func() error { return gone(cloneRemoveEntry(abs)) }); err != nil && dirEmpty(abs) {
			note(abs, err) // empty but cannot be removed; a dir with foreign files stays silently
		}
	}
	return left
}

func gone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// retry runs fn up to 5 times: a killed git may hold handles for a moment.
func retry(fn func() error) (err error) {
	for i := 0; i < 5; i++ {
		if err = fn(); err == nil {
			return nil
		}
		time.Sleep(retryDelay)
	}
	return err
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

// redactURL drops user:password@ from a URL before it is shown. The userinfo
// ends at the last '@' of the authority (up to the first '/'), so passwords
// containing '@' are removed whole.
func redactURL(u string) string {
	i := strings.Index(u, "://")
	if i < 0 {
		return u
	}
	rest := u[i+3:]
	auth := rest
	if sl := strings.IndexAny(rest, "/?#"); sl >= 0 {
		auth = rest[:sl]
	}
	if at := strings.LastIndex(auth, "@"); at >= 0 {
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

var urlUserinfoRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/?#@'"]*@`)

// redactText removes user:password@ from every URL inside free text such as
// git's stderr.
func redactText(s string) string {
	return urlUserinfoRe.ReplaceAllString(s, "$1")
}

// redactedErr carries a git failure whose text is safe to show: the cause is
// kept for errors.Is/As but Error() has credentials in URLs removed.
type redactedErr struct {
	cause error
	msg   string
}

func (e *redactedErr) Error() string { return e.msg }
func (e *redactedErr) Unwrap() error { return e.cause }

// redactErr returns err unchanged when its text holds no URL credentials.
func redactErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if red := redactText(msg); red != msg {
		return &redactedErr{cause: err, msg: red}
	}
	return err
}
