package git

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// newBare creates an empty bare repo to act as a remote.
func newBare(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir)("init", "-q", "--bare", "-b", "main")
	return dir
}

// cloneOf clones url into a new temp dir and configures the user.
func cloneOf(t *testing.T, url string) (string, func(args ...string) string) {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir)("clone", "-q", url, ".")
	run := gitIn(t, dir)
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	run("config", "core.autocrlf", "false")
	run("config", "commit.gpgsign", "false")
	return dir, run
}

func commitFile(t *testing.T, dir string, run func(...string) string, name, content, msg string) {
	t.Helper()
	writeFile(t, dir, name, content)
	run("add", "-A")
	run("commit", "-q", "-m", msg)
}

func upstreamOf(run func(...string) string) string {
	return strings.TrimSpace(run("rev-parse", "--abbrev-ref", "@{u}"))
}

func behindOf(run func(...string) string) string {
	return strings.TrimSpace(run("rev-list", "--count", "HEAD..@{u}"))
}

// seededRemote returns a bare remote that already has one commit on main.
func seededRemote(t *testing.T) string {
	t.Helper()
	bare := newBare(t)
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("remote", "add", "origin", bare)
	run("push", "-q", "origin", "main")
	return bare
}

func TestPushSetsUpstream(t *testing.T) {
	bare := newBare(t)
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("remote", "add", "origin", bare)
	run("remote", "add", "zother", newBare(t))

	if err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := upstreamOf(run); got != "origin/main" {
		t.Fatalf("upstream = %q, want origin/main", got)
	}
}

func TestPushPicksOnlyRemote(t *testing.T) {
	bare := newBare(t)
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("remote", "add", "up", bare)

	if err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got := upstreamOf(run); got != "up/main" {
		t.Fatalf("upstream = %q, want up/main", got)
	}
	head := strings.TrimSpace(run("rev-parse", "HEAD"))
	remoteHead := strings.TrimSpace(gitIn(t, bare)("rev-parse", "refs/heads/main"))
	if head != remoteHead {
		t.Fatalf("remote main = %s, want %s", remoteHead, head)
	}
}

func TestPushNoRemote(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil)
	if !errors.Is(err, ErrNoRemote) {
		t.Fatalf("err = %v, want ErrNoRemote", err)
	}
}

func TestPushDetached(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("checkout", "-q", "--detach")
	err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil)
	if !errors.Is(err, ErrDetached) {
		t.Fatalf("err = %v, want ErrDetached", err)
	}
}

func TestPullNoUpstream(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	err := openTest(t, dir).Pull(bg, vcs.PullOptions{}, nil)
	if !errors.Is(err, ErrNoUpstream) {
		t.Fatalf("err = %v, want ErrNoUpstream", err)
	}
}

func TestPullDetached(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	run("checkout", "-q", "--detach")
	err := openTest(t, dir).Pull(bg, vcs.PullOptions{}, nil)
	if !errors.Is(err, ErrDetached) {
		t.Fatalf("err = %v, want ErrDetached", err)
	}
}

func TestFetchThenPull(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "b.txt", "b\n", "from B")
	runB("push", "-q")

	a := openTest(t, dirA)
	if err := a.Fetch(bg, nil); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if got := behindOf(runA); got != "1" {
		t.Fatalf("behind after fetch = %s, want 1", got)
	}
	if err := a.Pull(bg, vcs.PullOptions{Rebase: false}, nil); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if got := behindOf(runA); got != "0" {
		t.Fatalf("behind after pull = %s, want 0", got)
	}
}

func TestPullRebase(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "b.txt", "b\n", "from B")
	runB("push", "-q")
	commitFile(t, dirA, runA, "c.txt", "c\n", "from A")

	if err := openTest(t, dirA).Pull(bg, vcs.PullOptions{Rebase: true}, nil); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if got := behindOf(runA); got != "0" {
		t.Fatalf("behind = %s, want 0", got)
	}
	// Rebase → linear history: HEAD has a single parent and no merge commits.
	if merges := strings.TrimSpace(runA("rev-list", "--merges", "--count", "HEAD")); merges != "0" {
		t.Fatalf("merge commits = %s, want 0", merges)
	}
	if subj := strings.TrimSpace(runA("log", "-1", "--format=%s")); subj != "from A" {
		t.Fatalf("HEAD subject = %q, want %q", subj, "from A")
	}
}

