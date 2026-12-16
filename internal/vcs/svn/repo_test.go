package svn

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

const viFile = "thư mục/tệp mới.txt"

func find(cs []vcs.FileChange, p string) (vcs.FileChange, bool) {
	for _, c := range cs {
		if c.Path == p {
			return c, true
		}
	}
	return vcs.FileChange{}, false
}

func mustStatus(t *testing.T, r *Repo) vcs.Status {
	t.Helper()
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// base commits a.txt, b.txt and d/c.txt (r2).
func base(t *testing.T, f *fixture) {
	t.Helper()
	writeFile(t, f.wc, "a.txt", "a\n")
	writeFile(t, f.wc, "b.txt", "b\n")
	writeFile(t, f.wc, "d/c.txt", "c\n")
	commitAll(t, f.wc, "base")
}

func TestStatusMappingAndHeader(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	writeFile(t, f.wc, "a.txt", "a2\n")
	os.Remove(filepath.Join(f.wc, "b.txt"))
	writeFile(t, f.wc, viFile, "xin chào\n")
	writeFile(t, f.wc, "added.txt", "x\n")
	sv(t, f.wc, "add", "added.txt")

	st := mustStatus(t, f.repo)
	if st.Branch != "trunk" || st.Upstream != f.url+"/trunk" || st.NoCommits || st.Detached || st.Behind != 0 {
		t.Fatalf("header %+v", st)
	}
	if st.HeadShort != "r1" { // root dir stays at r1 until update (mixed revisions)
		t.Fatalf("HeadShort %q", st.HeadShort)
	}
	if len(st.Staged) != 0 {
		t.Fatalf("staged %+v", st.Staged)
	}
	for p, k := range map[string]vcs.ChangeKind{"a.txt": vcs.Modified, "b.txt": vcs.Deleted, viFile: vcs.Untracked, "added.txt": vcs.Added} {
		c, ok := find(st.Unstaged, p)
		if !ok || c.Kind != k || c.Staged {
			t.Errorf("%s: %+v (found %v), want %s", p, c, ok, k)
		}
	}
	if len(st.Unstaged) != 4 {
		t.Fatalf("unstaged %+v", st.Unstaged)
	}
}

func TestVirtualStaging(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, "d/c.txt", "c2\n")
	writeFile(t, f.wc, viFile, "x\n")
	writeFile(t, f.wc, "thư mục/khác.txt", "y\n")
	r := f.repo

	// A path that is not a row ("thư mục" is listed as its files) selects
	// nothing; rows are selected exactly.
	if err := r.Stage(bg, []string{"a.txt", "thư mục", "thư mục/khác.txt", viFile}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	got := []string{}
	for _, c := range st.Staged {
		if !c.Staged {
			t.Fatalf("Staged flag false: %+v", c)
		}
		got = append(got, c.Path)
	}
	if !slices.Equal(got, []string{"a.txt", "thư mục/khác.txt", viFile}) {
		t.Fatalf("staged %v", got)
	}
	if len(st.Unstaged) != 1 || st.Unstaged[0].Path != "d/c.txt" {
		t.Fatalf("unstaged %+v", st.Unstaged)
	}
	// Unstaging one row keeps the others selected.
	if err := r.Unstage(bg, []string{viFile}); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if len(st.Staged) != 2 || st.Staged[1].Path != "thư mục/khác.txt" {
		t.Fatalf("after unstage %+v", st.Staged)
	}
	// Stale selection is dropped: a reverted file no longer counts as selected
	// when it changes again later.
	sv(t, f.wc, "revert", "a.txt")
	st = mustStatus(t, r)
	if _, ok := find(st.Staged, "a.txt"); ok {
		t.Fatal("reverted file still staged")
	}
	writeFile(t, f.wc, "a.txt", "a3\n")
	st = mustStatus(t, r)
	if c, ok := find(st.Unstaged, "a.txt"); !ok || c.Staged {
		t.Fatalf("stale selection came back: %+v", st)
	}
}

func TestCommitSelected(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	os.Remove(filepath.Join(f.wc, "b.txt"))
	writeFile(t, f.wc, viFile, "xin chào\n")
	writeFile(t, f.wc, "d/c.txt", "not selected\n")
	writeFile(t, f.wc, "keep.txt", "unversioned, not selected\n")
	mustStatus(t, r)
	if err := r.Stage(bg, []string{"a.txt", "b.txt", viFile}); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(bg, "Thêm tệp mới\n\nchi tiết", false); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if len(st.Staged) != 0 {
		t.Fatalf("selection not cleared: %+v", st.Staged)
	}
	if st.HeadShort != "r3" {
		t.Fatalf("HeadShort %q", st.HeadShort)
	}
	if c, ok := find(st.Unstaged, "d/c.txt"); !ok || c.Kind != vcs.Modified {
		t.Fatalf("unselected change lost: %+v", st.Unstaged)
	}
	if c, ok := find(st.Unstaged, "keep.txt"); !ok || c.Kind != vcs.Untracked {
		t.Fatalf("unselected untracked lost: %+v", st.Unstaged)
	}
	if len(st.Unstaged) != 2 {
		t.Fatalf("unstaged %+v", st.Unstaged)
	}
	out := sv(t, f.wc, "log", "-v", "-r", "3", f.url)
	for _, want := range []string{"M /trunk/a.txt", "D /trunk/b.txt", "A /trunk/thư mục", "A /trunk/" + viFile, "Thêm tệp mới"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
	// Commit with the WC's message and log round-trip.
	log, err := r.Log(bg, vcs.LogQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Subject != "Thêm tệp mới" || log[0].Body != "chi tiết" || log[0].Hash != "3" || !slices.Equal(log[0].Refs, []string{"HEAD"}) {
		t.Fatalf("log %+v", log)
	}
}

func TestCommitErrors(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	if err := r.Commit(bg, "  \n", false); !errors.Is(err, ErrEmptyMessage) || apperr.Code(err) != "empty_commit_message" {
		t.Fatalf("empty: %v", err)
	}
	if err := r.Commit(bg, "msg", false); !errors.Is(err, ErrNothingSelected) {
		t.Fatalf("nothing selected: %v", err)
	}
	r.Stage(bg, []string{"a.txt"})
	if err := r.Commit(bg, "msg", true); apperr.Code(err) != "svn_amend_unsupported" {
		t.Fatalf("amend: %v", err)
	}
	if err := r.Push(bg, vcs.PushOptions{}, nil); apperr.Code(err) != "svn_push_unsupported" {
		t.Fatalf("push: %v", err)
	}
	if msg, err := r.HeadMessage(bg); msg != "" || err != nil {
		t.Fatal(msg, err)
	}
	caps := r.Capabilities()
	if !caps.Staging || !caps.VirtualStaging || caps.Amend || caps.Push || !caps.Fetch || !caps.Resolve || !caps.Cleanup || caps.Stash || caps.Rebase || caps.Tags || caps.BranchOps {
		t.Fatalf("caps %+v", caps)
	}
}

func TestCommitAddedDirAndRename(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	sv(t, f.wc, "mv", "a.txt", "renamed.txt")
	sv(t, f.wc, "rm", "d")
	st := mustStatus(t, r)
	c, ok := find(st.Unstaged, "renamed.txt")
	if !ok || c.Kind != vcs.Renamed || c.OldPath != "a.txt" {
		t.Fatalf("rename status %+v", st.Unstaged)
	}
	if _, ok := find(st.Unstaged, "a.txt"); ok {
		t.Fatal("moved-away half should be hidden")
	}
	r.Stage(bg, []string{"renamed.txt", "d"})
	if err := r.Commit(bg, "move", false); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); len(st.Staged)+len(st.Unstaged) != 0 {
		t.Fatalf("left over %+v", st)
	}
	files, err := r.CommitFiles(bg, "3")
	if err != nil {
		t.Fatal(err)
	}
	want := []vcs.FileChange{{Path: "d", Kind: vcs.Deleted}, {Path: "renamed.txt", OldPath: "a.txt", Kind: vcs.Renamed}}
	if !slices.Equal(files, want) {
		t.Fatalf("CommitFiles %+v", files)
	}
	files, err = r.CommitFiles(bg, "r2")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Path != "a.txt" || files[0].Kind != vcs.Added || files[2].Path != "d/c.txt" {
		t.Fatalf("CommitFiles r2 %+v", files)
	}
	// A branch copy is outside the WC: repository path with ^/.
	sv(t, "", "copy", "-m", "branch", f.url+"/trunk", f.url+"/branches/b1")
	files, err = r.CommitFiles(bg, "4")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "^/branches/b1" || files[0].Kind != vcs.Copied || files[0].OldPath != "." {
		t.Fatalf("branch copy %+v", files)
	}
}

func TestDiscard(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "changed\n")
	os.Remove(filepath.Join(f.wc, "b.txt"))
	writeFile(t, f.wc, viFile, "x\n")
	writeFile(t, f.wc, "added.txt", "x\n")
	sv(t, f.wc, "add", "added.txt")
	err := r.Discard(bg, []vcs.FileChange{
		{Path: "a.txt", Kind: vcs.Modified},
		{Path: "b.txt", Kind: vcs.Deleted},
		{Path: viFile, Kind: vcs.Untracked},
		{Path: "added.txt", Kind: vcs.Added},
	})
	if err != nil {
		t.Fatal(err)
	}
	if readFile(t, f.wc, "a.txt") != "a\n" || readFile(t, f.wc, "b.txt") != "b\n" || exists(f.wc, viFile) {
		t.Fatal("discard did not restore")
	}
	if !exists(f.wc, "added.txt") { // revert of an add keeps the file (now unversioned)
		t.Fatal("added file deleted")
	}
	st := mustStatus(t, r)
	// The emptied unversioned folder stays (listed as one entry).
	if c, ok := find(st.Unstaged, "added.txt"); !ok || c.Kind != vcs.Untracked || len(st.Unstaged) != 2 {
		t.Fatalf("status after discard %+v", st.Unstaged)
	}
}

func TestDiscardSafety(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	// Nested working copy and nested git repo.
	nested := filepath.Join(f.wc, "nested")
	sv(t, "", "checkout", f.url+"/trunk", nested)
	writeFile(t, f.wc, "gitdir/.git/HEAD", "ref: refs/heads/main\n")
	writeFile(t, f.wc, "gitdir/x.txt", "x\n")
	st := mustStatus(t, r)
	if c, ok := find(st.Unstaged, "nested"); !ok || c.Kind != vcs.Untracked {
		t.Fatalf("nested WC should be one untracked entry: %+v", st.Unstaged)
	}
	for _, p := range []string{"nested", "gitdir"} {
		err := r.Discard(bg, []vcs.FileChange{{Path: p, Kind: vcs.Untracked}})
		if apperr.Code(err) != "discard_nested_repo" {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if !exists(f.wc, "nested/a.txt") || !exists(f.wc, "gitdir/x.txt") {
		t.Fatal("nested content deleted")
	}
	// Bad paths.
	bad := map[string]string{"../x": "path_outside_repo", ".svn/wc.db": "path_in_admin_dir", "": "invalid_path"}
	if runtime.GOOS == "windows" { // a legal relative file name elsewhere
		bad[`C:\x`] = "invalid_path"
	}
	for p, code := range bad {
		if err := r.Discard(bg, []vcs.FileChange{{Path: p, Kind: vcs.Untracked}}); apperr.Code(err) != code {
			t.Errorf("%q: %v", p, err)
		}
	}
	// Stale kind: the client thinks it is untracked but it was added since.
	writeFile(t, f.wc, "new.txt", "x\n")
	sv(t, f.wc, "add", "new.txt")
	if err := r.Discard(bg, []vcs.FileChange{{Path: "new.txt", Kind: vcs.Untracked}}); apperr.Code(err) != "discard_not_untracked" {
		t.Fatalf("stale: %v", err)
	}
	if !exists(f.wc, "new.txt") {
		t.Fatal("versioned file deleted")
	}
	// A versioned file claimed untracked.
	if err := r.Discard(bg, []vcs.FileChange{{Path: "a.txt", Kind: vcs.Untracked}}); apperr.Code(err) != "discard_not_untracked" {
		t.Fatalf("versioned: %v", err)
	}
}

func TestDiscardRefusesLinkAncestor(t *testing.T) {
	f := newFixture(t)
	target := filepath.Join(f.dir, "outside")
	writeFile(t, target, "victim.txt", "keep\n")
	link := filepath.Join(f.wc, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink not permitted: %v", err)
	}
	err := f.repo.Discard(bg, []vcs.FileChange{{Path: "link/victim.txt", Kind: vcs.Untracked}})
	if apperr.Code(err) != "discard_link" {
		t.Fatalf("err %v", err)
	}
	if !exists(target, "victim.txt") {
		t.Fatal("deleted through link")
	}
}

func TestFetchAndPull(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	sv(t, f.wc, "update") // WC at r2
	other := f.checkout(t, "other")
	writeFile(t, other, "a.txt", "theirs\n")
	writeFile(t, other, "z.txt", "new\n")
	sv(t, other, "add", "z.txt")
	sv(t, other, "commit", "-m", "theirs")

	r := f.repo
	if st := mustStatus(t, r); st.Behind != 0 {
		t.Fatal("behind before fetch")
	}
	var lines []string
	if err := r.Fetch(bg, func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Behind < 1 {
		t.Fatalf("Behind = %d", st.Behind)
	}
	if err := r.Pull(bg, vcs.PullOptions{Rebase: true}, func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Behind != 0 || st.HeadShort != "r3" {
		t.Fatalf("after pull %+v", st)
	}
	if readFile(t, f.wc, "a.txt") != "theirs\n" || !exists(f.wc, "z.txt") {
		t.Fatal("update did not apply")
	}
	if !slices.ContainsFunc(lines, func(s string) bool { return strings.Contains(s, "Updated to revision 3") }) {
		t.Fatalf("progress %q", lines)
	}
	if err := r.Fetch(bg, nil); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Behind != 0 {
		t.Fatalf("Behind after up-to-date fetch = %d", st.Behind)
	}
}

func TestConflictResolve(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	other := f.checkout(t, "other")
	writeFile(t, other, "a.txt", "theirs\n")
	sv(t, other, "commit", "-m", "theirs")
	writeFile(t, f.wc, "a.txt", "mine\n")
	r := f.repo
	if err := r.Pull(bg, vcs.PullOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if c, ok := find(st.Unstaged, "a.txt"); !ok || c.Kind != vcs.Conflicted {
		t.Fatalf("not conflicted: %+v", st.Unstaged)
	}
	writeFile(t, f.wc, "a.txt", "merged\n")
	if err := r.Resolve(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	c, ok := find(st.Unstaged, "a.txt")
	if !ok || c.Kind != vcs.Modified {
		t.Fatalf("after resolve %+v", st.Unstaged)
	}
	if len(st.Unstaged) != 1 { // svn resolve removes a.txt.mine/.rN
		t.Fatalf("leftover files %+v", st.Unstaged)
	}
	if err := r.Resolve(bg, []string{"../x"}); apperr.Code(err) != "path_outside_repo" {
		t.Fatal(err)
	}
}

func TestCleanup(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	if err := f.repo.Cleanup(bg); err != nil {
		t.Fatal(err)
	}
	mustStatus(t, f.repo)
}

func TestLogPaging(t *testing.T) {
	f := newFixture(t)
	for i := 2; i <= 7; i++ { // r1 (layout) + 6 commits = 7 revisions of /trunk
		writeFile(t, f.wc, "f.txt", strconv.Itoa(i))
		commitAll(t, f.wc, "commit "+strconv.Itoa(i))
	}
	sv(t, "", "mkdir", "-m", "unrelated", f.url+"/branches/other") // r8: not in trunk's history
	sv(t, f.wc, "update", "-r", "6")
	r := f.repo
	p1, err := r.Log(bg, vcs.LogQuery{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := r.Log(bg, vcs.LogQuery{Skip: 5, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(p1) != 5 || len(p2) != 2 {
		t.Fatalf("pages %d %d", len(p1), len(p2))
	}
	revs := []string{}
	for _, c := range append(p1, p2...) {
		revs = append(revs, c.Hash)
	}
	if !slices.Equal(revs, []string{"7", "6", "5", "4", "3", "2", "1"}) {
		t.Fatalf("revs %v", revs)
	}
	if p1[0].Subject != "commit 7" || p1[0].ShortHash != "r7" || !slices.Equal(p1[0].Parents, []string{"6"}) {
		t.Fatalf("first %+v", p1[0])
	}
	if !slices.Equal(p1[4].Parents, []string{"2"}) || len(p2[1].Parents) != 0 {
		t.Fatalf("parents %+v %+v", p1[4], p2[1])
	}
	// WC is at r6 (newer r7 exists in the repository): HEAD marks r6 only.
	for _, c := range append(p1, p2...) {
		if (c.Hash == "6") != slices.Equal(c.Refs, []string{"HEAD"}) {
			t.Fatalf("refs on %s: %v", c.Hash, c.Refs)
		}
	}
	if p3, err := r.Log(bg, vcs.LogQuery{Skip: 7, Limit: 5}); err != nil || len(p3) != 0 {
		t.Fatalf("past end %v %v", p3, err)
	}
	// Unknown boundary on a fresh Repo.
	r2 := openTest(t, f.wc)
	p, err := r2.Log(bg, vcs.LogQuery{Skip: 3, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 2 || p[0].Hash != "4" || p[1].Hash != "3" {
		t.Fatalf("skip 3: %+v", p)
	}
}

func TestEmptyRepository(t *testing.T) {
	requireSVN(t)
	dir := t.TempDir()
	run(t, "", "svnadmin", "create", filepath.Join(dir, "repo"))
	wc := filepath.Join(dir, "wc")
	sv(t, "", "checkout", fileURL(filepath.Join(dir, "repo")), wc)
	r := openTest(t, wc)
	st := mustStatus(t, r)
	if !st.NoCommits || st.HeadShort != "" || st.Branch != "^/" {
		t.Fatalf("%+v", st)
	}
	log, err := r.Log(bg, vcs.LogQuery{})
	if err != nil || len(log) != 0 {
		t.Fatal(log, err)
	}
	writeFile(t, wc, "first.txt", "1\n")
	r.Stage(bg, []string{"first.txt"})
	if err := r.Commit(bg, "first", false); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.NoCommits || st.HeadShort != "r1" {
		t.Fatalf("%+v", st)
	}
}

func TestFileDiff(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	writeFile(t, f.wc, "a.txt", "a2\n")
	writeFile(t, f.wc, viFile, "mới\n")

	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt"})
	if err != nil || d.Old != "a\n" || d.New != "a2\n" || d.Binary || d.TooLarge {
		t.Fatalf("working %+v %v", d, err)
	}
	d2, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Staged: true})
	if err != nil || d2 != d {
		t.Fatalf("staged %+v %v", d2, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: viFile})
	if err != nil || d.Old != "" || d.New != "mới\n" {
		t.Fatalf("untracked %+v %v", d, err)
	}
	os.Remove(filepath.Join(f.wc, "b.txt"))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "b.txt"})
	if err != nil || d.Old != "b\n" || d.New != "" {
		t.Fatalf("missing %+v %v", d, err)
	}
	if _, err := r.FileDiff(bg, vcs.DiffRequest{Path: "../x"}); apperr.Code(err) != "path_outside_repo" {
		t.Fatal(err)
	}

	// Commit diffs: r3 modifies a.txt, adds the Vietnamese file, deletes b.txt.
	r.Stage(bg, []string{"a.txt", viFile, "b.txt"})
	if err := r.Commit(bg, "r3", false); err != nil {
		t.Fatal(err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: "3"})
	if err != nil || d.Old != "a\n" || d.New != "a2\n" {
		t.Fatalf("commit %+v %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: viFile, Commit: "3"})
	if err != nil || d.Old != "" || d.New != "mới\n" {
		t.Fatalf("commit add %+v %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "b.txt", Commit: "r3"})
	if err != nil || d.Old != "b\n" || d.New != "" {
		t.Fatalf("commit delete %+v %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "^/trunk/a.txt", Commit: "3"})
	if err != nil || d.New != "a2\n" {
		t.Fatalf("repo path %+v %v", d, err)
	}
}

func TestFileDiffBinaryAndTooLarge(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "bin.dat", "ab\x00cd")
	writeFile(t, f.wc, "img.png", "not really png but text")
	writeFile(t, f.wc, "big.txt", strings.Repeat("x", maxDiffBytes+1))
	commitAll(t, f.wc, "files")
	sv(t, f.wc, "propset", "svn:mime-type", "image/png", "img.png")
	sv(t, f.wc, "commit", "-m", "mime")
	r := f.repo
	writeFile(t, f.wc, "bin.dat", "ab\x00ce")
	for _, req := range []vcs.DiffRequest{{Path: "bin.dat"}, {Path: "bin.dat", Commit: "2"}, {Path: "img.png"}, {Path: "img.png", Commit: "3"}} {
		d, err := r.FileDiff(bg, req)
		if err != nil || !d.Binary || d.Old != "" || d.New != "" {
			t.Errorf("%+v: %+v %v", req, d, err)
		}
	}
	for _, req := range []vcs.DiffRequest{{Path: "big.txt"}, {Path: "big.txt", Commit: "2"}} {
		d, err := r.FileDiff(bg, req)
		if err != nil || !d.TooLarge || d.Old != "" || d.New != "" {
			t.Errorf("%+v: tooLarge=%v %v", req, d.TooLarge, err)
		}
	}
	// Large only in BASE (working file small): detected via the pristine size.
	writeFile(t, f.wc, "big.txt", "small\n")
	if d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "big.txt"}); err != nil || !d.TooLarge {
		t.Fatalf("base too large: %v %v", d.TooLarge, err)
	}
}

func TestBranches(t *testing.T) {
	f := newFixture(t)
	sv(t, "", "copy", "-m", "b", f.url+"/trunk", f.url+"/branches/feature x")
	sv(t, "", "copy", "-m", "t", f.url+"/trunk", f.url+"/tags/v1")
	bs, err := f.repo.Branches(bg)
	if err != nil {
		t.Fatal(err)
	}
	want := []vcs.Branch{
		{Name: "trunk", Current: true, Hash: "1"},
		{Name: "feature x", Hash: "2"},
		{Name: "v1", Tag: true, Hash: "3"},
	}
	if !slices.Equal(bs, want) {
		t.Fatalf("%+v", bs)
	}
	// A working copy of the tag.
	tagWC := filepath.Join(f.dir, "tagwc")
	sv(t, "", "checkout", f.url+"/tags/v1", tagWC)
	r := openTest(t, tagWC)
	if st := mustStatus(t, r); st.Branch != "tags/v1" {
		t.Fatal(st.Branch)
	}
	bs, err = r.Branches(bg)
	if err != nil || bs[0].Name != "v1" || !bs[0].Tag || !bs[0].Current || len(bs) != 3 || bs[1].Name != "trunk" {
		t.Fatalf("%+v %v", bs, err)
	}
}

func TestCheckout(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	notEmpty := filepath.Join(f.dir, "ne")
	writeFile(t, notEmpty, "x", "x")
	err := Checkout(bg, NewRunner("svn"), f.url+"/trunk", notEmpty, "", "", nil)
	if apperr.Code(err) != "checkout_dir_not_empty" {
		t.Fatal(err)
	}
	var lines []string
	dst := filepath.Join(f.dir, "co", "thư mục")
	if err := Checkout(bg, NewRunner("svn"), f.url+"/trunk", dst, "", "", func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	if readFile(t, dst, "d/c.txt") != "c\n" || len(lines) == 0 {
		t.Fatalf("checkout result, progress %q", lines)
	}
	empty := filepath.Join(f.dir, "empty")
	os.Mkdir(empty, 0o755)
	if err := Checkout(bg, NewRunner("svn"), f.url+"/trunk", empty, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := Checkout(bg, NewRunner("svn"), "--force", filepath.Join(f.dir, "z"), "", "", nil); apperr.Code(err) != "svn_invalid_url" {
		t.Fatal(err)
	}
}

func TestCredentials(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	r := f.repo
	rec := &recorder{inner: r.exec}
	r.exec = rec
	r.SetCredentials("bob", "p@ss w0rd")

	mustStatus(t, r)
	if err := r.Fetch(bg, nil); err != nil { // file:// ignores credentials
		t.Fatal(err)
	}
	if _, err := r.Log(bg, vcs.LogQuery{Limit: 1}); err != nil {
		t.Fatal(err)
	}
	// svn ≥ 1.10: the password goes on stdin, never into the arguments.
	var sawNetwork bool
	stdins := rec.allStdin()
	for i, a := range rec.all() {
		if slices.ContainsFunc(a, func(s string) bool { return strings.Contains(s, "p@ss w0rd") }) || slices.Contains(a, "--password") {
			t.Errorf("password on the command line: %v", a)
		}
		hasPass := slices.Contains(a, "--password-from-stdin") && string(stdins[i]) == "p@ss w0rd\n"
		if !slices.Contains(a, "--non-interactive") {
			t.Errorf("missing --non-interactive: %v", a)
		}
		switch a[0] {
		case "status":
			if slices.Contains(a, "-u") {
				sawNetwork = true
				if !hasPass || !slices.Contains(a, "bob") {
					t.Errorf("credentials not passed: %v %q", a, stdins[i])
				}
			} else if hasPass || len(stdins[i]) > 0 {
				t.Errorf("credentials on local command: %v", a)
			}
		case "info":
			if hasPass || len(stdins[i]) > 0 {
				t.Errorf("credentials on local command: %v", a)
			}
		case "log":
			if !hasPass {
				t.Errorf("credentials not passed to log: %v", a)
			}
		}
	}
	if !sawNetwork {
		t.Fatal("no status -u recorded")
	}

	// A failing network command whose error would echo the args.
	rec.fail = func(args []string) error {
		if args[0] == "update" {
			return &execx.CmdError{Args: args, ExitCode: 1}
		}
		return nil
	}
	err := r.Pull(bg, vcs.PullOptions{}, nil)
	if err == nil || strings.Contains(err.Error(), "p@ss w0rd") {
		t.Fatalf("password leaked or unexpected: %v", err)
	}
	rec.fail = func(args []string) error {
		if args[0] == "update" {
			return &execx.CmdError{Args: args, ExitCode: 1, Stderr: "svn: E215004: Authentication failed for bob / p@ss w0rd"}
		}
		return nil
	}
	err = r.Pull(bg, vcs.PullOptions{}, nil)
	if apperr.Code(err) != "svn_auth_required" || strings.Contains(err.Error(), "p@ss w0rd") {
		t.Fatalf("auth error %v", err)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Params["url"] != f.url+"/trunk" {
		t.Fatalf("url param %+v", ae)
	}

	// Close forgets the credentials.
	r.Close()
	if u, p := r.user, r.pass; u != "" || p != "" {
		t.Fatalf("credentials kept after Close: %q %q", u, p)
	}
	r.queue = execx.NewQueue() // reopen the queue for the checks below
	r.SetCredentials("bob", "p@ss w0rd")

	// Clearing credentials stops passing them.
	r.SetCredentials("", "x")
	rec.fail = nil
	n := len(rec.all())
	if err := r.Fetch(bg, nil); err != nil {
		t.Fatal(err)
	}
	for i, a := range rec.all()[n:] {
		if slices.Contains(a, "--password") || slices.Contains(a, "--password-from-stdin") || len(rec.allStdin()[n+i]) > 0 {
			t.Fatalf("credentials still passed: %v", a)
		}
	}
}

// svn 1.8/1.9 have no --password-from-stdin: the password falls back to
// --password (and is still scrubbed from errors).
func TestCredentialsOldSVN(t *testing.T) {
	f := newFixture(t)
	r := f.repo
	rec := &recorder{inner: r.exec}
	r.exec = rec
	r.pwOnce.Do(func() {}) // as if `svn --version` said 1.9
	r.pwStdin = false
	if r.PasswordViaStdin() {
		t.Fatal("PasswordViaStdin should report the 1.9 fallback")
	}
	r.SetCredentials("bob", "s3cret")
	rec.fail = func(args []string) error {
		if args[0] == "update" {
			return &execx.CmdError{Args: args, ExitCode: 1}
		}
		return nil
	}
	err := r.Pull(bg, vcs.PullOptions{}, nil)
	if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "***") {
		t.Fatalf("password leaked or unexpected: %v", err)
	}
	a := rec.all()[len(rec.all())-1]
	if !slices.Contains(a, "--password") || slices.Contains(a, "--password-from-stdin") {
		t.Fatalf("args %v", a)
	}
}

func TestQueueClosed(t *testing.T) {
	f := newFixture(t)
	r := Open(NewRunner("svn"), f.wc)
	r.Close()
	if err := r.Cleanup(context.Background()); !errors.Is(err, execx.ErrQueueClosed) {
		t.Fatal(err)
	}
}

func TestDiscardRename(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	sv(t, f.wc, "mv", "a.txt", "moved.txt")
	st := mustStatus(t, f.repo)
	c, ok := find(st.Unstaged, "moved.txt")
	if !ok || c.Kind != vcs.Renamed {
		t.Fatalf("%+v", st.Unstaged)
	}
	if err := f.repo.Discard(bg, []vcs.FileChange{c}); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, f.repo)
	// svn 1.14 also removes the unmodified moved-here copy; an older svn may
	// leave it unversioned. Either way no versioned change remains.
	for _, c := range st.Unstaged {
		if c.Kind != vcs.Untracked {
			t.Fatalf("after discard %+v", st.Unstaged)
		}
	}
	if readFile(t, f.wc, "a.txt") != "a\n" {
		t.Fatalf("after discard %+v", st.Unstaged)
	}
}

func TestLogSearch(t *testing.T) {
	f := newFixture(t)
	for i, m := range []string{"add Login page", "fix crash", "login: tweak", "docs"} {
		writeFile(t, f.wc, "f.txt", strconv.Itoa(i))
		commitAll(t, f.wc, m)
	}
	r := f.repo
	got, err := r.Log(bg, vcs.LogQuery{Search: "login", SearchKind: "message"})
	if err != nil || len(got) != 2 || got[0].Subject != "login: tweak" || got[1].Subject != "add Login page" {
		t.Fatalf("search: %v %v", got, err)
	}
	p2, err := r.Log(bg, vcs.LogQuery{Search: "login", Skip: 1, Limit: 5})
	if err != nil || len(p2) != 1 || p2[0].Subject != "add Login page" {
		t.Fatalf("paged: %v %v", p2, err)
	}
	if got, err = r.Log(bg, vcs.LogQuery{Search: "nomatch"}); err != nil || len(got) != 0 {
		t.Fatalf("none: %v %v", got, err)
	}
	if got, err = r.Log(bg, vcs.LogQuery{Search: "r3", SearchKind: "hash"}); err != nil || len(got) != 1 || got[0].Hash != "3" {
		t.Fatalf("rev: %v %v", got, err)
	}
	// The unfiltered paging cache is untouched by a search.
	if got, err = r.Log(bg, vcs.LogQuery{Limit: 2}); err != nil || len(got) != 2 || got[0].Hash != "5" {
		t.Fatalf("after: %v %v", got, err)
	}
}

// --limit must count matches, not scanned revisions: with every other revision matching and more
// revisions than the limit, each page still has `limit` matches and pages tile the match list.
func TestLogSearchPagingCountsMatches(t *testing.T) {
	f := newFixture(t)
	for i := 1; i <= 12; i++ {
		msg := "noise " + strconv.Itoa(i)
		if i%2 == 0 {
			msg = "needle " + strconv.Itoa(i)
		}
		writeFile(t, f.wc, "f.txt", strconv.Itoa(i))
		commitAll(t, f.wc, msg)
	}
	r := f.repo
	old := searchWindow
	searchWindow = 4 // several windows per search
	t.Cleanup(func() { searchWindow = old })
	var all []string
	for skip := 0; ; skip += 3 {
		p, err := r.Log(bg, vcs.LogQuery{Search: "needle", Skip: skip, Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		if skip == 0 && len(p) != 3 {
			t.Fatalf("first page has %d matches, want 3", len(p))
		}
		for _, c := range p {
			all = append(all, c.Subject)
		}
		if len(p) < 3 {
			break
		}
		if skip > 30 {
			t.Fatal("paging does not end")
		}
	}
	want := []string{"needle 12", "needle 10", "needle 8", "needle 6", "needle 4", "needle 2"}
	if !slices.Equal(all, want) {
		t.Fatalf("pages gave %v, want %v", all, want)
	}
	p, _ := r.Log(bg, vcs.LogQuery{Search: "needle", Skip: 3, Limit: 3})
	if len(p) != 3 || p[0].Subject != "needle 6" {
		t.Fatalf("skip 3: %v", p)
	}
}

func TestImageDiffReturnsDataURLs(t *testing.T) {
	f := newFixture(t)
	png1 := "\x89PNG\r\n\x1a\n\x00\x00one"
	png2 := "\x89PNG\r\n\x1a\n\x00\x00two"
	svg1 := "<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>\n"
	writeFile(t, f.wc, "a.png", png1)
	writeFile(t, f.wc, "b.svg", svg1)
	commitAll(t, f.wc, "images")
	sv(t, f.wc, "propset", "svn:mime-type", "image/svg+xml", "b.svg")
	sv(t, f.wc, "commit", "-m", "mime")
	writeFile(t, f.wc, "a.png", png2)
	writeFile(t, f.wc, "b.svg", svg1+"<!-- x -->\n")
	r := f.repo
	b64 := func(mime, s string) string {
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(s))
	}

	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.png"})
	if err != nil || !d.Binary || d.Old != "" || d.New != "" || d.OldImage != b64("image/png", png1) || d.NewImage != b64("image/png", png2) {
		t.Fatalf("working png %+v %v", d, err)
	}
	// SVG keeps its text (even with an svg mime-type) next to the image data URLs.
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "b.svg"})
	if err != nil || d.Binary || d.Old != svg1 || d.OldImage != b64(vcs.MIMESVG, svg1) || d.NewImage == "" {
		t.Fatalf("working svg %+v %v", d, err)
	}
	r.Stage(bg, []string{"a.png"})
	if err := r.Commit(bg, "r4", false); err != nil {
		t.Fatal(err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.png", Commit: "4"})
	if err != nil || d.OldImage != b64("image/png", png1) || d.NewImage != b64("image/png", png2) {
		t.Fatalf("commit png %+v %v", d, err)
	}
	// Size caps: 3 MB is fine for an image, 11 MB is TooLarge.
	writeFile(t, f.wc, "a.png", "\x00"+strings.Repeat("x", 3<<20))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.png"})
	if err != nil || d.TooLarge || d.NewImage == "" {
		t.Fatalf("3MB png tooLarge=%v err=%v", d.TooLarge, err)
	}
	writeFile(t, f.wc, "a.png", "\x00"+strings.Repeat("x", vcs.MaxImageBytes+1))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.png"})
	if err != nil || !d.TooLarge || d.NewImage != "" {
		t.Fatalf("11MB png tooLarge=%v err=%v", d.TooLarge, err)
	}
}

func TestImageDiffKnownKeySkipsPayload(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.png", "\x89PNG\x00one")
	commitAll(t, f.wc, "png")
	writeFile(t, f.wc, "a.png", "\x89PNG\x00two")
	r := f.repo
	first, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.png"})
	if err != nil || first.ImageKey == "" || first.OldImage == "" {
		t.Fatalf("first %+v %v", first, err)
	}
	same, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.png", KnownImageKey: first.ImageKey})
	if err != nil || !same.ImageUnchanged || same.OldImage != "" || same.NewImage != "" {
		t.Fatalf("unchanged %+v %v", same, err)
	}
	writeFile(t, f.wc, "a.png", "\x89PNG\x00three")
	chg, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.png", KnownImageKey: first.ImageKey})
	if err != nil || chg.ImageUnchanged || chg.NewImage == "" {
		t.Fatalf("changed %+v %v", chg, err)
	}
}

// A working copy of a folder created at revision N (not copied, so the path has no earlier
// history): search windows below N fail with "path not found" and must end the scan instead.
func TestLogSearchPathCreatedLater(t *testing.T) {
	f := newFixture(t)
	for i := 1; i <= 6; i++ {
		writeFile(t, f.wc, "t.txt", strconv.Itoa(i))
		commitAll(t, f.wc, "trunk noise "+strconv.Itoa(i))
	}
	sv(t, "", "mkdir", "-m", "needle: new folder", f.url+"/branches/late")
	late := filepath.Join(f.dir, "late")
	sv(t, "", "checkout", f.url+"/branches/late", late)
	for i := 1; i <= 3; i++ {
		writeFile(t, late, "b.txt", strconv.Itoa(i))
		commitAll(t, late, "needle "+strconv.Itoa(i))
	}
	old := searchWindow
	t.Cleanup(func() { searchWindow = old })
	r := openTest(t, late)
	// 2: a window lies wholly before the folder; 3: one straddles its first revision (8).
	for _, w := range []int64{2, 3} {
		searchWindow = w
		got, err := r.Log(bg, vcs.LogQuery{Search: "needle", Limit: 50})
		if err != nil {
			t.Fatalf("window %d: search failed at an older window: %v", w, err)
		}
		if len(got) != 4 || got[3].Subject != "needle: new folder" {
			t.Fatalf("window %d: got %d results: %+v", w, len(got), got)
		}
	}
}

// A path missing at the newest revision itself (first window) is an error, not "no matches".
func TestLogSearchFirstWindowErrorSurfaces(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "1\n")
	commitAll(t, f.wc, "needle one")
	rec := &recorder{inner: f.repo.exec, fail: func(args []string) error {
		for _, a := range args {
			if strings.HasPrefix(a, "--search=") {
				return &execx.CmdError{Stderr: "svn: E195012: Unable to find repository location for 'x' in revision 2"}
			}
		}
		return nil
	}}
	f.repo.exec = rec
	if _, err := f.repo.Log(bg, vcs.LogQuery{Search: "needle"}); err == nil {
		t.Fatal("first-window path-missing error was swallowed")
	}
}
