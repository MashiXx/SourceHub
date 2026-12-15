package git

import (
	"os"
	"path/filepath"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// TestDiscardRefusesSymlinkedAncestor: a path whose parent directory is a
// symlink to somewhere outside the repo must not be deleted through the link.
func TestDiscardRefusesSymlinkedAncestor(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	dir := filepath.Join(parent, "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir)("init", "-q", "-b", "main")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	r := openTest(t, dir)
	err := r.Discard(bg, []vcs.FileChange{{Path: "link/precious.txt", Kind: vcs.Untracked}})
	if err == nil {
		t.Fatal("Discard through a symlinked directory succeeded")
	}
	if c := apperr.Code(err); c != "discard_link" && c != "discard_not_untracked" {
		t.Fatalf("err = %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
}

// TestDiscardRemovesUntrackedSymlinkOnly: discarding an untracked symlink
// removes the link, never what it points to.
func TestDiscardRemovesUntrackedSymlinkOnly(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	dir := filepath.Join(parent, "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := gitIn(t, dir)
	run("init", "-q", "-b", "main")
	run("config", "core.symlinks", "true")
	if err := os.Symlink(filepath.Join(outside, "precious.txt"), filepath.Join(dir, "flink")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	r := openTest(t, dir)
	if err := r.Discard(bg, []vcs.FileChange{{Path: "flink", Kind: vcs.Untracked}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "flink")); !os.IsNotExist(err) {
		t.Fatalf("link still there: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
}

// TestRemoveTreeDoesNotFollowLinks: removeTree deletes a directory containing a
// symlink to an outside directory without touching the outside files.
func TestRemoveTreeDoesNotFollowLinks(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	victim := filepath.Join(parent, "victim")
	writeFile(t, victim, "sub/a.txt", "a\n")
	if err := os.Symlink(outside, filepath.Join(victim, "sub", "link")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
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
