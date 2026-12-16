package svn

import (
	"slices"
	"testing"

	"sourcehub/internal/vcs"
)

func kindOf(t *testing.T, r *Repo, path string) vcs.ChangeKind {
	t.Helper()
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Unstaged {
		if c.Path == path {
			return c.Kind
		}
	}
	return ""
}

func TestSVNUpdateToRevision(t *testing.T) {
	f := newFixture(t)
	for _, c := range []string{"one", "two", "three"} {
		writeFile(t, f.wc, "f.txt", c+"\n")
		commitAll(t, f.wc, c)
	}
	var lines []string
	// Commit's root keeps r1 until an update; update to r3 first, then back to r2.
	if err := f.repo.Update(bg, "", func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.repo.Status(bg); st.HeadShort != "r4" {
		t.Fatalf("HEAD update: %q", st.HeadShort)
	}
	if len(lines) == 0 {
		t.Fatal("no progress lines")
	}
	if err := f.repo.Update(bg, "r3", nil); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.repo.Status(bg); st.HeadShort != "r3" || readFile(t, f.wc, "f.txt") != "two\n" {
		t.Fatalf("after r3: %q %q", st.HeadShort, readFile(t, f.wc, "f.txt"))
	}
	if err := f.repo.Update(bg, "HEAD", nil); err != nil {
		t.Fatal(err)
	}
	if readFile(t, f.wc, "f.txt") != "three\n" {
		t.Fatalf("after HEAD: %q", readFile(t, f.wc, "f.txt"))
	}
	wantErrCode(t, f.repo.Update(bg, "abc", nil), "svn_invalid_revision")
	wantErrCode(t, f.repo.Update(bg, "-1", nil), "svn_invalid_revision")
}

// A revision committed through this Repo must not override a later update to an older one.
func TestSVNUpdateBackwardAfterCommit(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "1\n")
	if err := f.repo.Stage(bg, []string{"f.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Commit(bg, "first", false); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Update(bg, "1", nil); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.repo.Status(bg); st.HeadShort != "r1" {
		t.Fatalf("HeadShort %q", st.HeadShort)
	}
}

func TestSVNUpdateConflictShowsInStatus(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "a\nb\nc\n")
	commitAll(t, f.wc, "base")
	other := f.checkout(t, "other")
	writeFile(t, other, "f.txt", "a\nTHEIRS\nc\n")
	sv(t, other, "commit", "-m", "theirs")
	writeFile(t, f.wc, "f.txt", "a\nMINE\nc\n")
	if err := f.repo.Update(bg, "", nil); err != nil {
		t.Fatalf("a conflict is not an error: %v", err)
	}
	if k := kindOf(t, f.repo, "f.txt"); k != vcs.Conflicted {
		t.Fatalf("kind %q, want conflicted", k)
	}
	sides, err := f.repo.ConflictSides(bg, "f.txt")
	if err != nil || sides.Operation != "update" {
		t.Fatalf("sides %+v %v", sides, err)
	}
}

func TestSVNAddDeleteMove(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "keep.txt", "k\n")
	writeFile(t, f.wc, "old.txt", "o\n")
	writeFile(t, f.wc, "gone.txt", "g\n")
	commitAll(t, f.wc, "base")
	r := f.repo

	// Add: with parents; a path with "@" in its name.
	writeFile(t, f.wc, "new/deep/n.txt", "n\n")
	writeFile(t, f.wc, "at@x.txt", "a\n")
	if err := r.Add(bg, []string{"new/deep/n.txt", "at@x.txt"}); err != nil {
		t.Fatal(err)
	}
	if k := kindOf(t, r, "new/deep/n.txt"); k != vcs.Added {
		t.Fatalf("n.txt %q", k)
	}
	if k := kindOf(t, r, "at@x.txt"); k != vcs.Added {
		t.Fatalf("at@x.txt %q", k)
	}

	// Delete removes the file from disk.
	if err := r.Remove(bg, []string{"gone.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if exists(f.wc, "gone.txt") || kindOf(t, r, "gone.txt") != vcs.Deleted {
		t.Fatal("gone.txt not deleted")
	}

	// Move into a new folder, keeping history (reported as renamed).
	if err := r.Move(bg, "old.txt", "moved/dir/new.txt"); err != nil {
		t.Fatal(err)
	}
	if exists(f.wc, "old.txt") || readFile(t, f.wc, "moved/dir/new.txt") != "o\n" {
		t.Fatal("not moved")
	}
	if k := kindOf(t, r, "moved/dir/new.txt"); k != vcs.Renamed && k != vcs.Added {
		st, _ := r.Status(bg)
		t.Fatalf("moved kind %q: %+v", k, st.Unstaged)
	}
	// Move an unversioned file: plain rename.
	writeFile(t, f.wc, "loose.txt", "l\n")
	if err := r.Move(bg, "loose.txt", "sub/loose2.txt"); err != nil {
		t.Fatal(err)
	}
	if exists(f.wc, "loose.txt") || !exists(f.wc, "sub/loose2.txt") {
		t.Fatal("loose not renamed")
	}
	// Target validation.
	wantErrCode(t, r.Move(bg, "keep.txt", ""), "move_target_empty")
	wantErrCode(t, r.Move(bg, "keep.txt", "moved/dir/new.txt"), "move_target_exists")
	wantErrCode(t, r.Move(bg, "keep.txt", "../out.txt"), "path_outside_repo")
	wantErrCode(t, r.Move(bg, "keep.txt", ".svn/x"), "path_in_admin_dir")
	wantErrCode(t, r.Move(bg, "nope.txt", "x.txt"), "move_source_missing")
	wantErrCode(t, r.Move(bg, "keep.txt", "keep.txt"), "move_same_path")
	wantErrCode(t, r.Move(bg, "moved", "moved/inner"), "move_into_self")
	wantErrCode(t, r.Move(bg, "keep.txt", "/abs.txt"), "invalid_path")
}

