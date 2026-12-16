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
	go func() { done <- Watch(ctx, root, ignore, debounce, func(bool) { n.Add(1) }) }()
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

// startWatchFlags runs Watch and delivers each onChange refs flag on a channel.
func startWatchFlags(t *testing.T, root string, debounce time.Duration) <-chan bool {
	t.Helper()
	ch := make(chan bool, 100)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Watch(ctx, root, nil, debounce, func(refs bool) { ch <- refs }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("Watch did not return after cancel")
		}
	})
	time.Sleep(200 * time.Millisecond)
	return ch
}

func nextFlag(t *testing.T, ch <-chan bool) bool {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("onChange not called")
		return false
	}
}

func TestWatchRefsFlag(t *testing.T) {
	root := t.TempDir()
	gd := filepath.Join(root, ".git")
	if err := os.MkdirAll(filepath.Join(gd, "refs", "heads"), 0o755); err != nil {
		t.Fatal(err)
	}
	ch := startWatchFlags(t, root, 100*time.Millisecond)
	settle := func() {
		time.Sleep(300 * time.Millisecond)
		for len(ch) > 0 {
			<-ch
		}
	}

	cases := []struct {
		path string
		refs bool
	}{
		{filepath.Join(root, "work.txt"), false},
		{filepath.Join(gd, "index"), false},
		{filepath.Join(gd, "HEAD"), true},
		{filepath.Join(gd, "refs", "heads", "main"), true},
		{filepath.Join(gd, "packed-refs"), true},
		{filepath.Join(gd, "FETCH_HEAD"), true},
		{filepath.Join(gd, "ORIG_HEAD"), true},
		{filepath.Join(gd, "MERGE_HEAD"), true},
	}
	for _, c := range cases {
		write(t, c.path)
		if got := nextFlag(t, ch); got != c.refs {
			t.Errorf("%s: refs = %v, want %v", c.path, got, c.refs)
		}
		settle()
	}
}

// Changes within one debounce window are merged: refs is the OR of all of them.
func TestWatchMergesRefsFlag(t *testing.T) {
	root := t.TempDir()
	gd := filepath.Join(root, ".git")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	ch := startWatchFlags(t, root, 300*time.Millisecond)
	write(t, filepath.Join(gd, "HEAD"))
	time.Sleep(20 * time.Millisecond)
	write(t, filepath.Join(root, "a.txt"))
	if !nextFlag(t, ch) {
		t.Fatal("merged batch lost refs=true")
	}
	time.Sleep(500 * time.Millisecond)
	select {
	case v := <-ch:
		t.Fatalf("extra onChange(%v)", v)
	default:
	}
	// The flag resets after a report.
	write(t, filepath.Join(root, "b.txt"))
	if nextFlag(t, ch) {
		t.Fatal("refs flag not reset after report")
	}
}

// Watch returns an error (instead of silently going deaf) when the watched
// root disappears.
func TestWatchReportsRuntimeFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Watch(ctx, root, nil, 50*time.Millisecond, func(bool) {}) }()
	time.Sleep(200 * time.Millisecond)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Watch returned nil after its root was removed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch kept running after its root was removed")
	}
}

func TestWatchStartFailure(t *testing.T) {
	err := Watch(context.Background(), filepath.Join(t.TempDir(), "missing"), nil, time.Millisecond, func(bool) {})
	if err == nil {
		t.Fatal("Watch on a missing dir returned nil")
	}
}

func TestClassifySVNMetadata(t *testing.T) {
	root := t.TempDir()
	s := &source{dir: root, gitDir: filepath.Join(root, ".git")}
	svn := filepath.Join(root, ".svn")
	cases := []struct {
		p              string
		relevant, refs bool
	}{
		{filepath.Join(svn, "wc.db"), true, true},
		{filepath.Join(svn, "wc.db-journal"), false, false},
		{filepath.Join(svn, "pristine", "ab", "abcd.svn-base"), false, false},
		{filepath.Join(svn, "tmp", "x"), false, false},
		{filepath.Join(root, "src", "a.txt"), true, false},
	}
	for _, c := range cases {
		rel, refs := s.classify(c.p, false)
		if rel != c.relevant || refs != c.refs {
			t.Errorf("classify(%s) = %v,%v want %v,%v", c.p, rel, refs, c.relevant, c.refs)
		}
	}
	if s.wantDir(filepath.Join(svn, "pristine")) {
		t.Error("wantDir(.svn/pristine) = true")
	}
}

// Operation state: MERGE_HEAD & co. are top-level files; rebase-merge/ and
// rebase-apply/ are directories whose appearance/removal must refresh too.
func TestClassifyOperationState(t *testing.T) {
	root := t.TempDir()
	gd := filepath.Join(root, ".git")
	for _, d := range []string{"rebase-merge", "rebase-apply", "objects"} {
		if err := os.MkdirAll(filepath.Join(gd, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := &source{dir: root, gitDir: gd}
	cases := []struct {
		p              string
		relevant, refs bool
	}{
		{filepath.Join(gd, "MERGE_HEAD"), true, true},
		{filepath.Join(gd, "CHERRY_PICK_HEAD"), true, true},
		{filepath.Join(gd, "REVERT_HEAD"), true, true},
		{filepath.Join(gd, "rebase-merge"), true, true},     // created (exists as a dir)
		{filepath.Join(gd, "rebase-apply"), true, true},     // created
		{filepath.Join(gd, "rebase-missing"), true, false},  // a removed top-level entry
		{filepath.Join(gd, "objects"), false, false},        // other dirs stay noise
		{filepath.Join(gd, "rebase-merge", "msgnum"), true, false}, // rebase step moved
		{filepath.Join(gd, "rebase-apply", "next"), true, false},
		{filepath.Join(gd, "rebase-merge", "done"), false, false},
	}
	for _, c := range cases {
		rel, refs := s.classify(c.p, false)
		if rel != c.relevant || refs != c.refs {
			t.Errorf("classify(%s) = %v,%v want %v,%v", c.p, rel, refs, c.relevant, c.refs)
		}
	}
	if !s.wantDir(filepath.Join(gd, "rebase-merge")) {
		t.Error("wantDir(.git/rebase-merge) = false")
	}
}
