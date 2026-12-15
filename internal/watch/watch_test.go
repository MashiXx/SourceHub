package watch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// startWatch runs Watch in the background and returns a call counter.
// It waits briefly so the initial directory walk finishes before the test writes.
func startWatch(t *testing.T, root string, ignore func(string) bool, debounce time.Duration) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Watch(ctx, root, ignore, debounce, func() { n.Add(1) }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Watch returned %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("Watch did not return after cancel")
		}
	})
	time.Sleep(200 * time.Millisecond)
	return &n
}

func waitFor(n *atomic.Int32, min int32, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if n.Load() >= min {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return n.Load() >= min
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(time.Now().String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWatchDebounces(t *testing.T) {
	root := t.TempDir()
	n := startWatch(t, root, nil, 300*time.Millisecond)
	for i := 0; i < 10; i++ {
		write(t, filepath.Join(root, fmt.Sprintf("f%d.txt", i)))
		time.Sleep(10 * time.Millisecond)
	}
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("onChange never called")
	}
	time.Sleep(600 * time.Millisecond)
	if c := n.Load(); c > 2 {
		t.Fatalf("onChange called %d times, want 1 (≤2)", c)
	}
}

func TestWatchIgnoresGitObjects(t *testing.T) {
	root := t.TempDir()
	objs := filepath.Join(root, ".git", "objects", "ab")
	if err := os.MkdirAll(objs, 0o755); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, ".git", "refs", "heads"), 0o755)
	n := startWatch(t, root, nil, 100*time.Millisecond)

	write(t, filepath.Join(objs, "cdef0123"))
	write(t, filepath.Join(root, ".git", "index.lock"))
	time.Sleep(1 * time.Second)
	if c := n.Load(); c != 0 {
		t.Fatalf("objects/index.lock writes triggered %d calls", c)
	}

	write(t, filepath.Join(root, ".git", "HEAD"))
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal(".git/HEAD write did not trigger onChange")
	}

	before := n.Load()
	write(t, filepath.Join(root, ".git", "refs", "heads", "main"))
	if !waitFor(n, before+1, 2*time.Second) {
		t.Fatal(".git/refs write did not trigger onChange")
	}
}

func TestWatchNewSubdir(t *testing.T) {
	root := t.TempDir()
	n := startWatch(t, root, nil, 100*time.Millisecond)

	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("mkdir did not trigger onChange")
	}
	time.Sleep(300 * time.Millisecond) // let the dir event's debounce settle
	n.Store(0)

	write(t, filepath.Join(sub, "f.txt"))
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("write in new subdir did not trigger onChange")
	}
}

func TestWatchIgnoreFunc(t *testing.T) {
	root := t.TempDir()
	ignored := filepath.Join(root, "node_modules")
	if err := os.MkdirAll(filepath.Join(ignored, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	ignore := func(dir string) bool { return filepath.Base(dir) == "node_modules" }
	n := startWatch(t, root, ignore, 100*time.Millisecond)

	write(t, filepath.Join(ignored, "pkg", "a.js"))
	time.Sleep(1 * time.Second)
	if c := n.Load(); c != 0 {
		t.Fatalf("ignored dir write triggered %d calls", c)
	}

	write(t, filepath.Join(root, "visible.txt"))
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("write in root did not trigger onChange")
	}
}

func TestWatchAllowsRenamingSubdir(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a", "deep")
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a, "f.txt"))
	n := startWatch(t, root, nil, 100*time.Millisecond)

	if err := os.Rename(filepath.Join(root, "a"), filepath.Join(root, "a2")); err != nil {
		t.Fatalf("rename while watching: %v", err)
	}
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("rename did not trigger onChange")
	}
	// The renamed tree is still watched.
	time.Sleep(300 * time.Millisecond)
	n.Store(0)
	write(t, filepath.Join(root, "a2", "deep", "g.txt"))
	if !waitFor(n, 1, 2*time.Second) {
		t.Fatal("write in renamed dir did not trigger onChange")
	}
}

func TestWatchMaxWait(t *testing.T) {
	root := t.TempDir()
	n := startWatch(t, root, nil, 300*time.Millisecond)
	f := filepath.Join(root, "busy.txt")
	stop := time.Now().Add(3 * time.Second)
	for time.Now().Before(stop) {
		write(t, f)
		time.Sleep(100 * time.Millisecond)
	}
	if c := n.Load(); c < 1 {
		t.Fatalf("continuous writes starved onChange: %d calls before writes stopped", c)
	}
}

func TestWatchAlwaysIgnoresNodeModules(t *testing.T) {
	root := t.TempDir()
	nm := filepath.Join(root, "web", "node_modules", "pkg")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	n := startWatch(t, root, nil, 100*time.Millisecond)
	write(t, filepath.Join(nm, "a.js"))
	time.Sleep(1 * time.Second)
	if c := n.Load(); c != 0 {
		t.Fatalf("node_modules write triggered %d calls", c)
	}
}

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestWatchWorktreeGitDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	base := t.TempDir()
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	gitCmd(t, base, "init", "-q", "-b", "main", main)
	gitCmd(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	gitCmd(t, main, "worktree", "add", "-q", "-b", "wtb", wt)
	if fi, err := os.Stat(filepath.Join(wt, ".git")); err != nil || fi.IsDir() {
		t.Fatalf("worktree .git should be a file: %v", err)
	}
	n := startWatch(t, wt, nil, 100*time.Millisecond)

	// HEAD of the worktree lives in main/.git/worktrees/wt/HEAD.
	gitCmd(t, wt, "symbolic-ref", "HEAD", "refs/heads/other")
	if !waitFor(n, 1, 3*time.Second) {
		t.Fatal("worktree HEAD change did not trigger onChange")
	}
	time.Sleep(300 * time.Millisecond)

	// Branch refs live in the common dir (main/.git/refs).
	before := n.Load()
	gitCmd(t, wt, "branch", "newbranch", "main")
	if !waitFor(n, before+1, 3*time.Second) {
		t.Fatal("ref creation in common dir did not trigger onChange")
	}
	time.Sleep(300 * time.Millisecond)

	// Index of the worktree gitdir.
	before = n.Load()
	write(t, filepath.Join(main, ".git", "worktrees", "wt", "index"))
	if !waitFor(n, before+1, 3*time.Second) {
		t.Fatal("worktree index write did not trigger onChange")
	}
}