func TestPushForceWithLease(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	commitFile(t, dir, run, "b.txt", "b\n", "second")
	r := openTest(t, dir)
	if err := r.Push(bg, vcs.PushOptions{}, nil); err != nil {
		t.Fatalf("first Push: %v", err)
	}
	writeFile(t, dir, "b.txt", "b2\n")
	run("add", "-A")
	run("commit", "-q", "--amend", "-m", "second amended")

	err := r.Push(bg, vcs.PushOptions{}, nil)
	var ce *execx.CmdError
	if !errors.As(err, &ce) {
		t.Fatalf("plain Push err = %v, want *execx.CmdError", err)
	}
	if err := r.Push(bg, vcs.PushOptions{ForceWithLease: true}, nil); err != nil {
		t.Fatalf("force-with-lease Push: %v", err)
	}
	head := strings.TrimSpace(run("rev-parse", "HEAD"))
	remoteHead := strings.TrimSpace(gitIn(t, bare)("rev-parse", "refs/heads/main"))
	if head != remoteHead {
		t.Fatalf("remote main = %s, want %s", remoteHead, head)
	}
}

// Git prints progress for local transports on stderr when --progress is given,
// even without a tty. Push of new objects reliably emits "Writing objects" lines.
func TestProgressLinesReported(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	commitFile(t, dir, run, "b.txt", strings.Repeat("x\n", 1000), "second")

	var mu sync.Mutex
	var lines []string
	err := openTest(t, dir).Push(bg, vcs.PushOptions{}, func(s string) {
		mu.Lock()
		lines = append(lines, s)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(lines) == 0 {
		t.Fatal("no progress lines reported")
	}
}

func TestFetchCancel(t *testing.T) {
	bare := seededRemote(t)
	dir, _ := cloneOf(t, bare)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	err := openTest(t, dir).Fetch(ctx, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func remoteRef(t *testing.T, bare, ref string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, bare)("rev-parse", ref))
}

// With push.default=matching a bare `push --force-with-lease` also force-pushes
// every other matching branch, e.g. a stale local main over a colleague's work.
func TestForcePushDoesNotTouchOtherBranches(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	runA("config", "push.default", "matching")
	runA("checkout", "-q", "-b", "feature")
	commitFile(t, dirA, runA, "f.txt", "f1\n", "feature 1")
	a := openTest(t, dirA)
	if err := a.Push(bg, vcs.PushOptions{}, nil); err != nil {
		t.Fatalf("first Push: %v", err)
	}

	// A colleague advances main; A fetches but keeps a stale local main.
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "b.txt", "b\n", "colleague")
	runB("push", "-q", "origin", "main")
	colleague := remoteRef(t, bare, "refs/heads/main")
	runA("fetch", "-q", "origin")

	writeFile(t, dirA, "f.txt", "f2\n")
	runA("add", "-A")
	runA("commit", "-q", "--amend", "-m", "feature 1 amended")
	if err := a.Push(bg, vcs.PushOptions{ForceWithLease: true}, nil); err != nil {
		t.Fatalf("force Push: %v", err)
	}
	if got := remoteRef(t, bare, "refs/heads/main"); got != colleague {
		t.Fatalf("remote main = %s, want colleague's %s (was overwritten)", got, colleague)
	}
	if got, want := remoteRef(t, bare, "refs/heads/feature"), strings.TrimSpace(runA("rev-parse", "HEAD")); got != want {
		t.Fatalf("remote feature = %s, want %s", got, want)
	}
}

// Force push must fail when the remote moved since our last fetch.
func TestForcePushLeaseRejectsUnseenRemoteWork(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "b.txt", "b\n", "colleague")
	runB("push", "-q", "origin", "main")
	colleague := remoteRef(t, bare, "refs/heads/main")

	commitFile(t, dirA, runA, "a2.txt", "a\n", "mine")
	if err := openTest(t, dirA).Push(bg, vcs.PushOptions{ForceWithLease: true}, nil); err == nil {
		t.Fatal("force Push succeeded over unseen remote work")
	}
	if got := remoteRef(t, bare, "refs/heads/main"); got != colleague {
		t.Fatalf("remote main = %s, want %s", got, colleague)
	}
}

// `git checkout -b fix origin/main`: local name differs from upstream branch.
func TestPushUpstreamDifferentName(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	run("checkout", "-q", "-b", "fix", "--track", "origin/main")
	commitFile(t, dir, run, "fix.txt", "fix\n", "fix")
	if err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil); err != nil {
		t.Fatalf("Push: %v", err)
	}
	if got, want := remoteRef(t, bare, "refs/heads/main"), strings.TrimSpace(run("rev-parse", "HEAD")); got != want {
		t.Fatalf("remote main = %s, want %s", got, want)
	}
	if out := gitIn(t, bare)("branch", "--list", "fix"); strings.TrimSpace(out) != "" {
		t.Fatalf("unexpected remote branch fix: %q", out)
	}
}

func TestDefaultRemote(t *testing.T) {
	dir, run := newTestRepo(t)
	r := openTest(t, dir)
	if _, err := r.defaultRemote(bg); !errors.Is(err, ErrNoRemote) {
		t.Fatalf("no remotes: err = %v, want ErrNoRemote", err)
	}
	run("remote", "add", "up", newBare(t))
	if got, err := r.defaultRemote(bg); err != nil || got != "up" {
		t.Fatalf("one remote: %q, %v", got, err)
	}
	run("remote", "add", "alpha", newBare(t))
	if _, err := r.defaultRemote(bg); !errors.Is(err, ErrAmbiguousRemote) {
		t.Fatalf("two remotes: err = %v, want ErrAmbiguousRemote", err)
	}
	run("remote", "add", "origin", newBare(t))
	if got, err := r.defaultRemote(bg); err != nil || got != "origin" {
		t.Fatalf("with origin: %q, %v", got, err)
	}
}

