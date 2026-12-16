package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
)

// seededSource returns a repo with one commit (to clone from).
func seededSource(t *testing.T) string {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "hello\n")
	run("add", "-A")
	run("commit", "-q", "-m", "first")
	return dir
}

func TestCloneLocalRepo(t *testing.T) {
	src := seededSource(t)
	dst := filepath.Join(t.TempDir(), "out")
	var lines []string
	err := Clone(context.Background(), NewRunner("git"), "file:///"+filepath.ToSlash(strings.TrimPrefix(src, "/")), dst, false, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "a.txt")); err != nil || string(b) != "hello\n" {
		t.Fatalf("a.txt = %q, %v", b, err)
	}
	if len(lines) == 0 {
		t.Error("no progress lines")
	}
	// A plain local path works too.
	dst2 := filepath.Join(t.TempDir(), "out2")
	if err := Clone(context.Background(), NewRunner("git"), src, dst2, false, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCloneIntoEmptyExistingDir(t *testing.T) {
	src := seededSource(t)
	dst := t.TempDir() // exists, empty
	if err := Clone(context.Background(), NewRunner("git"), src, dst, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); err != nil {
		t.Fatal(err)
	}
}

func TestCloneRecursiveSubmodules(t *testing.T) {
	sub := seededSource(t)
	src, run := newTestRepo(t)
	run("-c", "protocol.file.allow=always", "submodule", "add", "-q", filepath.ToSlash(sub), "lib")
	run("commit", "-q", "-m", "add sub")
	runner := NewRunner("git")
	fileProtocolOverride = "always" // fixture only: let the clone fetch the local file:// submodule
	t.Cleanup(func() { fileProtocolOverride = "" })
	dst := filepath.Join(t.TempDir(), "rec")
	if err := Clone(context.Background(), runner, src, dst, true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "lib", "a.txt")); err != nil {
		t.Fatalf("submodule not checked out: %v", err)
	}
	plain := filepath.Join(t.TempDir(), "plain")
	if err := Clone(context.Background(), runner, src, plain, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(plain, "lib", "a.txt")); err == nil {
		t.Fatal("non-recursive clone checked out the submodule")
	}
}

