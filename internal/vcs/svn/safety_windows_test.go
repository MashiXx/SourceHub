//go:build windows

package svn

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func mklinkJunction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("mklink /J failed: %v\n%s", err, out)
	}
}

func keepOutside(t *testing.T, outside string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
}

func outsideDir(t *testing.T, f *fixture) string {
	t.Helper()
	o := filepath.Join(f.dir, "outside")
	writeFile(t, o, "precious.txt", "keep\n")
	return o
}

// Review item 1: an unversioned directory holding a junction (or being one)
// is never committed.
func TestCommitRefusesJunction(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	outside := outsideDir(t, f)
	writeFile(t, f.wc, "jdir/a.txt", "a\n")
	mklinkJunction(t, filepath.Join(f.wc, "jdir", "sub"), outside)
	mklinkJunction(t, filepath.Join(f.wc, "jtop"), outside)
	st := mustStatus(t, f.repo)
	for _, p := range []string{"jdir", "jtop"} {
		if c, ok := find(st.Unstaged, p); !ok || c.Kind != vcs.Untracked {
			t.Fatalf("%s should be one untracked entry: %+v", p, st.Unstaged)
		}
	}
	expectRefused(t, f, "svn_commit_unsafe_dir", []string{"jdir"}, "jdir")
	// (svn status on a junction itself reports W155007, so only "nothing ran" is checked.)
	expectRefused(t, f, "svn_commit_unsafe_dir", []string{"jtop"})
	keepOutside(t, outside)
}

// Review item 3: discarding an unversioned directory removes a junction
// inside it (at any depth) as a link, never the junction's target.
func TestDiscardJunctionInsideUnversionedDir(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	outside := outsideDir(t, f)
	writeFile(t, f.wc, "u/a.txt", "a\n")
	writeFile(t, f.wc, "u/x/y/b.txt", "b\n")
	mklinkJunction(t, filepath.Join(f.wc, "u", "j"), outside)
	mklinkJunction(t, filepath.Join(f.wc, "u", "x", "y", "deep"), outside)
	if err := f.repo.Discard(bg, []vcs.FileChange{{Path: "u", Kind: vcs.Untracked}}); err != nil {
		t.Fatal(err)
	}
	if exists(f.wc, "u") {
		t.Fatal("u not removed")
	}
	keepOutside(t, outside)
}

// A target whose parent is a junction is refused (discard_link).
func TestDiscardRefusesJunctionParent(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	outside := outsideDir(t, f)
	writeFile(t, f.wc, "p/q.txt", "q\n")
	mklinkJunction(t, filepath.Join(f.wc, "p", "j"), outside)
	for _, rel := range []string{"p/j/precious.txt", "p/j/sub/x"} {
		err := f.repo.Discard(bg, []vcs.FileChange{{Path: rel, Kind: vcs.Untracked}})
		if apperr.Code(err) != "discard_link" {
			t.Fatalf("%s: err %v", rel, err)
		}
	}
	keepOutside(t, outside)
	// The junction is not a status entry of its own (p is listed as one
	// collapsed entry), so discarding it by name is refused too.
	if err := f.repo.Discard(bg, []vcs.FileChange{{Path: "p/j", Kind: vcs.Untracked}}); apperr.Code(err) != "discard_not_untracked" {
		t.Fatalf("p/j: %v", err)
	}
	// Discarding p removes the junction as a link.
	if err := f.repo.Discard(bg, []vcs.FileChange{{Path: "p", Kind: vcs.Untracked}}); err != nil {
		t.Fatal(err)
	}
	if exists(f.wc, "p") {
		t.Fatal("p not removed")
	}
	keepOutside(t, outside)
}

// The link checks are repeated right before deleting: a directory swapped for
// a junction while the revert runs is caught.
func TestDiscardRevalidatesAfterRevert(t *testing.T) {
	f := newFixture(t)
	base(t, f)
	outside := outsideDir(t, f)
	writeFile(t, outside, "u/precious.txt", "keep\n")
	writeFile(t, f.wc, "a.txt", "changed\n")
	writeFile(t, f.wc, "w/u/precious.txt", "mine\n")
	r := f.repo
	rec := &recorder{inner: r.exec}
	rec.hook = func(args []string) {
		if args[0] == "revert" { // swap w for a junction to outside
			if err := os.Rename(filepath.Join(f.wc, "w"), filepath.Join(f.dir, "w-moved")); err != nil {
				t.Error(err)
				return
			}
			mklinkJunction(t, filepath.Join(f.wc, "w"), outside)
		}
	}
	r.exec = rec
	err := r.Discard(bg, []vcs.FileChange{
		{Path: "a.txt", Kind: vcs.Modified},
		{Path: "w/u/precious.txt", Kind: vcs.Untracked},
	})
	if apperr.Code(err) != "discard_link" {
		t.Fatalf("err %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "u", "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("deleted through the swapped-in junction: %q %v", b, err)
	}
	if readFile(t, f.wc, "a.txt") != "a\n" {
		t.Fatal("revert did not run")
	}
}
