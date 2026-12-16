package svn

import (
	"os"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// seed commits a.txt/b.txt to trunk and updates the WC so it is not mixed-revision.
func (f *fixture) seed(t *testing.T) {
	t.Helper()
	writeFile(t, f.wc, "a.txt", "one\ntwo\nthree\n")
	writeFile(t, f.wc, "b.txt", "bee\n")
	commitAll(t, f.wc, "seed")
	sv(t, f.wc, "update")
}

func statusOf(t *testing.T, r *Repo) vcs.Status {
	t.Helper()
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSVNCopyBranch(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	l, err := f.repo.Layout(bg)
	if err != nil || !l.Standard || l.Kind != "trunk" || l.BranchesURL != f.url+"/branches" || l.TagsURL != f.url+"/tags" {
		t.Fatalf("layout = %+v, %v", l, err)
	}
	if err := f.repo.SVNBranchTag(bg, l.URL+"@"+"2", f.url+"/branches/feat x", "  "); err == nil || apperr.Code(err) != "empty_commit_message" {
		t.Fatalf("empty message: %v", err)
	}
	if err := f.repo.SVNBranchTag(bg, l.URL+"@2", f.url+"/branches/feat x", "make branch"); err != nil {
		t.Fatal(err)
	}
	out := sv(t, "", "list", f.url+"/branches/feat%20x")
	if !strings.Contains(out, "a.txt") {
		t.Fatalf("branch content: %s", out)
	}
	err = f.repo.SVNBranchTag(bg, l.URL, f.url+"/branches/feat x", "again")
	if apperr.Code(err) != "svn_dest_exists" {
		t.Fatalf("existing destination: %v", err)
	}
	if err := f.repo.SVNBranchTag(bg, "-r", f.url+"/tags/t", "m"); apperr.Code(err) != "svn_invalid_url" {
		t.Fatalf("option-like URL: %v", err)
	}
	if err := f.repo.SVNBranchTag(bg, "^/trunk", "^/tags/v1", "tag it"); err != nil {
		t.Fatal(err)
	}
	bs, err := f.repo.Branches(bg)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range bs {
		names = append(names, b.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "feat x") || !strings.Contains(strings.Join(names, ","), "v1") {
		t.Fatalf("branches = %v", names)
	}
}

func TestSVNSwitch(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := f.repo.SVNBranchTag(bg, "^/trunk", "^/branches/b1", "b1"); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Switch(bg, f.url+"/branches/b1", "", nil); err != nil {
		t.Fatal(err)
	}
	st := statusOf(t, f.repo)
	if st.Branch != "b1" {
		t.Fatalf("branch = %q", st.Branch)
	}
	if err := f.repo.Switch(bg, "^/trunk", "", nil); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, f.repo); st.Branch != "trunk" {
		t.Fatalf("branch = %q", st.Branch)
	}
	if err := f.repo.Switch(bg, "--force", "", nil); apperr.Code(err) != "svn_invalid_url" {
		t.Fatalf("option-like URL: %v", err)
	}
}

func TestSVNMergeRangeAndAuto(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := f.repo.SVNBranchTag(bg, "^/trunk", "^/branches/b1", "b1"); err != nil {
		t.Fatal(err)
	}
	// Two changes on the branch (r3 = branch copy, r4, r5).
	bw := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b1", bw)
	writeFile(t, bw, "a.txt", "one\ntwo\nthree\nfour\n")
	sv(t, bw, "commit", "-m", "four")
	writeFile(t, bw, "b.txt", "bee\nbee2\n")
	sv(t, bw, "commit", "-m", "bee2")
	sv(t, f.wc, "update")

	// Range 4:4 merges nothing; "-c 4" merges only a.txt.
	ents, err := f.repo.MergeRange(bg, f.url+"/branches/b1", "-c 4", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 || ents[0].Action != "U" || ents[0].Path != "a.txt" {
		t.Fatalf("entries = %+v", ents)
	}
	if got := readFile(t, f.wc, "a.txt"); got != "one\ntwo\nthree\nfour\n" {
		t.Fatalf("a.txt = %q", got)
	}
	if got := readFile(t, f.wc, "b.txt"); got != "bee\n" {
		t.Fatalf("b.txt merged too early: %q", got)
	}
	// Automatic merge picks up the rest (r5).
	ents, err = f.repo.MergeAuto(bg, f.url+"/branches/b1", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, f.wc, "b.txt"); got != "bee\nbee2\n" {
		t.Fatalf("b.txt = %q (entries %+v)", got, ents)
	}
	// Ranges and invalid input.
	if _, err := f.repo.MergeRange(bg, f.url+"/branches/b1", "3:5", true, nil); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "--force", "5-6", "1:2:3", "-c -x"} {
		if _, err := f.repo.MergeRange(bg, f.url+"/branches/b1", bad, true, nil); apperr.Code(err) != "svn_invalid_merge_range" {
			t.Fatalf("revs %q: %v", bad, err)
		}
	}
}

func TestSVNMergeDryRunNoChanges(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := f.repo.SVNBranchTag(bg, "^/trunk", "^/branches/b1", "b1"); err != nil {
		t.Fatal(err)
	}
	bw := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b1", bw)
	writeFile(t, bw, "a.txt", "changed\n")
	writeFile(t, bw, "new.txt", "new\n")
	sv(t, bw, "add", "new.txt")
	sv(t, bw, "commit", "-m", "branch work")
	sv(t, f.wc, "update")
	before := sv(t, f.wc, "status", "--xml") + sv(t, f.wc, "proplist", "-v", ".")
	ents, err := f.repo.MergeAuto(bg, f.url+"/branches/b1", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range ents {
		got[e.Path] = e.Action
	}
	if got["a.txt"] != "U" || got["new.txt"] != "A" {
		t.Fatalf("preview = %+v", ents)
	}
	after := sv(t, f.wc, "status", "--xml") + sv(t, f.wc, "proplist", "-v", ".")
	if before != after {
		t.Fatalf("dry run changed the working copy:\n%s\n---\n%s", before, after)
	}
	if readFile(t, f.wc, "a.txt") != "one\ntwo\nthree\n" || exists(f.wc, "new.txt") {
		t.Fatal("dry run touched files")
	}
	if len(statusOf(t, f.repo).Unstaged) != 0 {
		t.Fatal("status not clean after dry run")
	}
}

func TestSVNLockUnlock(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := f.repo.Lock(bg, []string{"a.txt"}, "editing", false); err != nil {
		t.Fatal(err)
	}
	st := statusOf(t, f.repo)
	if len(st.Locks) != 1 || st.Locks[0].Path != "a.txt" || !st.Locks[0].Mine || st.Locks[0].Owner == "" {
		t.Fatalf("locks = %+v", st.Locks)
	}
	// A lock held by another working copy is refused, and stealing it works.
	other := f.checkout(t, "wc2")
	r2 := openTest(t, other)
	err := r2.Lock(bg, []string{"a.txt"}, "mine", false)
	if apperr.Code(err) != "svn_already_locked" {
		t.Fatalf("second lock: %v", err)
	}
	if err := r2.Lock(bg, []string{"a.txt"}, "steal", true); err != nil {
		t.Fatal(err)
	}
	// The first working copy learns about it with a check for updates.
	if err := f.repo.Fetch(bg, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Unlock(bg, []string{"a.txt"}, false); err != nil {
		t.Logf("unlock of a stolen lock: %v", err) // svn may refuse; not asserted
	}
	if err := r2.Unlock(bg, []string{"a.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if len(statusOf(t, r2).Locks) != 0 {
		t.Fatal("lock still listed after unlock")
	}
	// Force-unlock a lock held by the other working copy.
	if err := r2.Lock(bg, []string{"b.txt"}, "", false); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Unlock(bg, []string{"b.txt"}, true); err != nil {
		t.Fatal(err)
	}
	// A locked, modified file carries its owner.
	if err := f.repo.Lock(bg, []string{"a.txt"}, "", false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.wc, "a.txt", "edited\n")
	st = statusOf(t, f.repo)
	if len(st.Unstaged) != 1 || st.Unstaged[0].LockOwner == "" {
		t.Fatalf("unstaged = %+v", st.Unstaged)
	}
	if err := f.repo.Lock(bg, []string{"../x"}, "", false); err == nil {
		t.Fatal("path outside the working copy accepted")
	}
}

func TestSVNChangelistStatus(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	writeFile(t, f.wc, "a.txt", "A2\n")
	writeFile(t, f.wc, "b.txt", "B2\n")
	if err := f.repo.ChangelistAdd(bg, "feature one", []string{"a.txt", "b.txt"}); err != nil {
		t.Fatal(err)
	}
	st := statusOf(t, f.repo)
	if len(st.Unstaged) != 2 || st.Unstaged[0].Changelist != "feature one" || st.Unstaged[1].Changelist != "feature one" {
		t.Fatalf("unstaged = %+v", st.Unstaged)
	}
	if err := f.repo.ChangelistRemove(bg, []string{"b.txt"}); err != nil {
		t.Fatal(err)
	}
	st = statusOf(t, f.repo)
	got := map[string]string{}
	for _, c := range st.Unstaged {
		got[c.Path] = c.Changelist
	}
	if got["a.txt"] != "feature one" || got["b.txt"] != "" {
		t.Fatalf("after remove: %+v", got)
	}
	if err := f.repo.ChangelistAdd(bg, "-bad", []string{"a.txt"}); apperr.Code(err) != "svn_invalid_changelist" {
		t.Fatalf("bad name: %v", err)
	}
	// Commit through a selected changelist group.
	if err := f.repo.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Commit(bg, "cl commit", false); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, f.repo); len(st.Unstaged) != 1 || st.Unstaged[0].Path != "b.txt" {
		t.Fatalf("after commit: %+v", st.Unstaged)
	}
}

func TestSVNPropertiesRoundTrip(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	val := "-leading dash\nsecond line\n"
	if err := f.repo.SetProperty(bg, "a.txt", "svn:eol-style", "native"); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.SetProperty(bg, "a.txt", "my:note", val); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.SetProperty(bg, "", "svn:externals", "ext1 "+f.url+"/branches\n"); err != nil {
		t.Fatal(err)
	}
	props, err := f.repo.Properties(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if props["svn:eol-style"] != "native" || props["my:note"] != val {
		t.Fatalf("props = %q", props)
	}
	root, err := f.repo.Properties(bg, ".")
	if err != nil || !strings.HasPrefix(root["svn:externals"], "ext1 ") {
		t.Fatalf("root props = %q, %v", root, err)
	}
	if err := f.repo.DeleteProperty(bg, "a.txt", "my:note"); err != nil {
		t.Fatal(err)
	}
	if props, _ = f.repo.Properties(bg, "a.txt"); len(props) != 1 {
		t.Fatalf("after delete: %q", props)
	}
	for _, bad := range []string{"-x", "a b", "", "x\ny"} {
		if err := f.repo.SetProperty(bg, "a.txt", bad, "v"); apperr.Code(err) != "svn_invalid_property" {
			t.Fatalf("name %q: %v", bad, err)
		}
	}
	// A file literally named like an option, and with an "@".
	writeFile(t, f.wc, "-r", "x\n")
	writeFile(t, f.wc, "w@e.txt", "x\n")
	sv(t, f.wc, "add", "./-r@", "./w@e.txt@")
	for _, p := range []string{"-r", "w@e.txt"} {
		if err := f.repo.SetProperty(bg, p, "svn:mime-type", "text/plain"); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if props, err = f.repo.Properties(bg, p); err != nil || props["svn:mime-type"] != "text/plain" {
			t.Fatalf("%s: %q, %v", p, props, err)
		}
	}
}

func TestSVNIgnoreHidesUnversioned(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	writeFile(t, f.wc, "junk.log", "x\n")
	writeFile(t, f.wc, "keep.txt", "x\n")
	writeFile(t, f.wc, "sub/deep/tmp.o", "x\n")
	if err := f.repo.Ignore(bg, []string{"junk.log", "sub/deep/tmp.o"}); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range statusOf(t, f.repo).Unstaged {
		paths = append(paths, c.Path)
	}
	got := strings.Join(paths, ",")
	// junk.log is hidden; sub/ (unversioned, holds only the ignored file's top folder) too; the
	// svn:ignore change on the root shows as a property modification.
	if strings.Contains(got, "junk.log") || strings.Contains(got, "tmp.o") || !strings.Contains(got, "keep.txt") {
		t.Fatalf("unstaged = %s", got)
	}
	// Idempotent; keeps existing lines; escapes glob characters.
	writeFile(t, f.wc, "we[ird].txt", "x\n")
	if err := f.repo.Ignore(bg, []string{"junk.log", "we[ird].txt"}); err != nil {
		t.Fatal(err)
	}
	props, _ := f.repo.Properties(bg, ".")
	if lines := strings.Split(strings.TrimSpace(props["svn:ignore"]), "\n"); len(lines) != 3 || lines[0] != "junk.log" || lines[1] != "sub" && lines[2] != "sub" {
		t.Fatalf("svn:ignore = %q", props["svn:ignore"])
	}
	if !strings.Contains(props["svn:ignore"], `we\[ird\].txt`) {
		t.Fatalf("not escaped: %q", props["svn:ignore"])
	}
}

// A merge with a property-only change and a tree conflict (deleted on the
// branch, modified on trunk): both appear in the dry-run preview and in the
// real merge result.
func TestSVNMergePropAndTreeConflict(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := f.repo.SVNBranchTag(bg, "^/trunk", "^/branches/b1", "b1"); err != nil {
		t.Fatal(err)
	}
	bw := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b1", bw)
	sv(t, bw, "propset", "foo", "bar", "a.txt")
	sv(t, bw, "delete", "b.txt")
	sv(t, bw, "commit", "-m", "branch")
	writeFile(t, f.wc, "b.txt", "bee\nmore\n")
	sv(t, f.wc, "commit", "-m", "trunk edit")
	sv(t, f.wc, "update")
	check := func(ents []vcs.MergeEntry) {
		t.Helper()
		got := map[string]vcs.MergeEntry{}
		for _, e := range ents {
			got[e.Path] = e
		}
		if len(ents) != 2 || got["a.txt"].Action != "U" || got["b.txt"].Action != "C" {
			t.Fatalf("entries = %+v", ents)
		}
	}
	before := sv(t, f.wc, "status", "--xml")
	ents, err := f.repo.MergeAuto(bg, f.url+"/branches/b1", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(ents)
	if sv(t, f.wc, "status", "--xml") != before {
		t.Fatal("dry run changed the working copy")
	}
	ents, err = f.repo.MergeAuto(bg, f.url+"/branches/b1", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(ents)
	if st := statusOf(t, f.repo); len(st.Unstaged) == 0 {
		t.Fatal("conflict not in status")
	}
}

func TestParseMergeColumns(t *testing.T) {
	out := "--- Merging r3 through r5 into '.':\n   C b.txt\n U   a.txt\nU    c.txt\n--- Recording mergeinfo for merge of r3 through r5 into '.':\n U   .\nSummary of conflicts:\n  Tree conflicts: 1\n"
	got := parseMerge(out)
	want := []vcs.MergeEntry{{Action: "C", Path: "b.txt"}, {Action: "U", Path: "a.txt"}, {Action: "U", Path: "c.txt"}}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("got %+v", got)
	}
}

// Values svn can't print as XML text come base64-encoded; they are decoded,
// and non-UTF-8 ones are reported read-only.
func TestSVNPropertiesBase64(t *testing.T) {
	f := newFixture(t)
	f.seed(t)
	if err := os.WriteFile(f.wc+"/val.bin", []byte("\x01ctl\x02"), 0o644); err != nil {
		t.Fatal(err)
	}
	sv(t, f.wc, "propset", "my:ctl", "-F", f.wc+"/val.bin", "a.txt")
	if err := os.WriteFile(f.wc+"/bad.bin", []byte{0xff, 0xfe, 'z'}, 0o644); err != nil {
		t.Fatal(err)
	}
	sv(t, f.wc, "propset", "my:bad", "-F", f.wc+"/bad.bin", "a.txt")
	props, ro, err := f.repo.PropertiesEx(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if props["my:ctl"] != "\x01ctl\x02" {
		t.Fatalf("my:ctl = %q", props["my:ctl"])
	}
	if len(ro) != 1 || ro[0] != "my:bad" {
		t.Fatalf("readOnly = %v", ro)
	}
}
