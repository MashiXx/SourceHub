package svn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// svnStatusOf returns `svn status` output for rel in wc.
func svnStatusOf(t *testing.T, wc, rel string) string {
	t.Helper()
	return strings.TrimSpace(sv(t, wc, "status", "--depth", "empty", rel))
}

func hasCommand(calls [][]string, name string) bool {
	for _, a := range calls {
		if len(a) > 0 && a[0] == name {
			return true
		}
	}
	return false
}

// expectRefused stages paths, commits, and checks the code, that no svn
// add/delete/commit ran and that nothing became versioned.
func expectRefused(t *testing.T, f *fixture, code string, stage []string, unversioned ...string) *apperr.Error {
	t.Helper()
	r := f.repo
	rec := &recorder{inner: r.exec}
	r.exec = rec
	t.Cleanup(func() { r.exec = rec.inner })
	mustStatus(t, r)
	if err := r.Stage(bg, stage); err != nil {
		t.Fatal(err)
	}
	err := r.Commit(bg, "should not happen", false)
	var ae *apperr.Error
	if apperr.Code(err) != code || !errors.As(err, &ae) {
		t.Fatalf("Commit(%v) err = %v, want %s", stage, err, code)
	}
	for _, c := range []string{"add", "delete", "commit"} {
		if hasCommand(rec.all(), c) {
			t.Fatalf("svn %s ran: %v", c, rec.all())
		}
	}
	for _, u := range unversioned {
		if st := svnStatusOf(t, f.wc, u); !strings.HasPrefix(st, "?") {
			t.Fatalf("%s became versioned: %q", u, st)
		}
	}
	if err := r.Unstage(bg, stage); err != nil {
		t.Fatal(err)
	}
	return ae
}

// Review item 1: a directory whose contents were never listed must not be
// recursively added.
func TestCommitRefusesNestedRepoDirs(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	writeFile(t, f.wc, "gitdir/deep/er/.git/HEAD", "ref: refs/heads/main\n")
	writeFile(t, f.wc, "gitdir/x.txt", "x\n")
	writeFile(t, f.wc, "d/inside/.git/HEAD", "ref: refs/heads/main\n") // under versioned d/
	sv(t, "", "checkout", f.url+"/trunk", filepath.Join(f.wc, "wcdir", "inner"))
	writeFile(t, f.wc, "ok.txt", "fine\n")

	st := mustStatus(t, f.repo)
	for _, p := range []string{"gitdir", "wcdir"} {
		if c, ok := find(st.Unstaged, p); !ok || c.Kind != vcs.Untracked {
			t.Fatalf("%s should be one untracked entry: %+v", p, st.Unstaged)
		}
	}
	for _, p := range []string{"gitdir", "wcdir"} {
		ae := expectRefused(t, f, "svn_commit_unsafe_dir", []string{p, "ok.txt"}, p, "ok.txt")
		if ae.Params["path"] != p {
			t.Fatalf("params %+v", ae.Params)
		}
	}
	// An unsafe directory under a versioned one is refused too, and nothing
	// selected alongside it is committed.
	writeFile(t, f.wc, "d/c.txt", "c2\n")
	expectRefused(t, f, "svn_commit_unsafe_dir", []string{"d/inside", "d/c.txt"}, "d/inside")
	if got := strings.TrimSpace(sv(t, f.wc, "diff", "d/c.txt")); got == "" {
		t.Fatal("d/c.txt should still be uncommitted")
	}
	// The rest still commits on its own.
	f.repo.Stage(bg, []string{"ok.txt"})
	if err := f.repo.Commit(bg, "ok", false); err != nil {
		t.Fatal(err)
	}
}

func TestCommitRefusesSymlinkDir(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	outside := filepath.Join(f.dir, "outside")
	writeFile(t, outside, "secret.txt", "s\n")
	writeFile(t, f.wc, "withlink/a.txt", "a\n")
	if err := os.Symlink(outside, filepath.Join(f.wc, "withlink", "l")); err != nil {
		t.Skipf("symlink not permitted: %v", err)
	}
	expectRefused(t, f, "svn_commit_unsafe_dir", []string{"withlink"}, "withlink")
}

