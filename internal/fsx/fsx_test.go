package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustKeep(t *testing.T, outside string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(outside, "precious.txt")); err != nil || string(b) != "keep\n" {
		t.Fatalf("outside file = %q, %v", b, err)
	}
}

func TestRemoveTreePlain(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "v/a/b/c.txt", "x")
	writeFile(t, d, "v/d.txt", "x")
	if err := RemoveTree(filepath.Join(d, "v")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(d, "v")); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	if err := RemoveTree(filepath.Join(d, "missing")); err != nil {
		t.Fatalf("missing: %v", err)
	}
	writeFile(t, d, "f.txt", "x")
	if err := RemoveTree(filepath.Join(d, "f.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveTreeSymlink(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside")
	writeFile(t, outside, "precious.txt", "keep\n")
	victim := filepath.Join(parent, "victim")
	writeFile(t, victim, "sub/a.txt", "a\n")
	if err := os.Symlink(outside, filepath.Join(victim, "sub", "link")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	if ok, err := IsLink(filepath.Join(victim, "sub", "link")); err != nil || !ok {
		t.Fatalf("IsLink(symlink) = %v, %v", ok, err)
	}
	if ok, err := HasLinkParent(victim, "sub/link/precious.txt"); err != nil || !ok {
		t.Fatalf("HasLinkParent = %v, %v", ok, err)
	}
	if err := RemoveTree(victim); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(victim); !os.IsNotExist(err) {
		t.Fatalf("victim still there: %v", err)
	}
	mustKeep(t, outside)
}

func TestHasLinkParentPlain(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "a/b/c.txt", "x")
	for _, rel := range []string{"a/b/c.txt", "a/b", "a", "gone/x/y.txt", `a\b\c.txt`} {
		if ok, err := HasLinkParent(d, rel); err != nil || ok {
			t.Errorf("%s: %v, %v", rel, ok, err)
		}
	}
	if ok, err := IsLink(filepath.Join(d, "a")); err != nil || ok {
		t.Fatalf("IsLink(dir) = %v, %v", ok, err)
	}
	if _, err := IsLink(filepath.Join(d, "nope")); !os.IsNotExist(err) {
		t.Fatalf("IsLink(missing) err = %v", err)
	}
}