func TestCloneIntoNonEmptyDirRejected(t *testing.T) {
	src := seededSource(t)
	dst := t.TempDir()
	keep := filepath.Join(dst, "mine.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Clone(context.Background(), NewRunner("git"), src, dst, false, nil)
	if apperr.Code(err) != "dir_not_empty" {
		t.Fatalf("err = %v, want dir_not_empty", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("user file was touched")
	}
}

func TestCloneRejectsBadSources(t *testing.T) {
	for _, u := range []string{"", "  ", "-u", "--upload-pack=evil", "ext::sh -c evil"} {
		err := Clone(context.Background(), NewRunner("git"), u, filepath.Join(t.TempDir(), "x"), false, nil)
		if apperr.Code(err) != "invalid_clone_url" {
			t.Errorf("%q: err = %v, want invalid_clone_url", u, err)
		}
	}
}

func TestValidateCloneSource(t *testing.T) {
	ok := []string{"https://github.com/a/b.git", "http://h/x", "ssh://git@h/x.git", "git@github.com:a/b.git", "file:///tmp/x", "/tmp/x", `C:\work\x`, "../x", "./x"}
	for _, u := range ok {
		if err := ValidateCloneSource(u); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	for _, u := range []string{"-x", "ftp://h/x", "ext::x", "fd::3"} {
		if ValidateCloneSource(u) == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if ValidateCloneSource("a b c d") == nil {
		t.Error("bare words accepted")
	}
}

func TestCloneFolderName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/a/b.git":     "b",
		"https://github.com/a/b/":        "b",
		"git@github.com:a/some-repo.git": "some-repo",
		"ssh://git@h:22/x/y.git/":        "y",
		`C:\work\proj`:                   "proj",
		"/tmp/x/":                        "x",
		"file:///tmp/q.git":              "q",
		"":                               "",
	} {
		if got := CloneFolderName(in); got != want {
			t.Errorf("CloneFolderName(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeStream replaces git's clone with one that really clones (so .git, HEAD
// and the checkout exist in the destination), calls onWritten, and then waits
// to be canceled, like a long download killed half way. It returns a channel
// closed once the destination is written.
func fakeStream(t *testing.T, onWritten func(dst string)) <-chan struct{} {
	t.Helper()
	old := cloneStream
	started := make(chan struct{})
	cloneStream = func(ctx context.Context, r execx.Runner, dir string, p func(string), args ...string) error {
		dst := args[len(args)-1]
		if err := old(context.Background(), r, dir, p, args...); err != nil {
			return err
		}
		if onWritten != nil {
			onWritten(dst)
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	t.Cleanup(func() { cloneStream = old })
	return started
}

// cancelAfter cancels once the fake clone has written the destination.
func cancelAfter(started <-chan struct{}) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()
	return ctx
}

func TestCloneCancelRemovesPartialDir(t *testing.T) {
	started := fakeStream(t, func(dst string) {
		if _, err := os.Stat(filepath.Join(dst, "a.txt")); err != nil {
			t.Errorf("fake clone wrote nothing: %v", err)
		}
	})
	dst := filepath.Join(t.TempDir(), "newdir")
	err := Clone(cancelAfter(started), NewRunner("git"), seededSource(t), dst, false, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial dir still exists: %v", err)
	}
}

func TestCloneCancelKeepsPreexistingEmptyDir(t *testing.T) {
	started := fakeStream(t, nil)
	dst := t.TempDir() // user picked an existing empty folder
	if err := Clone(cancelAfter(started), NewRunner("git"), seededSource(t), dst, false, nil); err == nil {
		t.Fatal("want error")
	}
	fi, err := os.Stat(dst)
	if err != nil || !fi.IsDir() {
		t.Fatalf("folder was removed: %v", err)
	}
	if es, _ := os.ReadDir(dst); len(es) != 0 {
		t.Fatalf("clone leftovers remain: %v", es)
	}
}

// A file another program adds while git runs is never deleted, whether the
// dir was created by Clone or picked by the user.
func TestCloneCancelNeverDeletesForeignFiles(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprint("existing=", existing), func(t *testing.T) {
			var foreign string
			started := fakeStream(t, func(dst string) {
				foreign = filepath.Join(dst, "foreign.txt")
				if err := os.WriteFile(foreign, []byte("mine"), 0o644); err != nil {
					t.Error(err)
				}
				if err := os.MkdirAll(filepath.Join(dst, "sub"), 0o755); err == nil {
					_ = os.WriteFile(filepath.Join(dst, "sub", "mine.txt"), []byte("x"), 0o644)
				}
			})
			dst := t.TempDir()
			if !existing {
				dst = filepath.Join(dst, "new")
			}
			err := Clone(cancelAfter(started), NewRunner("git"), seededSource(t), dst, false, nil)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("existing=%v err = %v", existing, err)
			}
			if b, err := os.ReadFile(foreign); err != nil || string(b) != "mine" {
				t.Fatalf("existing=%v: foreign file lost: %v", existing, err)
			}
			if _, err := os.Stat(filepath.Join(dst, "sub", "mine.txt")); err != nil {
				t.Fatalf("existing=%v: foreign file in subdir lost", existing)
			}
			if _, err := os.Stat(filepath.Join(dst, ".git")); err == nil {
				t.Fatalf("existing=%v: .git not cleaned", existing)
			}
			if _, err := os.Stat(filepath.Join(dst, "a.txt")); err == nil {
				t.Fatalf("existing=%v: cloned file not cleaned", existing)
			}
		})
	}
}

func TestCloneCleanupFailureIsReported(t *testing.T) {
	oldRm, oldDelay := cloneRemoveEntry, retryDelay
	retryDelay = 0
	cloneRemoveEntry = func(p string) error {
		if filepath.Base(p) == "a.txt" {
			return errors.New("file in use")
		}
		return os.Remove(p)
	}
	t.Cleanup(func() { cloneRemoveEntry, retryDelay = oldRm, oldDelay })
	started := fakeStream(t, nil)
	dst := filepath.Join(t.TempDir(), "locked")
	err := Clone(cancelAfter(started), NewRunner("git"), seededSource(t), dst, false, nil)
	if apperr.Code(err) != "clone_cleanup_failed" {
		t.Fatalf("err = %v, want clone_cleanup_failed", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel cause lost: %v", err)
	}
	if !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("leftover path missing: %v", err)
	}
}

func TestRedactURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://user:p@ss@host/x.git": "https://host/x.git",
		"https://user:pw@host/x.git":   "https://host/x.git",
		"https://host/a@b/x.git":       "https://host/a@b/x.git",
		"git@github.com:a/b.git":       "git@github.com:a/b.git",
	} {
		if got := redactURL(in); got != want {
			t.Errorf("redactURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInvalidCloneURLIsRedacted(t *testing.T) {
	err := Clone(context.Background(), NewRunner("git"), "ftp://u:secret@h/x", filepath.Join(t.TempDir(), "x"), false, nil)
	if apperr.Code(err) != "invalid_clone_url" || strings.Contains(err.Error(), "secret") {
		t.Fatalf("err = %v", err)
	}
}

func TestCloneFailureRemovesNothingOfUsers(t *testing.T) {
	// A source that does not exist: git fails; the new dir must not remain.
	dst := filepath.Join(t.TempDir(), "gone")
	err := Clone(context.Background(), NewRunner("git"), filepath.Join(t.TempDir(), "nope"), dst, false, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("dir remains after failed clone: %v", err)
	}
}

func TestClassifyCloneAuthError(t *testing.T) {
	for _, s := range []string{
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled",
		"remote: Invalid username or password.\nfatal: Authentication failed for 'https://x/y.git/'",
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.",
		"fatal: unable to access 'https://x/': The requested URL returned error: 403",
	} {
		if !isAuthFailure(s) {
			t.Errorf("not classified as auth failure: %q", s)
		}
	}
	if isAuthFailure("fatal: repository 'x' does not exist") {
		t.Error("false positive")
	}
}

func TestInitRepo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh")
	if err := Init(context.Background(), NewRunner("git"), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	err := Init(context.Background(), NewRunner("git"), dir)
	if apperr.Code(err) != "already_repo" {
		t.Fatalf("second init: %v, want already_repo", err)
	}
}

func TestInitRepoRespectsDefaultBranch(t *testing.T) {
	runner := NewRunner("git")
	runner.Env = append(runner.Env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=init.defaultBranch", "GIT_CONFIG_VALUE_0=trunk")
	dir := t.TempDir()
	if err := Init(context.Background(), runner, dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if !strings.Contains(string(b), "refs/heads/trunk") {
		t.Fatalf("HEAD = %q", b)
	}
}

func TestInitInsideExistingRepoIsAllowed(t *testing.T) {
	outer, _ := newTestRepo(t)
	inner := filepath.Join(outer, "inner")
	if err := Init(context.Background(), NewRunner("git"), inner); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(inner, ".git")); err != nil {
		t.Fatal(err)
	}
}

// A malicious .gitmodules must not make a recursive clone copy a local path
// (CVE-2022-39253 class): file: is refused for submodules, including when the
// user's environment sets GIT_ALLOW_PROTOCOL.
func TestCloneRecursiveRefusesFileSubmodules(t *testing.T) {
	sub := seededSource(t)
	src, run := newTestRepo(t)
	run("-c", "protocol.file.allow=always", "submodule", "add", "-q", filepath.ToSlash(sub), "lib")
	run("commit", "-q", "-m", "add sub")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file:https:http:ssh:git")
	dst := filepath.Join(t.TempDir(), "rec")
	_ = Clone(context.Background(), NewRunner("git"), src, dst, true, nil) // may fail or leave lib empty
	if _, err := os.Stat(filepath.Join(dst, "lib", "a.txt")); err == nil {
		t.Fatal("recursive clone populated a file:// submodule")
	}
	// The top-level local-path clone itself still works.
	ok := filepath.Join(t.TempDir(), "plain")
	if err := Clone(context.Background(), NewRunner("git"), src, ok, false, nil); err != nil {
		t.Fatalf("top-level local clone: %v", err)
	}
}

func TestProtocolArgsRefuseExt(t *testing.T) {
	for _, allowFile := range []bool{true, false} {
		j := strings.Join(protocolArgs(allowFile), " ")
		if !strings.Contains(j, "protocol.allow=never") || !strings.Contains(j, "protocol.ext.allow=never") || strings.Contains(j, "ext.allow=always") {
			t.Fatalf("args %q", j)
		}
		if !allowFile && !strings.Contains(j, "protocol.file.allow=never") {
			t.Fatalf("submodule args must pin file off: %q", j)
		}
		if got := strings.Contains(j, "protocol.file.allow=user"); got != allowFile {
			t.Fatalf("allowFile=%v args %q", allowFile, j)
		}
	}
}

func TestRedactErrInRemoteAndWorktreeFallback(t *testing.T) {
	raw := &execx.CmdError{Args: []string{"remote"}, ExitCode: 1, Stderr: "fatal: unable to access 'https://bob:s3cret@example.com/x.git/': boom"}
	for _, err := range []error{mapRemoteErr(raw, "o"), mapWorktreeErr(raw, "b", "/p")} {
		if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "example.com") {
			t.Fatalf("err = %v", err)
		}
	}
}