func TestCommitRefusesLargeDir(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	f.repo.expandBudget = 3
	for i := range 5 {
		writeFile(t, f.wc, "big/sub/f"+strconv.Itoa(i)+".txt", "x\n")
	}
	writeFile(t, f.wc, "small/one.txt", "1\n")
	st := mustStatus(t, f.repo)
	if _, ok := find(st.Unstaged, "big"); !ok {
		t.Fatalf("big should be collapsed: %+v", st.Unstaged)
	}
	if _, ok := find(st.Unstaged, "small/one.txt"); !ok {
		t.Fatalf("small should be expanded: %+v", st.Unstaged)
	}
	ae := expectRefused(t, f, "svn_commit_dir_too_large", []string{"big"}, "big")
	if ae.Params["path"] != "big" || ae.Params["limit"] != 3 {
		t.Fatalf("params %+v", ae.Params)
	}
}

// An empty directory is added on its own (depth empty) and committed.
func TestCommitEmptyDir(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	if err := os.MkdirAll(filepath.Join(f.wc, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := f.repo
	rec := &recorder{inner: r.exec}
	r.exec = rec
	st := mustStatus(t, r)
	if c, ok := find(st.Unstaged, "empty"); !ok || c.Kind != vcs.Untracked {
		t.Fatalf("%+v", st.Unstaged)
	}
	r.Stage(bg, []string{"empty"})
	if err := r.Commit(bg, "empty dir", false); err != nil {
		t.Fatal(err)
	}
	for _, a := range rec.all() {
		if a[0] == "add" && !slices.Equal(a[1:4], []string{"--parents", "--depth", "empty"}) {
			t.Fatalf("add args %v", a)
		}
	}
	if out := sv(t, f.wc, "log", "-v", "-r", "3", f.url); !strings.Contains(out, "A /trunk/empty") {
		t.Fatalf("log %s", out)
	}
}

func TestExpandUnversionedReasons(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "a/x.txt", "x")
	writeFile(t, d, "b/.svn/wc.db", "x")
	writeFile(t, d, "c/1", "x")
	writeFile(t, d, "c/2", "x")
	os.Mkdir(filepath.Join(d, "e"), 0o755)
	writeFile(t, d, "f.txt", "x")
	in := []statusEntry{
		{Path: "a", Item: "unversioned"}, {Path: "b", Item: "unversioned"},
		{Path: "c", Item: "unversioned"}, {Path: "e", Item: "unversioned"},
		{Path: "f.txt", Item: "unversioned"}, {Path: "m.txt", Item: "modified"},
	}
	got := map[string]collapseReason{}
	var paths []string
	for _, e := range expandUnversioned(d, in, 2) {
		got[e.Path] = e.Collapsed
		paths = append(paths, e.Path)
	}
	want := []string{"a/x.txt", "b", "c", "e", "f.txt", "m.txt"}
	if !slices.Equal(paths, want) {
		t.Fatalf("paths %v", paths)
	}
	if got["b"] != collapseUnsafe || got["c"] != collapseLarge || got["e"] != collapseEmpty || got["f.txt"] != collapseNone {
		t.Fatalf("reasons %v", got)
	}
}

// Review item 2: Stage/Unstage wait for a running commit; the commit clears
// only the selection entries it used.
func TestSelectionDuringCommit(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "b.txt", "b2\n")
	writeFile(t, f.wc, "d/c.txt", "c2\n")
	mustStatus(t, r)
	if err := r.Stage(bg, []string{"a.txt", "b.txt"}); err != nil {
		t.Fatal(err)
	}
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
	go func() { commitErr <- r.Commit(bg, "a and b", false) }()
	<-started

	// Status still works while the commit is in flight.
	if st := mustStatus(t, r); len(st.Staged) != 2 {
		t.Fatalf("staged during commit %+v", st.Staged)
	}
	// Marking and unmarking wait for the commit.
	var wg sync.WaitGroup
	var stageErr, unstageErr error
	wg.Add(2)
	go func() { defer wg.Done(); stageErr = r.Stage(bg, []string{"d/c.txt"}) }()
	go func() { defer wg.Done(); unstageErr = r.Unstage(bg, []string{"b.txt"}) }()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("Stage/Unstage did not wait for the commit")
	case <-time.After(300 * time.Millisecond):
	}
	// A caller that gives up while waiting gets a canceled error.
	ctx, cancel := context.WithTimeout(bg, 50*time.Millisecond)
	defer cancel()
	if err := r.Stage(ctx, []string{"x"}); apperr.Code(err) != "timeout" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting Stage err = %v", err)
	}

	close(release)
	if err := <-commitErr; err != nil {
		t.Fatal(err)
	}
	<-done
	if stageErr != nil || unstageErr != nil {
		t.Fatal(stageErr, unstageErr)
	}
	st := mustStatus(t, r)
	if len(st.Staged) != 1 || st.Staged[0].Path != "d/c.txt" {
		t.Fatalf("selection after commit %+v", st.Staged)
	}
	out := sv(t, f.wc, "log", "-v", "-r", "3", f.url)
	if !strings.Contains(out, "M /trunk/a.txt") || !strings.Contains(out, "M /trunk/b.txt") || strings.Contains(out, "c.txt") {
		t.Fatalf("commit content %s", out)
	}
}