func TestSVNRemoveKeepLocal(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "a\n")
	writeFile(t, f.wc, "d/b.txt", "b\n")
	commitAll(t, f.wc, "base")
	writeFile(t, f.wc, "a.txt", "modified locally\n") // --force: local edits don't block
	if err := f.repo.Remove(bg, []string{"a.txt", "d"}, true); err != nil {
		t.Fatal(err)
	}
	if !exists(f.wc, "a.txt") || !exists(f.wc, "d/b.txt") {
		t.Fatal("keep-local removed files from disk")
	}
	if k := kindOf(t, f.repo, "a.txt"); k != vcs.Deleted {
		t.Fatalf("a.txt %q", k)
	}
	st, _ := f.repo.Status(bg)
	var paths []string
	for _, c := range st.Unstaged {
		paths = append(paths, string(c.Kind)+":"+c.Path)
	}
	if !slices.Contains(paths, "deleted:d/b.txt") && !slices.Contains(paths, "deleted:d") {
		t.Fatalf("d not scheduled for delete: %v", paths)
	}
}

// A file named like an option must never be parsed as one, by write or read commands.
func TestSVNLeadingDashPaths(t *testing.T) {
	f := newFixture(t)
	r := f.repo
	names := []string{"-r", "--force", "-m"}
	for _, n := range names {
		writeFile(t, f.wc, n, "v1 "+n+"\n")
	}
	if err := r.Add(bg, names); err != nil {
		t.Fatalf("add: %v", err)
	}
	for _, n := range names {
		if k := kindOf(t, r, n); k != vcs.Added {
			t.Fatalf("%s: %q after add", n, k)
		}
	}
	if err := r.Stage(bg, names); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(bg, "dash files", false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	// Read command: the diff of a modified dash-named file (info/cat/propget).
	writeFile(t, f.wc, "-r", "v2\n")
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "-r"})
	if err != nil || d.Old != "v1 -r\n" || d.New != "v2\n" {
		t.Fatalf("diff %+v %v", d, err)
	}
	if bl, err := r.Blame(bg, "--force", ""); err != nil || len(bl) != 1 {
		t.Fatalf("blame %v %v", bl, err)
	}
	if err := r.Move(bg, "-r", "--renamed"); err != nil {
		t.Fatalf("move: %v", err)
	}
	if !exists(f.wc, "--renamed") || exists(f.wc, "-r") {
		t.Fatal("not renamed")
	}
	if k := kindOf(t, r, "--renamed"); k != vcs.Renamed && k != vcs.Added {
		t.Fatalf("--renamed %q: moved by svn, not by a disk rename", k) // untracked = fallback ran
	}
	if err := r.Move(bg, "--renamed", "-r"); err != nil {
		t.Fatalf("move back: %v", err)
	}
	if err := r.Remove(bg, []string{"-m", "--force"}, false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if exists(f.wc, "-m") || exists(f.wc, "--force") {
		t.Fatal("not deleted")
	}
	if k := kindOf(t, r, "-m"); k != vcs.Deleted {
		t.Fatalf("-m %q", k)
	}
}

// "@" in names is literal on both sides of a move (the destination is never read as a peg).
func TestSVNMoveNamesWithAt(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a@b.txt", "x\n")
	writeFile(t, f.wc, "plain.txt", "y\n")
	commitAll(t, f.wc, "base")
	r := f.repo
	for _, mv := range [][2]string{{"a@b.txt", "c@d.txt"}, {"c@d.txt", "e@"}, {"plain.txt", "p@q/r@s.txt"}, {"e@", "plain2.txt"}} {
		if err := r.Move(bg, mv[0], mv[1]); err != nil {
			t.Fatalf("%v: %v", mv, err)
		}
		if k := kindOf(t, r, mv[1]); k != vcs.Renamed && k != vcs.Added {
			t.Fatalf("%v: kind %q (disk rename fallback?)", mv, k)
		}
	}
}
