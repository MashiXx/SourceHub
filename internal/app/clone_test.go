package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sourcehub/internal/apperr"
	"strings"
	"testing"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@e.c", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@e.c")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func cloneSource(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	src := t.TempDir()
	gitCmd(t, src, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, src, "add", "-A")
	gitCmd(t, src, "commit", "-q", "-m", "first")
	return src
}

// waitDone returns the first op:done event, skipping progress.
func waitDone(t *testing.T, rec *recorder) OpDone {
	t.Helper()
	for {
		e := rec.next(t)
		if e.name == EventOpDone {
			return e.data.(OpDone)
		}
	}
}

func TestStartCloneOpensRepo(t *testing.T) {
	src := cloneSource(t)
	a, rec, _, _ := newTestApp(t)
	dst := filepath.Join(t.TempDir(), "copy")
	id := a.StartClone(src, dst, false)
	if id == "" {
		t.Fatal("no op id")
	}
	d := waitDone(t, rec)
	if d.OpID != id || d.Kind != "clone" || d.RepoID != "" || d.Error != "" || d.Repo == nil {
		t.Fatalf("done = %+v", d)
	}
	if !strings.EqualFold(filepath.Clean(d.Repo.Root), filepath.Clean(dst)) {
		t.Fatalf("root = %q, want %q", d.Repo.Root, dst)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestStartCloneNonEmptyDir(t *testing.T) {
	src := cloneSource(t)
	a, rec, _, _ := newTestApp(t)
	dst := t.TempDir()
	_ = os.WriteFile(filepath.Join(dst, "x"), []byte("1"), 0o644)
	a.StartClone(src, dst, false)
	d := waitDone(t, rec)
	var e struct{ Code string }
	if err := json.Unmarshal([]byte(d.Error), &e); err != nil || e.Code != "dir_not_empty" || d.Repo != nil {
		t.Fatalf("done = %+v", d)
	}
}

func TestStartCloneOneAtATimeAndCancel(t *testing.T) {
	src := cloneSource(t)
	a, rec, _, _ := newTestApp(t)
	// Occupy the clone slot with a blocking op.
	started := make(chan struct{})
	id := a.startRepoless("clone", func(ctx context.Context, p func(string)) (*RepoInfo, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	<-started
	if second := a.StartClone(src, filepath.Join(t.TempDir(), "x"), false); second != "" {
		t.Fatalf("second clone started: %q", second)
	}
	a.CancelClone()
	d := waitDone(t, rec)
	if d.OpID != id || d.Error != "canceled" {
		t.Fatalf("done = %+v", d)
	}
	if a.StartClone(src, filepath.Join(t.TempDir(), "y"), false) == "" {
		t.Fatal("slot not freed")
	}
	waitDone(t, rec)
}

func TestInitRepoOpensRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	a, _, _, _ := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "new")
	info, err := a.InitRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(filepath.Clean(info.Root), filepath.Clean(dir)) {
		t.Fatalf("root = %q", info.Root)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InitRepo(dir); err == nil || !strings.Contains(err.Error(), "already_repo") {
		t.Fatalf("second init: %v", err)
	}
}

func TestCloneCleanupFailureSurvivesCancel(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	started := make(chan struct{})
	a.startRepoless("clone", func(ctx context.Context, p func(string)) (*RepoInfo, error) {
		close(started)
		<-ctx.Done()
		return nil, apperr.Wrap("clone_cleanup_failed", ctx.Err(), "path", `D:\x\y`)
	})
	<-started
	a.CancelClone()
	d := waitDone(t, rec)
	if d.Error == "canceled" || !strings.Contains(d.Error, "clone_cleanup_failed") || !strings.Contains(d.Error, "y") {
		t.Fatalf("done = %+v", d)
	}
}
