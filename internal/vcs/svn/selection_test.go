package svn

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"sourcehub/internal/vcs"
)

func selectedKeys(r *Repo) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var keys []string
	for k := range r.selected {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func stagedPaths(st vcs.Status) []string {
	var out []string
	for _, c := range st.Staged {
		out = append(out, c.Path)
	}
	return out
}

// Review round 3 item 1: a Status whose snapshot predates a mark must not
// prune that mark.
func TestStatusBlockedThenMarkKeepsMark(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	r.beforePrune = func() {
		once.Do(func() { // only the first Status blocks
			close(entered)
			<-release
		})
	}
	type res struct {
		st  vcs.Status
		err error
	}
	done := make(chan res, 1)
	go func() {
		st, err := r.Status(bg) // snapshot: a.txt unchanged
		done <- res{st, err}
	}()
	<-entered
	writeFile(t, f.wc, "a.txt", "a2\n")
	if err := r.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if got := <-done; got.err != nil {
		t.Fatal(got.err)
	}
	if keys := selectedKeys(r); !slices.Equal(keys, []string{"a.txt"}) {
		t.Fatalf("stale status pruned the mark: %v", keys)
	}
	if st := mustStatus(t, r); !slices.Equal(stagedPaths(st), []string{"a.txt"}) {
		t.Fatalf("staged %+v", st.Staged)
	}
	// A current snapshot still prunes: revert a.txt, the mark goes away.
	sv(t, f.wc, "revert", "a.txt")
	mustStatus(t, r)
	if keys := selectedKeys(r); len(keys) != 0 {
		t.Fatalf("current status should prune: %v", keys)
	}
}

// A Status that overlaps a WC mutation (here: a blocked Discard) only filters
// the display and leaves the selection alone.
func TestStatusDuringMutationDoesNotPrune(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "b.txt", "b2\n")
	mustStatus(t, r)
	r.Stage(bg, []string{"a.txt", "b.txt"})
	sv(t, f.wc, "revert", "a.txt") // external: a.txt is no longer a row
	started, release := make(chan struct{}), make(chan struct{})
	rec := &recorder{inner: r.exec}
	rec.hook = func(args []string) {
		if args[0] == "revert" {
			close(started)
			<-release
		}
	}
	r.exec = rec
	discardErr := make(chan error, 1)
	go func() { discardErr <- r.Discard(bg, []vcs.FileChange{{Path: "b.txt", Kind: vcs.Modified}}) }()
	<-started
	st := mustStatus(t, r)
	if !slices.Equal(stagedPaths(st), []string{"b.txt"}) {
		t.Fatalf("display during discard %+v", st.Staged)
	}
	if keys := selectedKeys(r); !slices.Equal(keys, []string{"a.txt", "b.txt"}) {
		t.Fatalf("status during a mutation pruned: %v", keys)
	}
	close(release)
	if err := <-discardErr; err != nil {
		t.Fatal(err)
	}
	mustStatus(t, r)
	if keys := selectedKeys(r); len(keys) != 0 {
		t.Fatalf("after discard: %v", keys)
	}
}

