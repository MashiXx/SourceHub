package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

// divergedRepo: main and "other" both change a.txt from "base" (a conflict
// when merged); other also adds o.txt.
func divergedRepo(t *testing.T) (string, func(args ...string) string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "a.txt", "other\n")
	writeFile(t, dir, "o.txt", "o\n")
	run("add", "-A")
	run("commit", "-q", "-m", "other change")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "main\n")
	run("commit", "-q", "-am", "main change")
	return dir, run, openTest(t, dir)
}

func head(run func(args ...string) string, rev string) string {
	return strings.TrimSpace(run("rev-parse", rev))
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func conflicts(st vcs.Status) int {
	n := 0
	for _, f := range st.Unstaged {
		if f.Kind == vcs.Conflicted {
			n++
		}
	}
	return n
}

func mustStatus(t *testing.T, r *Repo) vcs.Status {
	t.Helper()
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestHistoryEditCapability(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	if !r.Capabilities().HistoryEdit {
		t.Fatal("git must report HistoryEdit")
	}
	var _ vcs.HistoryEditor = r
}

func TestMergeFastForward(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "two")
	run("checkout", "-q", "main")
	r := openTest(t, dir)
	if err := r.Merge(bg, "feat", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	if head(run, "main") != head(run, "feat") {
		t.Fatal("main was not fast-forwarded to feat")
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("operation after ff: %q", st.Operation)
	}
}

func TestMergeNoFFAndSquash(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "b.txt", "b\n")
	run("add", "-A")
	run("commit", "-q", "-m", "feat b")
	run("checkout", "-q", "main")
	r := openTest(t, dir)
	if err := r.Merge(bg, "feat", vcs.MergeOptions{NoFF: true}); err != nil {
		t.Fatal(err)
	}
	if parents := strings.Fields(run("log", "-1", "--format=%P")); len(parents) != 2 {
		t.Fatalf("--no-ff must create a merge commit, parents %v", parents)
	}
	run("reset", "-q", "--hard", "HEAD~1")
	if err := r.Merge(bg, "feat", vcs.MergeOptions{Squash: true}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if len(st.Staged) != 1 || st.Staged[0].Path != "b.txt" || st.Operation != "" {
		t.Fatalf("squash must stage the changes without committing: %+v", st)
	}
}

func TestMergeConflictSetsOperation(t *testing.T) {
	dir, _, r := divergedRepo(t)
	// Stopping on conflicts is not an error.
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatalf("conflicting merge returned %v", err)
	}
	st := mustStatus(t, r)
	if st.Operation != "merge" || conflicts(st) != 1 {
		t.Fatalf("want merge with 1 conflict, got op=%q conflicts=%d", st.Operation, conflicts(st))
	}
	if !strings.Contains(readFile(t, dir, "a.txt"), "<<<<<<<") {
		t.Fatal("conflict markers missing")
	}
}

func TestStatusReportsOperation(t *testing.T) {
	dir, run, r := divergedRepo(t)
	if st := mustStatus(t, r); st.Operation != "" || st.OperationStep != "" {
		t.Fatalf("clean repo reports %q %q", st.Operation, st.OperationStep)
	}
	// merge
	gitTry(dir, "merge", "other")
	if st := mustStatus(t, r); st.Operation != "merge" {
		t.Fatalf("merge: %q", st.Operation)
	}
	run("merge", "--abort")
	// cherry-pick
	gitTry(dir, "cherry-pick", "other")
	if st := mustStatus(t, r); st.Operation != "cherry-pick" {
		t.Fatalf("cherry-pick: %q", st.Operation)
	}
	run("cherry-pick", "--abort")
	// revert of main's own change on top of a conflicting edit
	writeFile(t, dir, "a.txt", "newer\n")
	run("commit", "-q", "-am", "newer")
	gitTry(dir, "revert", "--no-edit", "HEAD~1")
	if st := mustStatus(t, r); st.Operation != "revert" {
		t.Fatalf("revert: %q", st.Operation)
	}
	run("revert", "--abort")
	// rebase: step "1/2" (two commits of main on top of other, the first conflicts)
	gitTry(dir, "rebase", "other")
	st := mustStatus(t, r)
	if st.Operation != "rebase" || st.OperationStep != "1/2" {
		t.Fatalf("rebase: %q %q", st.Operation, st.OperationStep)
	}
	run("rebase", "--abort")
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("after abort: %q", st.Operation)
	}
}

