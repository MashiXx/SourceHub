package fsx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReplaceTextWritesWhenExpected(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "sub/a.txt", "old\n")
	p := filepath.Join(d, "sub", "a.txt")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := ReplaceText(context.Background(), d, "sub/a.txt", "old\n", "new\n", 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "new\n" {
		t.Fatalf("content %q", b)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o755 {
			t.Fatalf("mode not kept: %v", fi.Mode())
		}
	}
	// No temp file left behind.
	es, _ := os.ReadDir(filepath.Join(d, "sub"))
	if len(es) != 1 {
		t.Fatalf("dir entries %v", es)
	}
}

func TestReplaceTextRefusesStale(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "a.txt", "changed\n")
	err := ReplaceText(context.Background(), d, "a.txt", "old\n", "new\n", 0o644)
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("err = %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "a.txt"))
	if string(b) != "changed\n" {
		t.Fatalf("file overwritten: %q", b)
	}
	// Missing file with non-empty expected: changed too.
	if err := ReplaceText(context.Background(), d, "gone.txt", "x", "y", 0o644); !errors.Is(err, ErrChanged) {
		t.Fatalf("missing: %v", err)
	}
}

func TestReplaceTextCreatesMissing(t *testing.T) {
	d := t.TempDir()
	if err := ReplaceText(context.Background(), d, "n/new.txt", "", "hi\n", 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "n", "new.txt"))
	if string(b) != "hi\n" {
		t.Fatalf("content %q", b)
	}
}

func TestReplaceTextRefusesNonUTF8AndNonRegular(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "bin.txt", "\xff\xfe")
	if err := ReplaceText(context.Background(), d, "bin.txt", "\xff\xfe", "x", 0o644); !errors.Is(err, ErrNotUTF8) {
		t.Fatalf("non-utf8: %v", err)
	}
	if err := os.Mkdir(filepath.Join(d, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceText(context.Background(), d, "dir", "", "x", 0o644); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("dir: %v", err)
	}
}

func TestReplaceTextRefusesLinkParent(t *testing.T) {
	d := t.TempDir()
	outside := t.TempDir()
	writeFile(t, outside, "precious.txt", "keep\n")
	if err := os.Symlink(outside, filepath.Join(d, "ln")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	err := ReplaceText(context.Background(), d, "ln/precious.txt", "keep\n", "pwned\n", 0o644)
	if !errors.Is(err, ErrLinkParent) {
		t.Fatalf("err = %v", err)
	}
	mustKeep(t, outside)
}

func TestFileHash(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "a.txt", "abc")
	h, err := FileHash(filepath.Join(d, "a.txt"))
	if err != nil || h != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("hash %q %v", h, err)
	}
	if h, err := FileHash(filepath.Join(d, "missing")); err != nil || h != "" {
		t.Fatalf("missing: %q %v", h, err)
	}
}