func TestPushAmbiguousRemote(t *testing.T) {
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	run("remote", "add", "up", newBare(t))
	run("remote", "add", "alpha", newBare(t))
	if err := openTest(t, dir).Push(bg, vcs.PushOptions{}, nil); !errors.Is(err, ErrAmbiguousRemote) {
		t.Fatalf("err = %v, want ErrAmbiguousRemote", err)
	}
}

func TestPullDirtyTreeCode(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "a.txt", "from B\n", "B edits a")
	runB("push", "-q")
	runA("fetch", "-q")
	writeFile(t, dirA, "a.txt", "local edit\n") // uncommitted change to a file the pull touches

	err := openTest(t, dirA).Pull(bg, vcs.PullOptions{}, nil)
	if got := apperr.Code(err); got != "pull_would_overwrite" {
		t.Fatalf("Pull code = %q (err %v), want pull_would_overwrite", got, err)
	}
	if got := strings.TrimSpace(runA("show", ":a.txt")); got != "a" {
		t.Fatalf("index changed: %q", got)
	}
}

func TestPullRebaseDirtyTreeCode(t *testing.T) {
	bare := seededRemote(t)
	dirA, runA := cloneOf(t, bare)
	dirB, runB := cloneOf(t, bare)
	commitFile(t, dirB, runB, "b.txt", "from B\n", "B adds b")
	runB("push", "-q")
	runA("fetch", "-q")
	writeFile(t, dirA, "a.txt", "local edit\n") // unstaged change; rebase refuses any dirty tree

	err := openTest(t, dirA).Pull(bg, vcs.PullOptions{Rebase: true}, nil)
	if got := apperr.Code(err); got != "pull_would_overwrite" {
		t.Fatalf("Pull --rebase code = %q (err %v), want pull_would_overwrite", got, err)
	}
}

func TestRemoteHeadsReportsNewCommit(t *testing.T) {
	origin := newBare(t)
	dir, run := newTestRepo(t)
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("remote", "add", "origin", origin)
	run("push", "-q", "-u", "origin", "main")
	r := openTest(t, dir)
	base := strings.TrimSpace(run("rev-parse", "HEAD"))
	hs, err := r.RemoteHeads(bg)
	if err != nil || hs["remote"] != base || hs["tracking"] != base {
		t.Fatalf("in sync: %v %v", hs, err)
	}
	// Someone else pushes a new commit to origin/main.
	other := t.TempDir()
	gitIn(t, other)("clone", "-q", origin, ".")
	gitIn(t, other)("commit", "-q", "--allow-empty", "-m", "theirs")
	gitIn(t, other)("push", "-q", "origin", "main")
	theirs := strings.TrimSpace(gitIn(t, other)("rev-parse", "HEAD"))
	hs, err = r.RemoteHeads(bg)
	if err != nil || hs["remote"] != theirs || hs["tracking"] != base {
		t.Fatalf("new commit: %v %v (want remote %s tracking %s)", hs, err, theirs, base)
	}
	// No upstream / detached HEAD: quietly empty.
	run("switch", "-q", "-c", "other")
	if hs, err := r.RemoteHeads(bg); err != nil || len(hs) != 0 {
		t.Fatalf("no upstream: %v %v", hs, err)
	}
	run("switch", "-q", "--detach", "main")
	if hs, err := r.RemoteHeads(bg); err != nil || len(hs) != 0 {
		t.Fatalf("detached: %v %v", hs, err)
	}
	// Unreachable remote: an error, not a hang.
	run("switch", "-q", "main")
	run("remote", "set-url", "origin", filepath.Join(origin, "missing"))
	if _, err := r.RemoteHeads(bg); err == nil {
		t.Fatal("unreachable remote should error")
	}
}

func TestRemoteHeadsNeverPrompts(t *testing.T) {
	r := Open(execx.Runner{Bin: "git"}, t.TempDir())
	rr, args := r.lsRemoteCmd("origin", "refs/heads/main")
	env := strings.Join(rr.Env, "\n")
	for _, want := range []string{"GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never", "GIT_TERMINAL_PROMPT=0"} {
		if !strings.Contains(env+"\n", want+"\n") {
			t.Errorf("env lacks %s: %v", want, rr.Env)
		}
	}
	line := strings.Join(args, " ")
	for _, want := range []string{"core.askPass=", "credential.interactive=never", "ls-remote --heads origin refs/heads/main"} {
		if !strings.Contains(line, want) {
			t.Errorf("args lack %q: %v", want, args)
		}
	}
}
