package git

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func mergeConflict(t *testing.T) (string, func(args ...string) string, *Repo) {
	t.Helper()
	dir, run, r := divergedRepo(t)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	return dir, run, r
}

func TestConflicts3Capability(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	if !r.Capabilities().Conflicts3 {
		t.Fatal("git must report Conflicts3")
	}
	var _ vcs.ConflictResolver = r
}

func TestGitConflictSides(t *testing.T) {
	dir, _, r := mergeConflict(t)
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	working := readFile(t, dir, "a.txt")
	if s.Base != "base\n" || s.Ours != "main\n" || s.Theirs != "other\n" || s.Working != working {
		t.Fatalf("sides %+v", s)
	}
	if !s.HasBase || !s.HasOurs || !s.HasTheirs || !s.HasWorking || s.Binary {
		t.Fatalf("flags %+v", s)
	}
	if s.WorkingHash != sha(working) {
		t.Fatalf("hash %q", s.WorkingHash)
	}
	if s.Operation != "merge" || s.OursLabel != "HEAD (main)" || s.TheirsLabel != "other" {
		t.Fatalf("labels op=%q ours=%q theirs=%q", s.Operation, s.OursLabel, s.TheirsLabel)
	}
	if _, err := r.ConflictSides(bg, "o.txt"); err == nil {
		t.Fatal("o.txt is not conflicted")
	} else {
		wantCode(t, err, "not_conflicted")
	}
}

func TestGitConflictSidesRebaseLabels(t *testing.T) {
	_, run, r := divergedRepo(t)
	mine := strings.TrimSpace(run("rev-parse", "--short", "main"))
	if err := r.Rebase(bg, "other"); err != nil {
		t.Fatal(err)
	}
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	// During a rebase stage 2 ("ours") is the upstream, stage 3 the commit being replayed.
	if s.Operation != "rebase" || s.Ours != "other\n" || s.Theirs != "main\n" {
		t.Fatalf("sides %+v", s)
	}
	if s.OursLabel != "other" || !strings.HasPrefix(s.TheirsLabel, mine) || !strings.Contains(s.TheirsLabel, "main change") {
		t.Fatalf("labels ours=%q theirs=%q", s.OursLabel, s.TheirsLabel)
	}
}

func TestGitConflictSidesCherryPickLabels(t *testing.T) {
	_, run, r := divergedRepo(t)
	pick := strings.TrimSpace(run("rev-parse", "--short", "other"))
	if err := r.CherryPick(bg, []string{"other"}); err != nil {
		t.Fatal(err)
	}
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if s.Operation != "cherry-pick" || s.OursLabel != "HEAD (main)" || !strings.HasPrefix(s.TheirsLabel, pick+" other change") {
		t.Fatalf("op=%q ours=%q theirs=%q", s.Operation, s.OursLabel, s.TheirsLabel)
	}
}

func TestGitConflictSidesAddAdd(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "x.txt", "x\n")
	run("add", "-A")
	run("commit", "-q", "-m", "x")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "n.txt", "theirs\n")
	run("add", "-A")
	run("commit", "-q", "-m", "add n other")
	run("checkout", "-q", "main")
	writeFile(t, dir, "n.txt", "ours\n")
	run("add", "-A")
	run("commit", "-q", "-m", "add n main")
	r := openTest(t, dir)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := r.ConflictSides(bg, "n.txt")
	if err != nil {
		t.Fatal(err)
	}
	if s.HasBase || s.Base != "" || !s.HasOurs || !s.HasTheirs || s.Ours != "ours\n" || s.Theirs != "theirs\n" {
		t.Fatalf("add/add sides %+v", s)
	}
}

// modifyDelete: main modifies a.txt, other deletes it.
func modifyDelete(t *testing.T) (string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	run("rm", "-q", "a.txt")
	run("commit", "-q", "-m", "delete a")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "main\n")
	run("commit", "-q", "-am", "modify a")
	r := openTest(t, dir)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	return dir, r
}

func TestGitConflictSidesModifyDelete(t *testing.T) {
	_, r := modifyDelete(t)
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !s.HasBase || !s.HasOurs || s.HasTheirs || s.Ours != "main\n" {
		t.Fatalf("modify/delete sides %+v", s)
	}
}

func TestGitResolveSideDeleteAndKeep(t *testing.T) {
	dir, r := modifyDelete(t)
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	// theirs deleted the file: taking theirs deletes it.
	if err := r.ResolveSide(bg, "a.txt", "theirs", s.WorkingHash); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("a.txt must be deleted: %v", err)
	}
	st := mustStatus(t, r)
	if conflicts(st) != 0 || len(st.Staged) != 1 || st.Staged[0].Kind != vcs.Deleted {
		t.Fatalf("status %+v", st)
	}

	dir2, r2 := modifyDelete(t)
	s2, _ := r2.ConflictSides(bg, "a.txt")
	if err := r2.ResolveSide(bg, "a.txt", "ours", s2.WorkingHash); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir2, "a.txt"); got != "main\n" {
		t.Fatalf("kept file %q", got)
	}
	if st := mustStatus(t, r2); conflicts(st) != 0 {
		t.Fatalf("still conflicted %+v", st)
	}
}