// gitTry runs git expecting it may fail (conflicts).
func gitTry(dir string, args ...string) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_EDITOR=:")
	_ = cmd.Run()
}

func TestAbortMerge(t *testing.T) {
	dir, run, r := divergedRepo(t)
	before := head(run, "HEAD")
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := r.AbortOp(bg); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Operation != "" || len(st.Unstaged)+len(st.Staged) != 0 || head(run, "HEAD") != before {
		t.Fatalf("abort did not restore: %+v", st)
	}
	if readFile(t, dir, "a.txt") != "main\n" {
		t.Fatal("working file not restored")
	}
	wantCode(t, r.AbortOp(bg), "nothing_to_abort")
}

func TestMergeContinueKeepsDefaultMessage(t *testing.T) {
	dir, run, r := divergedRepo(t)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, r.ContinueOp(bg), "conflicts_remaining")
	writeFile(t, dir, "a.txt", "resolved\n")
	if err := r.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("still %q", st.Operation)
	}
	if subj := strings.TrimSpace(run("log", "-1", "--format=%s")); subj != "Merge branch 'other'" {
		t.Fatalf("merge message %q", subj)
	}
	wantCode(t, r.SkipOp(bg), "nothing_to_skip")
}

func TestMergeWouldOverwrite(t *testing.T) {
	dir, run, r := divergedRepo(t)
	before := head(run, "HEAD")
	writeFile(t, dir, "a.txt", "dirty\n")
	wantCode(t, r.Merge(bg, "other", vcs.MergeOptions{}), "merge_would_overwrite")
	if head(run, "HEAD") != before || readFile(t, dir, "a.txt") != "dirty\n" {
		t.Fatal("refused merge changed the repo")
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
}

func TestMergeUnknownRef(t *testing.T) {
	_, _, r := divergedRepo(t)
	wantCode(t, r.Merge(bg, "nope", vcs.MergeOptions{}), "ref_not_found")
	wantCode(t, r.Merge(bg, "--abort", vcs.MergeOptions{}), "ref_not_found")
}

func TestRebaseConflictContinue(t *testing.T) {
	dir, run, r := divergedRepo(t)
	// main has one commit (a.txt "main") on top of base; rebase it onto other.
	if err := r.Rebase(bg, "other"); err != nil {
		t.Fatalf("conflicting rebase returned %v", err)
	}
	st := mustStatus(t, r)
	if st.Operation != "rebase" || st.OperationStep != "1/1" || conflicts(st) != 1 {
		t.Fatalf("want rebase 1/1 with a conflict, got %q %q %d", st.Operation, st.OperationStep, conflicts(st))
	}
	wantCode(t, r.ContinueOp(bg), "conflicts_remaining")
	writeFile(t, dir, "a.txt", "both\n")
	if err := r.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if st.Operation != "" || st.Branch != "main" {
		t.Fatalf("after continue: op %q branch %q", st.Operation, st.Branch)
	}
	if head(run, "HEAD~1") != head(run, "other") {
		t.Fatal("main is not on top of other")
	}
	if subj := strings.TrimSpace(run("log", "-1", "--format=%s")); subj != "main change" {
		t.Fatalf("rebased message %q", subj)
	}
}

func TestRebaseSkip(t *testing.T) {
	_, run, r := divergedRepo(t)
	if err := r.Rebase(bg, "other"); err != nil {
		t.Fatal(err)
	}
	if err := r.SkipOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	if head(run, "HEAD") != head(run, "other") {
		t.Fatal("skipping the only commit must leave main at other")
	}
}

func TestRebaseDirty(t *testing.T) {
	dir, run, r := divergedRepo(t)
	before := head(run, "HEAD")
	writeFile(t, dir, "a.txt", "dirty\n")
	wantCode(t, r.Rebase(bg, "other"), "rebase_dirty")
	if head(run, "HEAD") != before || readFile(t, dir, "a.txt") != "dirty\n" {
		t.Fatal("refused rebase changed the repo")
	}
}

func TestRebaseOnDetachedHead(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "f.txt", "f\n")
	run("add", "-A")
	run("commit", "-q", "-m", "feat")
	run("checkout", "-q", "main")
	writeFile(t, dir, "m.txt", "m\n")
	run("add", "-A")
	run("commit", "-q", "-m", "main")
	run("checkout", "-q", "--detach", "HEAD")
	r := openTest(t, dir)
	if err := r.Rebase(bg, "feat"); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if !st.Detached || st.Operation != "" {
		t.Fatalf("want detached, no op: %+v", st)
	}
	if head(run, "HEAD~1") != head(run, "feat") {
		t.Fatal("detached HEAD was not rebased onto feat")
	}
	if head(run, "main~1") == head(run, "feat") {
		t.Fatal("branch main must not move")
	}
}

