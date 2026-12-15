//go:build windows

package git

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

// git status recurses into junctions, so a file outside the repo shows up as
// untracked "build/link/precious.txt". Discarding it must not follow the junction.
func TestDiscardRefusesJunctionAncestor(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	dir := filepath.Join(parent, "repo")
	writeFile(t, dir, "build/a.txt", "a\n")
	gitIn(t, dir)("init", "-q", "-b", "main")
	mklinkJunction(t, filepath.Join(dir, "build", "link"), outside)

	r := openTest(t, dir)
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	err = r.Discard(bg, st.Unstaged)
	if apperr.Code(err) != "discard_link" {
		t.Fatalf("Discard(%v) err = %v, want discard_link", st.Unstaged, err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
	// Discarding just the junction path itself is not allowed to empty the target either.
	_ = r.Discard(bg, []vcs.FileChange{{Path: "build/link", Kind: vcs.Untracked}})
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file after link discard = %q, %v", b, err)
	}
}

// removeTree on a directory with a junction inside removes the junction as a
// link without descending into it.
func TestRemoveTreeDoesNotFollowJunction(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	victim := filepath.Join(parent, "victim")
	writeFile(t, victim, "a.txt", "a\n")
	mklinkJunction(t, filepath.Join(victim, "j"), outside)

	if err := removeTree(victim); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(victim); !os.IsNotExist(err) {
		t.Fatalf("victim still there: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
}

func TestIsLinkJunction(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, "t")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(parent, "j")
	mklinkJunction(t, j, target)
	if ok, err := isLink(j); err != nil || !ok {
		t.Fatalf("isLink(junction) = %v, %v", ok, err)
	}
	if ok, err := isLink(target); err != nil || ok {
		t.Fatalf("isLink(dir) = %v, %v", ok, err)
	}
}