func TestGitResolveSideWholeFile(t *testing.T) {
	dir, run, r := mergeConflict(t)
	s, _ := r.ConflictSides(bg, "a.txt")
	wantCode(t, r.ResolveSide(bg, "a.txt", "middle", s.WorkingHash), "invalid_side")
	wantCode(t, r.ResolveSide(bg, "a.txt", "theirs", sha("stale")), "conflict_file_changed")
	if err := r.ResolveSide(bg, "a.txt", "theirs", s.WorkingHash); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, "a.txt"); got != "other\n" {
		t.Fatalf("working %q", got)
	}
	if idx := run("show", ":a.txt"); idx != "other\n" {
		t.Fatalf("index %q", idx)
	}
	if st := mustStatus(t, r); conflicts(st) != 0 {
		t.Fatal("still conflicted")
	}
}

func TestGitConflictSidesBinary(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "b.bin", "base\x00\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "b.bin", "other\x00\n")
	run("commit", "-q", "-am", "o")
	run("checkout", "-q", "main")
	writeFile(t, dir, "b.bin", "main\x00\n")
	run("commit", "-q", "-am", "m")
	r := openTest(t, dir)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := r.ConflictSides(bg, "b.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Binary || s.Base != "" || s.Ours != "" || s.Theirs != "" || s.Working != "" {
		t.Fatalf("binary sides must carry no text: %+v", s)
	}
	wantCode(t, r.ResolveContent(bg, "b.bin", "", "x"), "conflict_not_text")
	if err := r.ResolveSide(bg, "b.bin", "ours", s.WorkingHash); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, "b.bin"); got != "main\x00\n" {
		t.Fatalf("ours file %q", got)
	}
}

func TestGitResolveContentStages(t *testing.T) {
	dir, run, r := mergeConflict(t)
	s, err := r.ConflictSides(bg, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveContent(bg, "a.txt", s.Working, "main\nother\n"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, "a.txt"); got != "main\nother\n" {
		t.Fatalf("working %q", got)
	}
	if idx := run("show", ":a.txt"); idx != "main\nother\n" {
		t.Fatalf("index %q", idx)
	}
	st := mustStatus(t, r)
	if conflicts(st) != 0 || st.Operation != "merge" {
		t.Fatalf("status %+v", st)
	}
	// Resolved: a second resolve is refused.
	wantCode(t, r.ResolveContent(bg, "a.txt", "main\nother\n", "x"), "not_conflicted")
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
}

func TestResolveContentRejectsStale(t *testing.T) {
	dir, _, r := mergeConflict(t)
	s, _ := r.ConflictSides(bg, "a.txt")
	writeFile(t, dir, "a.txt", "edited elsewhere\n")
	wantCode(t, r.ResolveContent(bg, "a.txt", s.Working, "mine\n"), "conflict_file_changed")
	if got := readFile(t, dir, "a.txt"); got != "edited elsewhere\n" {
		t.Fatalf("file overwritten: %q", got)
	}
	if st := mustStatus(t, r); conflicts(st) != 1 {
		t.Fatal("must stay conflicted")
	}
}

func TestResolveContentRefusesLinkParent(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "d/a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "d/a.txt", "other\n")
	run("commit", "-q", "-am", "o")
	run("checkout", "-q", "main")
	writeFile(t, dir, "d/a.txt", "main\n")
	run("commit", "-q", "-am", "m")
	r := openTest(t, dir)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	s, _ := r.ConflictSides(bg, "d/a.txt")
	outside := t.TempDir()
	writeFile(t, outside, "a.txt", s.Working)
	if err := os.Rename(filepath.Join(dir, "d"), filepath.Join(dir, "d-real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "d")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	wantCode(t, r.ResolveContent(bg, "d/a.txt", s.Working, "pwned\n"), "conflict_link")
	if got := readFile(t, outside, "a.txt"); got != s.Working {
		t.Fatalf("outside file changed: %q", got)
	}
}

func TestSquashMergeConflictsReported(t *testing.T) {
	_, _, r := divergedRepo(t)
	err := r.Merge(bg, "other", vcs.MergeOptions{Squash: true})
	wantCode(t, err, "squash_conflicts")
	if st := mustStatus(t, r); conflicts(st) != 1 || st.Operation != "" {
		t.Fatalf("status %+v", st)
	}
}

func TestSkipInSequencerOnlyState(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "a.txt", "o1\n")
	run("commit", "-q", "-am", "o1")
	writeFile(t, dir, "b.txt", "b\n")
	run("add", "-A")
	run("commit", "-q", "-m", "o2")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "m\n")
	run("commit", "-q", "-am", "m")
	r := openTest(t, dir)
	if err := r.CherryPick(bg, []string{"other~1", "other"}); err != nil {
		t.Fatal(err)
	}
	// The stopped commit is committed by hand: only the sequencer remains.
	writeFile(t, dir, "a.txt", "res\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "manual")
	if st := mustStatus(t, r); st.Operation != "cherry-pick" {
		t.Fatalf("op %q", st.Operation)
	}
	wantCode(t, r.SkipOp(bg), "nothing_to_skip")
}
