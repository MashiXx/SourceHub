package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func stashRepo(t *testing.T) (string, func(args ...string) string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "init")
	return dir, run, openTest(t, dir)
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != code {
		t.Fatalf("want code %s, got %v", code, err)
	}
}

func TestStashSaveListApplyDrop(t *testing.T) {
	dir, run, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "two\n")
	if err := r.StashSave(bg, "my work", false, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\n" {
		t.Fatalf("worktree not cleaned: %q", b)
	}
	list, err := r.StashList(bg)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %v", list, err)
	}
	s := list[0]
	if s.Ref != "stash@{0}" || s.Message != "my work" || s.Branch != "main" || s.Time == 0 || s.Hash == "" {
		t.Fatalf("bad stash %+v", s)
	}
	if err := r.StashApply(bg, s.Ref, s.Hash, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "two\n" {
		t.Fatalf("apply did not restore: %q", b)
	}
	if l, _ := r.StashList(bg); len(l) != 1 {
		t.Fatal("apply must keep the stash")
	}
	run("checkout", "--", "a.txt")
	if err := r.StashApply(bg, s.Ref, s.Hash, true); err != nil {
		t.Fatal(err)
	}
	if l, _ := r.StashList(bg); len(l) != 0 {
		t.Fatal("pop must remove the stash")
	}
	// drop
	if err := r.StashSave(bg, "again", false, false); err != nil {
		t.Fatal(err)
	}
	l, _ := r.StashList(bg)
	if err := r.StashDrop(bg, l[0].Ref, l[0].Hash); err != nil {
		t.Fatal(err)
	}
	if l, _ := r.StashList(bg); len(l) != 0 {
		t.Fatal("drop must remove the stash")
	}
}

func TestStashDefaultMessageWIP(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "two\n")
	if err := r.StashSave(bg, "", false, false); err != nil {
		t.Fatal(err)
	}
	l, _ := r.StashList(bg)
	if l[0].Branch != "main" || !strings.Contains(l[0].Message, "init") {
		t.Fatalf("%+v", l[0])
	}
}

func TestStashNothingToSave(t *testing.T) {
	_, _, r := stashRepo(t)
	wantCode(t, r.StashSave(bg, "", false, false), "stash_nothing")
}

func TestStashIncludeUntracked(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "new.txt", "fresh\n")
	if err := r.StashSave(bg, "no-u", false, false); err == nil {
		t.Fatal("untracked-only without -u should have nothing to save")
	}
	if err := r.StashSave(bg, "with-u", true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("untracked file should be stashed away")
	}
	l, _ := r.StashList(bg)
	if err := r.StashApply(bg, l[0].Ref, l[0].Hash, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "new.txt")); string(b) != "fresh\n" {
		t.Fatalf("untracked not restored: %q", b)
	}
}

func TestStashKeepIndex(t *testing.T) {
	dir, run, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "two\n")
	run("add", "a.txt")
	if err := r.StashSave(bg, "k", false, true); err != nil {
		t.Fatal(err)
	}
	if out := run("diff", "--cached", "--name-only"); !strings.Contains(out, "a.txt") {
		t.Fatalf("index not kept: %q", out)
	}
	if l, _ := r.StashList(bg); len(l) != 1 {
		t.Fatalf("stash entry not created: %v", l)
	}
}

func TestStashPopConflictKeepsStash(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "stashed\n")
	if err := r.StashSave(bg, "c", false, false); err != nil {
		t.Fatal(err)
	}
	run := gitIn(t, dir)
	writeFile(t, dir, "a.txt", "other\n")
	run("commit", "-q", "-am", "other")
	l, _ := r.StashList(bg)
	err := r.StashApply(bg, l[0].Ref, l[0].Hash, true)
	wantCode(t, err, "stash_conflict")
	if l2, _ := r.StashList(bg); len(l2) != 1 || l2[0].Hash != l[0].Hash {
		t.Fatal("conflicting pop must keep the stash")
	}
}

func TestStashOnNoCommitsReportsError(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	writeFile(t, dir, "a.txt", "x\n")
	wantCode(t, r.StashSave(bg, "", true, false), "stash_no_commits")
}

func TestStashFilesIncludesUntracked(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "two\n")
	writeFile(t, dir, "sub/new.txt", "fresh\n")
	if err := r.StashSave(bg, "f", true, false); err != nil {
		t.Fatal(err)
	}
	files, err := r.StashFiles(bg, "stash@{0}")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]vcs.ChangeKind{}
	for _, f := range files {
		got[f.Path] = f.Kind
	}
	if got["a.txt"] != vcs.Modified || got["sub/new.txt"] != vcs.Added || len(got) != 2 {
		t.Fatalf("files %+v", files)
	}
	// Diffs: tracked vs first parent, untracked shows content as new.
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: "stash@{0}"})
	if err != nil || d.Old != "one\n" || d.New != "two\n" {
		t.Fatalf("tracked diff %+v %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "sub/new.txt", Commit: "stash@{0}"})
	if err != nil || d.Old != "" || d.New != "fresh\n" {
		t.Fatalf("untracked diff %+v %v", d, err)
	}
}

func TestStashStaleRefRefusedByHash(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "two\n")
	_ = r.StashSave(bg, "first", false, false)
	writeFile(t, dir, "a.txt", "three\n")
	_ = r.StashSave(bg, "second", false, false)
	stale, _ := r.StashList(bg) // [second@{0}, first@{1}]
	first := stale[1]
	// Another actor drops stash@{0}: first is now stash@{0}, stash@{1} is gone.
	if err := r.StashDrop(bg, "stash@{0}", stale[0].Hash); err != nil {
		t.Fatal(err)
	}
	// A stale UI still holding first as stash@{1} must be refused.
	wantCode(t, r.StashDrop(bg, first.Ref, first.Hash), "stash_changed")
	// Same stale ref but pointing at a different stash than the UI saw.
	wantCode(t, r.StashDrop(bg, "stash@{0}", stale[0].Hash), "stash_changed")
	wantCode(t, r.StashApply(bg, "stash@{0}", stale[0].Hash, true), "stash_changed")
	if l, _ := r.StashList(bg); len(l) != 1 || l[0].Hash != first.Hash {
		t.Fatal("no stash may be lost")
	}
	wantCode(t, r.StashDrop(bg, "stash@{0};rm", first.Hash), "invalid_ref_name")
}

func TestStashApplyDirtyFileReportsStashDirty(t *testing.T) {
	dir, _, r := stashRepo(t)
	writeFile(t, dir, "a.txt", "stashed\n")
	if err := r.StashSave(bg, "d", false, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "a.txt", "local edit\n")
	l, _ := r.StashList(bg)
	wantCode(t, r.StashApply(bg, l[0].Ref, l[0].Hash, true), "stash_dirty")
	if l2, _ := r.StashList(bg); len(l2) != 1 {
		t.Fatal("stash must be kept")
	}
}