// An entry whose version changed during the commit stays selected.
func TestCommitKeepsReMarkedEntries(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "b.txt", "b2\n")
	mustStatus(t, r)
	r.Stage(bg, []string{"a.txt", "b.txt"})
	rec := &recorder{inner: r.exec}
	rec.hook = func(args []string) {
		if args[0] == "commit" { // simulate a re-mark that raced the snapshot
			r.mu.Lock()
			r.mark("b.txt")
			r.mu.Unlock()
		}
	}
	r.exec = rec
	if err := r.Commit(bg, "ab", false); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	_, a := r.selected["a.txt"]
	_, b := r.selected["b.txt"]
	r.mu.Unlock()
	if a || !b {
		t.Fatalf("a selected %v, b selected %v", a, b)
	}
}

// Review item 6: only "absent" errors become empty diff sides.
func TestIsAbsent(t *testing.T) {
	ce := func(stderr string) error { return &execx.CmdError{Args: []string{"x"}, ExitCode: 1, Stderr: stderr} }
	cases := map[string]bool{
		"svn: warning: W155010: The node 'x' was not found.\nsvn: E200009: Could not display info for all targets because some targets don't exist": true,
		"svn: warning: W160013: Path '/trunk/nope' not found\nsvn: E200009: Could not list all targets because some targets don't exist":            true,
		"svn: E200009: 'a.txt' has no pristine version until it is committed":                                                                       true,
		"svn: warning: W200005: 'u.txt' is not under version control\nsvn: E200009: Could not cat all targets":                                      true,
		"svn: E170013: Unable to connect to a repository at URL 'https://x'\nsvn: E731001: No such host is known.":                                  false,
		"svn: E175002: Unexpected HTTP status 500 'Internal Server Error'":                                                                          false,
		"svn: E000005: Can't open file 'C:\\wc\\.svn\\pristine\\ab\\x.svn-base': Access is denied.":                                                 false,
		"svn: E155037: Previous operation has not finished; run 'cleanup' if it was interrupted":                                                    false,
		"svn: warning: W160013: not found\nsvn: E170001: Authorization failed":                                                                      false,
		"something odd": false,
	}
	for text, want := range cases {
		if got := isAbsent(bg, ce(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if isAbsent(bg, errors.New("svn: warning: W155010")) {
		t.Error("plain error")
	}
	if isAbsent(bg, apperr.Wrap("svn_auth_required", ce("W160013"))) {
		t.Error("coded error")
	}
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if isAbsent(ctx, ce("svn: warning: W155010: x")) {
		t.Error("canceled")
	}
}

func TestFileDiffPropagatesErrors(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "added.txt", "new\n")
	sv(t, f.wc, "add", "added.txt")
	rec := &recorder{inner: r.exec}
	r.exec = rec

	// A genuinely added file: no BASE, not an error.
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "added.txt"})
	if err != nil || d.Old != "" || d.New != "new\n" {
		t.Fatalf("added %+v %v", d, err)
	}
	// An unversioned file: no BASE either.
	writeFile(t, f.wc, "u.txt", "u\n")
	if d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "u.txt"}); err != nil || d.Old != "" || d.New != "u\n" {
		t.Fatalf("unversioned %+v %v", d, err)
	}

	fail := func(cmd, stderr string) {
		rec.mu.Lock()
		rec.fail = func(args []string) error {
			if args[0] == cmd {
				return &execx.CmdError{Args: args, ExitCode: 1, Stderr: stderr}
			}
			return nil
		}
		rec.mu.Unlock()
	}
	// Working-copy side: a permission or WC failure reading BASE is an error.
	fail("cat", "svn: E000005: Can't open file 'x.svn-base': Access is denied.")
	if _, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt"}); err == nil {
		t.Fatal("BASE read failure became an empty side")
	}
	fail("info", "svn: E155037: Previous operation has not finished; run 'cleanup' if it was interrupted")
	if _, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt"}); err == nil {
		t.Fatal("WC failure became an empty side")
	}
	// Repository side: authentication and server failures are errors.
	fail("list", "svn: E170001: Authorization failed")
	_, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: "2"})
	if apperr.Code(err) != "svn_auth_required" {
		t.Fatalf("auth: %v", err)
	}
	fail("list", "svn: E175002: Unexpected HTTP status 500 'Internal Server Error'")
	if _, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: "2"}); err == nil {
		t.Fatal("server failure became an empty side")
	}
	// A path that did not exist at the older revision is a genuine addition.
	fail("", "")
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: "2"})
	if err != nil || d.Old != "" || d.New != "a\n" {
		t.Fatalf("historical add %+v %v", d, err)
	}
}