func TestCherryPickAndRevert(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "f.txt", "f\n")
	run("add", "-A")
	run("commit", "-q", "-m", "add f")
	pick := head(run, "HEAD")
	run("checkout", "-q", "main")
	r := openTest(t, dir)
	if err := r.CherryPick(bg, []string{pick}); err != nil {
		t.Fatal(err)
	}
	if readFile(t, dir, "f.txt") != "f\n" {
		t.Fatal("cherry-pick did not apply")
	}
	if subj := strings.TrimSpace(run("log", "-1", "--format=%s")); subj != "add f" {
		t.Fatalf("cherry-pick message %q", subj)
	}
	if err := r.Revert(bg, []string{"HEAD"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "f.txt")); !os.IsNotExist(err) {
		t.Fatal("revert did not remove f.txt")
	}
	if subj := strings.TrimSpace(run("log", "-1", "--format=%s")); subj != `Revert "add f"` {
		t.Fatalf("revert message %q", subj)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
}

func TestCherryPickConflictAndAbort(t *testing.T) {
	_, run, r := divergedRepo(t)
	before := head(run, "HEAD")
	if err := r.CherryPick(bg, []string{head(run, "other")}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Operation != "cherry-pick" || conflicts(st) != 1 {
		t.Fatalf("op %q conflicts %d", st.Operation, conflicts(st))
	}
	if err := r.AbortOp(bg); err != nil {
		t.Fatal(err)
	}
	if head(run, "HEAD") != before || mustStatus(t, r).Operation != "" {
		t.Fatal("abort did not restore")
	}
}

func TestCherryPickMergeCommitRefused(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "f.txt", "f\n")
	run("add", "-A")
	run("commit", "-q", "-m", "f")
	run("checkout", "-q", "main")
	run("merge", "-q", "--no-ff", "--no-edit", "feat")
	r := openTest(t, dir)
	wantCode(t, r.CherryPick(bg, []string{"HEAD"}), "merge_commit_needs_parent")
	wantCode(t, r.Revert(bg, []string{"HEAD"}), "merge_commit_needs_parent")
	wantCode(t, r.CherryPick(bg, []string{"nope"}), "commit_not_found")
	wantCode(t, r.Revert(bg, nil), "commit_not_found")
}