// Review round 3 item 1: a Status taken while a commit is blocked (after its
// `svn add`/`svn delete`, before `svn commit`) neither prunes nor disturbs
// the selection, and after the commit the selection is exactly what was
// marked meanwhile.
func TestStatusDuringBlockedCommit(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "new/n.txt", "n\n")
	writeFile(t, f.wc, "b.txt", "b2\n")
	mustStatus(t, r)
	r.Stage(bg, []string{"a.txt", "new/n.txt", "b.txt"})
	sv(t, f.wc, "revert", "b.txt") // b.txt's mark is now stale
	started, release := make(chan struct{}), make(chan struct{})
	rec := &recorder{inner: r.exec}
	rec.hook = func(args []string) {
		if args[0] == "commit" {
			close(started)
			<-release
		}
	}
	r.exec = rec
	commitErr := make(chan error, 1)
	go func() { commitErr <- r.Commit(bg, "a and n", false) }()
	<-started

	st := mustStatus(t, r) // transient: new/ and new/n.txt are scheduled for addition
	if got := stagedPaths(st); !slices.Equal(got, []string{"a.txt", "new/n.txt"}) {
		t.Fatalf("staged during commit %v", got)
	}
	if keys := selectedKeys(r); !slices.Equal(keys, []string{"a.txt", "b.txt", "new/n.txt"}) {
		t.Fatalf("status during commit touched the selection: %v", keys)
	}
	// A mark made while the commit runs waits for it and survives it.
	writeFile(t, f.wc, "d/c.txt", "c2\n")
	stageErr := make(chan error, 1)
	go func() { stageErr <- r.Stage(bg, []string{"d/c.txt"}) }()

	close(release)
	if err := <-commitErr; err != nil {
		t.Fatal(err)
	}
	if err := <-stageErr; err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if got := stagedPaths(st); !slices.Equal(got, []string{"d/c.txt"}) {
		t.Fatalf("staged after commit %v", got)
	}
	if keys := selectedKeys(r); !slices.Equal(keys, []string{"d/c.txt"}) {
		t.Fatalf("selection after commit %v", keys)
	}
	out := sv(t, f.wc, "log", "-v", "-r", "HEAD", f.url)
	for _, want := range []string{"M /trunk/a.txt", "A /trunk/new", "A /trunk/new/n.txt"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "c.txt") || strings.Contains(out, "b.txt") {
		t.Fatalf("unselected change committed:\n%s", out)
	}
}

// Review round 3 item 3: selecting a directory row commits only the
// directory (its property change), never the changed rows under it.
func TestCommitDirectoryRowOnly(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	sv(t, f.wc, "propset", "owner", "me", "d")
	writeFile(t, f.wc, "d/c.txt", "c2\n")
	st := mustStatus(t, r)
	if _, ok := find(st.Unstaged, "d"); !ok {
		t.Fatalf("d should be a row: %+v", st.Unstaged)
	}
	if err := r.Stage(bg, []string{"d"}); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if got := stagedPaths(st); !slices.Equal(got, []string{"d"}) {
		t.Fatalf("staged %v", got)
	}
	if c, ok := find(st.Unstaged, "d/c.txt"); !ok || c.Staged {
		t.Fatalf("child must stay unselected: %+v", st.Unstaged)
	}
	if err := r.Commit(bg, "prop only", false); err != nil {
		t.Fatal(err)
	}
	out := sv(t, f.wc, "log", "-v", "-r", "HEAD", f.url)
	if !strings.Contains(out, "M /trunk/d\n") && !strings.Contains(out, "M /trunk/d\r\n") {
		t.Fatalf("directory not committed:\n%s", out)
	}
	if strings.Contains(out, "c.txt") {
		t.Fatalf("unselected child committed:\n%s", out)
	}
	if got := strings.TrimSpace(sv(t, f.wc, "status", "d/c.txt")); !strings.HasPrefix(got, "M") {
		t.Fatalf("child should still be modified: %q", got)
	}
	if got := strings.TrimSpace(sv(t, f.wc, "propget", "owner", f.url+"/trunk/d")); got != "me" {
		t.Fatalf("property not committed: %q", got)
	}
}

// A file selected inside a moved directory needs the move (both halves) as
// structural parents; the directory's other changes stay local.
func TestCommitInsideMovedDir(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "m/y.txt", "y\n")
	writeFile(t, f.wc, "m/z.txt", "z\n")
	commitAll(t, f.wc, "add m dir")
	sv(t, f.wc, "update")
	sv(t, f.wc, "mv", "m", "m4")
	writeFile(t, f.wc, "m4/y.txt", "y2\n")
	writeFile(t, f.wc, "m4/z.txt", "z2\n")
	mustStatus(t, r)
	if err := r.Stage(bg, []string{"m4/y.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(bg, "y in moved dir", false); err != nil {
		t.Fatal(err)
	}
	out := sv(t, f.wc, "log", "-v", "-r", "HEAD", f.url)
	for _, want := range []string{"D /trunk/m", "A /trunk/m4 (from /trunk/m:", "M /trunk/m4/y.txt"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "z.txt") {
		t.Fatalf("unselected z.txt committed:\n%s", out)
	}
	if got := strings.TrimSpace(sv(t, f.wc, "status", "m4/z.txt")); !strings.HasPrefix(got, "M") {
		t.Fatalf("z.txt should still be modified: %q", got)
	}
}