// Review item 7: overlapping Log calls share the page cache safely (run with
// -race where a C toolchain is available).
func TestLogConcurrent(t *testing.T) {
	f := newFixture(t)
	for i := 2; i <= 9; i++ {
		writeFile(t, f.wc, "f.txt", strconv.Itoa(i))
		commitAll(t, f.wc, "commit "+strconv.Itoa(i))
	}
	r := f.repo
	want := map[int][]string{}
	for skip := 0; skip < 9; skip += 2 {
		p, err := r.Log(bg, vcs.LogQuery{Skip: skip, Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range p {
			want[skip] = append(want[skip], c.Hash)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for round := range 3 {
		for skip := 0; skip < 9; skip += 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p, err := r.Log(bg, vcs.LogQuery{Skip: skip, Limit: 2})
				if err != nil {
					errs <- err
					return
				}
				var got []string
				for _, c := range p {
					got = append(got, c.Hash)
				}
				if !slices.Equal(got, want[skip]) {
					errs <- errors.New("round " + strconv.Itoa(round) + " skip " + strconv.Itoa(skip) + ": " + strings.Join(got, ",") + " want " + strings.Join(want[skip], ","))
				}
			}()
		}
		if round == 1 { // a reset (as after a commit) racing the readers
			r.mu.Lock()
			r.resetLogLocked()
			r.mu.Unlock()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestUnstageExactAndScale(t *testing.T) {
	r := &Repo{selected: map[string]uint64{}, selLock: make(chan struct{}, 1)}
	r.Stage(bg, []string{"d", "d/a", "d/b", "x"})
	// Unstaging a directory row leaves its descendants' own selection alone.
	if err := r.Unstage(bg, []string{"d/a", "d"}); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range r.selected {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"d/b", "x"}) {
		t.Fatalf("selection %v", keys)
	}
	// 20k marked then unmarked paths: linear, not quadratic.
	var paths []string
	for i := range 20000 {
		paths = append(paths, "dir"+strconv.Itoa(i%50)+"/f"+strconv.Itoa(i)+".txt")
	}
	start := time.Now()
	r.Stage(bg, paths)
	var all []vcs.FileChange
	for _, p := range paths {
		all = append(all, vcs.FileChange{Path: p})
	}
	r.mu.Lock()
	st, _ := splitSelection(r.selected, all)
	pruneSelection(r.selected, all)
	r.mu.Unlock()
	if len(st) != 20000 {
		t.Fatal(len(st))
	}
	if err := r.Unstage(bg, paths); err != nil || len(r.selected) != 0 {
		t.Fatal(err, len(r.selected))
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("20k stage/split/unstage took %v", d)
	}
}
