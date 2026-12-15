//go:build windows

package fsx

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func mklinkJunction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("mklink /J failed: %v\n%s", err, out)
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
	if ok, err := IsLink(j); err != nil || !ok {
		t.Fatalf("IsLink(junction) = %v, %v", ok, err)
	}
	if ok, err := IsLink(target); err != nil || ok {
		t.Fatalf("IsLink(dir) = %v, %v", ok, err)
	}
}

// A junction nested two levels down is removed as a link; its target survives.
func TestRemoveTreeNestedJunction(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	victim := filepath.Join(parent, "victim")
	writeFile(t, victim, "a/b/x.txt", "x\n")
	mklinkJunction(t, filepath.Join(victim, "a", "b", "j"), outside)
	if ok, err := HasLinkParent(victim, "a/b/j/precious.txt"); err != nil || !ok {
		t.Fatalf("HasLinkParent through junction = %v, %v", ok, err)
	}
	if ok, err := HasLinkParent(victim, "a/b/j"); err != nil || ok {
		t.Fatalf("HasLinkParent of the junction itself = %v, %v", ok, err)
	}
	if err := RemoveTree(victim); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(victim); !os.IsNotExist(err) {
		t.Fatalf("victim still there: %v", err)
	}
	mustKeep(t, outside)
}

// Removing the junction itself never empties its target.
func TestRemoveTreeJunctionItself(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	j := filepath.Join(parent, "j")
	mklinkJunction(t, j, outside)
	if err := RemoveTree(j); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(j); !os.IsNotExist(err) {
		t.Fatalf("junction still there: %v", err)
	}
	mustKeep(t, outside)
}