func TestResetModes(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	first := head(run, "HEAD")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "two")
	second := head(run, "HEAD")
	r := openTest(t, dir)

	// soft: HEAD moves, the change stays staged.
	if err := r.Reset(bg, first, "soft"); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if head(run, "HEAD") != first || len(st.Staged) != 1 || readFile(t, dir, "a.txt") != "two\n" {
		t.Fatalf("soft: %+v", st)
	}
	run("reset", "-q", "--soft", second)

	// mixed: HEAD moves, the change is unstaged.
	if err := r.Reset(bg, first, "mixed"); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if head(run, "HEAD") != first || len(st.Staged) != 0 || len(st.Unstaged) != 1 || readFile(t, dir, "a.txt") != "two\n" {
		t.Fatalf("mixed: %+v", st)
	}
	run("reset", "-q", "--soft", second)

	// hard: HEAD moves, the working tree matches.
	if err := r.Reset(bg, first, "hard"); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if head(run, "HEAD") != first || len(st.Staged)+len(st.Unstaged) != 0 || readFile(t, dir, "a.txt") != "one\n" {
		t.Fatalf("hard: %+v", st)
	}
	wantCode(t, r.Reset(bg, second, "keep"), "invalid_reset_mode")
	wantCode(t, r.Reset(bg, "nope", "soft"), "commit_not_found")
	wantCode(t, r.Reset(bg, "--hard", "soft"), "commit_not_found")
}

func TestContinueWithoutOperation(t *testing.T) {
	dir, _ := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	r := openTest(t, dir)
	wantCode(t, r.ContinueOp(bg), "nothing_to_continue")
	wantCode(t, r.AbortOp(bg), "nothing_to_abort")
	wantCode(t, r.SkipOp(bg), "nothing_to_skip")
}

func TestOperationInProgressRefusesNewOne(t *testing.T) {
	_, run, r := divergedRepo(t)
	if err := r.Merge(bg, "other", vcs.MergeOptions{}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, r.Merge(bg, "other", vcs.MergeOptions{}), "operation_in_progress")
	wantCode(t, r.Rebase(bg, "other"), "operation_in_progress")
	wantCode(t, r.CherryPick(bg, []string{head(run, "other")}), "operation_in_progress")
	wantCode(t, r.Reset(bg, "HEAD", "hard"), "operation_in_progress")
	wantCode(t, r.SkipOp(bg), "cannot_skip_merge")
}

func TestCherryPickEmptyThenContinue(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("checkout", "-q", "-b", "feat")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "two")
	pick := head(run, "HEAD")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "same change")
	r := openTest(t, dir)
	// Already applied: git stops with an empty pick (no conflicts).
	if err := r.CherryPick(bg, []string{pick}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Operation != "cherry-pick" || conflicts(st) != 0 {
		t.Fatalf("op %q conflicts %d", st.Operation, conflicts(st))
	}
	wantCode(t, r.ContinueOp(bg), "op_empty_commit")
	if err := r.SkipOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("after skip: %q", st.Operation)
	}
}

func TestRebaseContinueStopsAgain(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	writeFile(t, dir, "b.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "a.txt", "other\n")
	writeFile(t, dir, "b.txt", "other\n")
	run("commit", "-q", "-am", "other")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "main\n")
	run("commit", "-q", "-am", "main a")
	writeFile(t, dir, "b.txt", "main\n")
	run("commit", "-q", "-am", "main b")
	r := openTest(t, dir)
	if err := r.Rebase(bg, "other"); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.OperationStep != "1/2" {
		t.Fatalf("step %q", st.OperationStep)
	}
	writeFile(t, dir, "a.txt", "a\n")
	if err := r.Stage(bg, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	// The second commit conflicts too: continue stops again without an error.
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Operation != "rebase" || st.OperationStep != "2/2" || conflicts(st) != 1 {
		t.Fatalf("want rebase 2/2 with a conflict: %q %q %d", st.Operation, st.OperationStep, conflicts(st))
	}
	if err := r.AbortOp(bg); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(run("log", "-1", "--format=%s")) != "main b" {
		t.Fatal("abort did not restore main")
	}
}
