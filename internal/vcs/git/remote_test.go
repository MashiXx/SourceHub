package git

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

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
