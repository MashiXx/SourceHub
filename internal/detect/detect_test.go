package detect

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"sourcehub/internal/vcs"
)

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDetectGitDir(t *testing.T) {
	tmp := t.TempDir()
	mkdir(t, filepath.Join(tmp, ".git"))
	mkdir(t, filepath.Join(tmp, "a", "b"))
	r, err := Detect(filepath.Join(tmp, "a", "b"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Root != filepath.Clean(tmp) || r.Kind != vcs.KindGit || r.Ambiguous {
		t.Fatalf("got %+v", r)
	}
}

func TestDetectGitFile(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, ".git"), []byte("gitdir: ../x/.git/worktrees/w\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Detect(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if r.Root != filepath.Clean(tmp) || r.Kind != vcs.KindGit {
		t.Fatalf("got %+v", r)
	}
}

func TestDetectNearestWins(t *testing.T) {
	tmp := t.TempDir()
	mkdir(t, filepath.Join(tmp, ".svn"))
	mkdir(t, filepath.Join(tmp, "sub", ".git"))
	mkdir(t, filepath.Join(tmp, "sub", "x"))
	r, err := Detect(filepath.Join(tmp, "sub", "x"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Root != filepath.Join(tmp, "sub") || r.Kind != vcs.KindGit || r.Ambiguous {
		t.Fatalf("got %+v", r)
	}
	r, err = Detect(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if r.Root != filepath.Clean(tmp) || r.Kind != vcs.KindSVN {
		t.Fatalf("got %+v", r)
	}
}

func TestDetectSameLevelAmbiguous(t *testing.T) {
	tmp := t.TempDir()
	mkdir(t, filepath.Join(tmp, ".svn"))
	mkdir(t, filepath.Join(tmp, ".git"))
	r, err := Detect(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Ambiguous || r.Kind != vcs.KindGit || r.Root != filepath.Clean(tmp) {
		t.Fatalf("got %+v", r)
	}
}

func TestDetectNone(t *testing.T) {
	tmp := t.TempDir()
	mkdir(t, filepath.Join(tmp, "a"))
	_, err := Detect(filepath.Join(tmp, "a"))
	if !errors.Is(err, ErrNotRepo) {
		t.Fatalf("err = %v", err)
	}
}
