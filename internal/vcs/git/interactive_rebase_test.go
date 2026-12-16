package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

// irRepo: base, then c1..c3 each adding a file (f1..f3) on main.
func irRepo(t *testing.T) (string, func(args ...string) string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "base.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	for _, n := range []string{"1", "2", "3"} {
		writeFile(t, dir, "f"+n+".txt", n+"\n")
		run("add", "-A")
		run("commit", "-q", "-m", "c"+n)
	}
	return dir, run, openTest(t, dir)
}

func rangeSubjects(run func(args ...string) string, rng string) []string {
	out := strings.TrimSpace(run("log", "--reverse", "--format=%s", rng))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func eq(a, b []string) bool { return strings.Join(a, "|") == strings.Join(b, "|") }

func todoItems(t *testing.T, r *Repo, base string) []vcs.RebaseItem {
	t.Helper()
	items, err := r.RebaseTodo(bg, base)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func setActions(items []vcs.RebaseItem, actions ...string) []vcs.RebaseItem {
	for i, a := range actions {
		items[i].Action = a
		if a != "reword" {
			items[i].Message = "" // RebaseTodo prefilled it; only reword (and a custom squash) sends one
		}
	}
	return items
}

func noRebaseDir(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, ".git", "sourcehub-rebase")); err == nil {
		t.Fatal("temporary rebase files were not cleaned up")
	}
}

func TestInteractiveRebaseTodo(t *testing.T) {
	_, run, r := irRepo(t)
	if !r.Capabilities().InteractiveRebase {
		t.Fatal("capability missing")
	}
	items := todoItems(t, r, "HEAD~3")
	if len(items) != 3 || items[0].Subject != "c1" || items[2].Subject != "c3" || items[0].Hash != head(run, "HEAD~2") {
		t.Fatalf("todo %+v", items)
	}
	if items[0].Action != "pick" || items[0].Message != "c1" {
		t.Fatalf("defaults %+v", items[0])
	}
}

func TestInteractiveRebaseReorder(t *testing.T) {
	dir, run, r := irRepo(t)
	items := todoItems(t, r, "HEAD~3")
	items[0], items[2] = items[2], items[0]
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, "HEAD~3..HEAD"); !eq(got, []string{"c3", "c2", "c1"}) {
		t.Fatalf("order %v", got)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseSquashFixup(t *testing.T) {
	dir, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "squash", "fixup")
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"c1"}) {
		t.Fatalf("subjects %v", got)
	}
	body := run("log", "-1", "--format=%B")
	if !strings.Contains(body, "c2") || strings.Contains(body, "c3") {
		t.Fatalf("squash keeps its message, fixup drops it: %q", body)
	}
	for _, f := range []string{"f1.txt", "f2.txt", "f3.txt"} {
		readFile(t, dir, f)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseSquashCustomMessage(t *testing.T) {
	_, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "squash", "pick")
	items[1].Message = "combined 'title'\n\nbody"
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"combined 'title'", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseReword(t *testing.T) {
	dir, run, r := irRepo(t)
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "reword", "pick")
	msg := "new \"quoted\" it's $HOME `x` ünïcode — ok\n\nsecond paragraph"
	items[1].Message = msg
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%B", "HEAD~1")); got != msg {
		t.Fatalf("message %q", got)
	}
	if got := rangeSubjects(run, "HEAD~3..HEAD"); !eq(got, []string{"c1", "new \"quoted\" it's $HOME `x` ünïcode — ok", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseRewordRepoPathWithQuote(t *testing.T) {
	// A repo path with a space and an apostrophe must survive the sh quoting.
	parent := t.TempDir()
	dir := filepath.Join(parent, "my repo it's ünï")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := gitIn(t, dir)
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "t@example.com")
	run("config", "commit.gpgsign", "false")
	for _, n := range []string{"a", "b"} {
		writeFile(t, dir, n+".txt", n)
		run("add", "-A")
		run("commit", "-q", "-m", n)
	}
	r := openTest(t, dir)
	items := todoItems(t, r, "HEAD~1")
	items[0].Action = "reword"
	items[0].Message = "renamed"
	if err := r.RunInteractiveRebase(bg, "HEAD~1", items); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "renamed" {
		t.Fatalf("subject %q", got)
	}
}

func TestInteractiveRebaseDrop(t *testing.T) {
	dir, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "drop", "pick")
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"c1", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "f2.txt")); err == nil {
		t.Fatal("dropped commit's file still present")
	}
}

func TestInteractiveRebaseEditStops(t *testing.T) {
	_, run, r := irRepo(t)
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "edit", "pick")
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("op %q", st.Operation)
	}
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	if got := rangeSubjects(run, "HEAD~3..HEAD"); !eq(got, []string{"c1", "c2", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseConflictStops(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	writeFile(t, dir, "a.txt", "one\n")
	run("commit", "-q", "-am", "c1")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "c2")
	run("tag", "orig")
	r := openTest(t, dir)
	items := todoItems(t, r, "HEAD~2")
	items[0], items[1] = items[1], items[0] // c2 first: conflicts
	items[1].Action = "reword"
	items[1].Message = "c1 reworded"
	if err := r.RunInteractiveRebase(bg, "HEAD~2", items); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if st.Operation != "rebase" || conflicts(st) != 1 {
		t.Fatalf("want stopped rebase with 1 conflict: %+v", st)
	}
	// Resolve and continue: the next conflict (c1) stops again.
	writeFile(t, dir, "a.txt", "resolved\n")
	run("add", "a.txt")
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if st.Operation != "rebase" || conflicts(st) != 1 {
		t.Fatalf("second stop: %+v", st)
	}
	writeFile(t, dir, "a.txt", "resolved2\n")
	run("add", "a.txt")
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	// The reword must still apply after two conflict stops.
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "c1 reworded" {
		t.Fatalf("subject %q", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseAbortCleansUp(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	writeFile(t, dir, "a.txt", "one\n")
	run("commit", "-q", "-am", "c1")
	writeFile(t, dir, "a.txt", "two\n")
	run("commit", "-q", "-am", "c2")
	before := head(run, "HEAD")
	r := openTest(t, dir)
	items := todoItems(t, r, "HEAD~2")
	items[0], items[1] = items[1], items[0]
	items[1].Action = "reword"
	items[1].Message = "x"
	if err := r.RunInteractiveRebase(bg, "HEAD~2", items); err != nil {
		t.Fatal(err)
	}
	if err := r.AbortOp(bg); err != nil {
		t.Fatal(err)
	}
	if head(run, "HEAD") != before {
		t.Fatal("abort must restore HEAD")
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseRejectsMerges(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "side")
	writeFile(t, dir, "s.txt", "s\n")
	run("add", "-A")
	run("commit", "-q", "-m", "side")
	run("checkout", "-q", "main")
	writeFile(t, dir, "m.txt", "m\n")
	run("add", "-A")
	run("commit", "-q", "-m", "main")
	run("merge", "-q", "--no-ff", "-m", "merge side", "side")
	r := openTest(t, dir)
	_, err := r.RebaseTodo(bg, "HEAD~2")
	wantCode(t, err, "rebase_has_merges")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~2", nil), "rebase_has_merges")
}

func TestInteractiveRebaseRejectsDetachedAndDirty(t *testing.T) {
	dir, run, r := irRepo(t)
	items := todoItems(t, r, "HEAD~3")
	writeFile(t, dir, "f1.txt", "dirty\n")
	before := head(run, "HEAD")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_dirty")
	if head(run, "HEAD") != before || readFile(t, dir, "f1.txt") != "dirty\n" {
		t.Fatal("refused rebase changed the repo")
	}
	run("checkout", "-q", "--", "f1.txt")
	run("checkout", "-q", "--detach", "HEAD")
	_, err := r.RebaseTodo(bg, "HEAD~3")
	wantCode(t, err, "rebase_detached")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_detached")
}

func TestInteractiveRebaseValidation(t *testing.T) {
	_, run, r := irRepo(t)
	before := head(run, "HEAD")
	mk := func() []vcs.RebaseItem { return todoItems(t, r, "HEAD~3") }

	items := setActions(mk(), "squash", "pick", "pick")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_squash_first")
	items = setActions(mk(), "fixup", "pick", "pick")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_squash_first")
	items = setActions(mk(), "drop", "squash", "pick")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_squash_first")
	items = setActions(mk(), "pick", "bogus", "pick")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_bad_action")
	items = setActions(mk(), "pick", "reword", "pick")
	items[1].Message = "  \n"
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_empty_message")
	// Stale list: a commit is missing / unknown.
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", mk()[:2]), "rebase_changed")
	items = mk()
	items[0].Hash = "0123456789012345678901234567890123456789"
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_changed")
	items = mk()
	items[1].Hash = items[0].Hash
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_changed")
	// Bad bases.
	wantCode(t, r.RunInteractiveRebase(bg, "-x", mk()), "ref_not_found")
	_, err := r.RebaseTodo(bg, "HEAD")
	wantCode(t, err, "rebase_nothing")
	if head(run, "HEAD") != before {
		t.Fatal("validation failures changed HEAD")
	}
}

func TestInteractiveRebaseDuringOperation(t *testing.T) {
	_, _, r := divergedRepo(t)
	if err := r.Rebase(bg, "other"); err != nil { // stops on a.txt
		t.Fatal(err)
	}
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD", nil), "operation_in_progress")
}

// skipRepo: c1 changes a.txt, c2 adds b.txt, c3 changes a.txt again. Dropping c1
// makes c3 conflict while c2 still applies cleanly before it.
func skipRepo(t *testing.T) (string, func(args ...string) string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	writeFile(t, dir, "a.txt", "one\n")
	run("commit", "-q", "-am", "c1")
	writeFile(t, dir, "b.txt", "b\n")
	run("add", "-A")
	run("commit", "-q", "-m", "c2")
	writeFile(t, dir, "a.txt", "three\n")
	run("commit", "-q", "-am", "c3")
	return dir, run, openTest(t, dir)
}

// conflictedLast returns a todo where c1 is dropped, c2 picked and c3 gets action/message (conflicts).
func conflictedLast(t *testing.T, r *Repo, action, msg string) []vcs.RebaseItem {
	items := setActions(todoItems(t, r, "HEAD~3"), "drop", "pick", action)
	items[2].Message = msg
	return items
}

func TestInteractiveRebaseSkipConflictedRewordKeepsPreviousMessage(t *testing.T) {
	dir, run, r := skipRepo(t)
	if err := r.RunInteractiveRebase(bg, "HEAD~3", conflictedLast(t, r, "reword", "new msg for c3")); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "rebase" || conflicts(st) != 1 {
		t.Fatalf("want conflict stop: %+v", st)
	}
	if err := r.SkipOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "c2" {
		t.Fatalf("skipped reword leaked onto the previous commit: %q", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseSkipConflictedSquashKeepsPreviousMessage(t *testing.T) {
	dir, run, r := skipRepo(t)
	if err := r.RunInteractiveRebase(bg, "HEAD~3", conflictedLast(t, r, "squash", "custom combined")); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "rebase" || conflicts(st) != 1 {
		t.Fatalf("want conflict stop: %+v", st)
	}
	if err := r.SkipOp(bg); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "c2" {
		t.Fatalf("skipped squash leaked onto the previous commit: %q", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseContinueConflictedRewordAndSquashApplyMessage(t *testing.T) {
	for _, tc := range []struct{ action, want string }{{"reword", "reworded c3"}, {"squash", "custom combined"}} {
		_, run, r := skipRepo(t)
		if err := r.RunInteractiveRebase(bg, "HEAD~3", conflictedLast(t, r, tc.action, tc.want)); err != nil {
			t.Fatal(err)
		}
		writeFile(t, r.root, "a.txt", "merged\n")
		run("add", "a.txt")
		if err := r.ContinueOp(bg); err != nil {
			t.Fatalf("%s: %v", tc.action, err)
		}
		if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != tc.want {
			t.Fatalf("%s: subject %q", tc.action, got)
		}
	}
}

func TestInteractiveRebaseRewordSquashChainHeadMessage(t *testing.T) {
	_, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "reword", "squash", "fixup")
	items[0].Message = "head reworded"
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"head reworded"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseDropDoesNotSplitSquashChain(t *testing.T) {
	_, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "pick", "drop", "squash")
	items[2].Message = "joined"
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"joined"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseRefusesDirtyWithAutoStashConfig(t *testing.T) {
	dir, run, r := irRepo(t)
	run("config", "rebase.autoStash", "true")
	run("config", "rebase.updateRefs", "true")
	items := todoItems(t, r, "HEAD~3")
	before := head(run, "HEAD")
	writeFile(t, dir, "f1.txt", "dirty\n")
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_dirty")
	if head(run, "HEAD") != before || readFile(t, dir, "f1.txt") != "dirty\n" || strings.TrimSpace(run("stash", "list")) != "" {
		t.Fatal("dirty tree was stashed or the repo changed")
	}
}

func TestInteractiveRebaseIgnoresUpdateRefsConfig(t *testing.T) {
	_, run, r := irRepo(t)
	run("config", "rebase.updateRefs", "true")
	run("branch", "mid", "HEAD~1")
	midBefore := head(run, "mid")
	items := todoItems(t, r, "HEAD~3")
	items[0].Action = "drop"
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s", "HEAD")); got != "c3" {
		t.Fatalf("head %q", got)
	}
	if head(run, "mid") != midBefore {
		t.Fatal("rebase.updateRefs=true moved branch mid")
	}
}

func TestInteractiveRebaseRewordThenFixups(t *testing.T) {
	for _, actions := range [][]string{{"reword", "fixup", "pick"}, {"reword", "fixup", "fixup"}} {
		_, run, r := irRepo(t)
		base := head(run, "HEAD~3")
		items := setActions(todoItems(t, r, "HEAD~3"), actions...)
		items[0].Message = "head reworded"
		if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
			t.Fatal(err)
		}
		got := rangeSubjects(run, base+"..HEAD")
		want := []string{"head reworded", "c3"}
		if actions[2] == "fixup" {
			want = []string{"head reworded"}
		}
		if !eq(got, want) {
			t.Fatalf("%v: subjects %v want %v", actions, got, want)
		}
	}
}

func TestInteractiveRebaseRewordSquashEmptyCustomKeepsBothMessages(t *testing.T) {
	_, run, r := irRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "reword", "squash", "pick")
	items[0].Message = "head reworded"
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
	body := run("log", "--format=%B", base+"..HEAD~1")
	if !strings.Contains(body, "head reworded") || !strings.Contains(body, "c2") || strings.Contains(body, "c1") {
		t.Fatalf("combined message %q", body)
	}
}

func TestInteractiveRebaseStaleTmpDirDoesNotHijackPlainRebase(t *testing.T) {
	dir, run, r := skipRepo(t)
	if err := r.RunInteractiveRebase(bg, "HEAD~3", conflictedLast(t, r, "reword", "STALE reword")); err != nil {
		t.Fatal(err)
	}
	run("rebase", "--abort") // ended outside the app: the folder is left behind
	run("branch", "tgt", "HEAD~3")
	run("checkout", "-q", "tgt")
	writeFile(t, dir, "a.txt", "tgt\n")
	run("commit", "-q", "-am", "tgt")
	run("checkout", "-q", "main")
	// Leftover present again (as after a crash) and a plain rebase that conflicts.
	_ = os.MkdirAll(filepath.Join(dir, ".git", "sourcehub-rebase"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "sourcehub-rebase", "editor.sh"), []byte(editorScript), 0o700)
	_ = os.WriteFile(filepath.Join(dir, ".git", "sourcehub-rebase", "binding"), []byte("x y\n"), 0o600)
	if err := r.Rebase(bg, "tgt"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6 && mustStatus(t, r).Operation != ""; i++ {
		writeFile(t, dir, "a.txt", "m"+strings.Repeat("x", i)+"\n")
		run("add", "a.txt")
		_ = r.ContinueOp(bg)
	}
	for _, s := range rangeSubjects(run, "tgt..HEAD") {
		if strings.Contains(s, "STALE") {
			t.Fatalf("stale message leaked: %q", s)
		}
	}
	noRebaseDir(t, dir)
}

func hookRepo(t *testing.T) (string, func(args ...string) string, *Repo, string) {
	dir, run, r := irRepo(t)
	hook := filepath.Join(dir, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho HOOKFAIL-MARKER >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, run, r, hook
}

func TestInteractiveRebaseHookFailureSurfacesAndContinueAppliesMessage(t *testing.T) {
	dir, run, r, hook := hookRepo(t)
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "reword", "pick", "pick")
	items[0].Message = "head reworded"
	err := r.RunInteractiveRebase(bg, "HEAD~3", items)
	wantCode(t, err, "rebase_hook_failed")
	if !strings.Contains(err.Error(), "HOOKFAIL-MARKER") {
		t.Fatalf("hook stderr not surfaced: %v", err)
	}
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("op %q", st.Operation)
	}
	// Still failing: Continue reports it again and stays stopped.
	wantCode(t, r.ContinueOp(bg), "rebase_hook_failed")
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("op %q", st.Operation)
	}
	_ = os.Remove(hook)
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); st.Operation != "" {
		t.Fatalf("op %q", st.Operation)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"head reworded", "c2", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseEditStopIsNotAHookFailure(t *testing.T) {
	_, _, r := irRepo(t)
	items := setActions(todoItems(t, r, "HEAD~3"), "edit", "pick", "pick")
	if err := r.RunInteractiveRebase(bg, "HEAD~3", items); err != nil {
		t.Fatal(err)
	}
}

func writeHook(t *testing.T, dir, script string) string {
	t.Helper()
	hook := filepath.Join(dir, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return hook
}

func TestInteractiveRebaseHookRejectsNonFastForwardReword(t *testing.T) {
	dir, run, r := irRepo(t)
	hook := writeHook(t, dir, "#!/bin/sh\ngrep -q '^JIRA-' \"$1\" || { echo NEED-JIRA-PREFIX >&2; exit 1; }\n")
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "reword", "reword", "pick")
	items[0].Message = "JIRA-1 first"
	items[1].Message = "second without prefix"
	err := r.RunInteractiveRebase(bg, "HEAD~3", items)
	wantCode(t, err, "rebase_hook_failed")
	if !strings.Contains(err.Error(), "NEED-JIRA-PREFIX") {
		t.Fatalf("hook stderr not surfaced: %v", err)
	}
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("op %q", st.Operation)
	}
	wantCode(t, r.ContinueOp(bg), "rebase_hook_failed") // still rejected: stays stopped
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("op %q", st.Operation)
	}
	_ = os.Remove(hook)
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"JIRA-1 first", "second without prefix", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
	noRebaseDir(t, dir)
}

func TestInteractiveRebaseHookFailureAfterDropNeverFinishesSilently(t *testing.T) {
	dir, run, r := irRepo(t)
	hook := writeHook(t, dir, "#!/bin/sh\necho HOOKFAIL-MARKER >&2\nexit 1\n")
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "drop", "reword", "pick")
	items[1].Message = "c2 NEW"
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_hook_failed")
	wantCode(t, r.ContinueOp(bg), "rebase_hook_failed")
	if st := mustStatus(t, r); st.Operation != "rebase" {
		t.Fatalf("finished silently: op %q", st.Operation)
	}
	_ = os.Remove(hook)
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"c2 NEW", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseHookStopNotMistakenForResolvedConflict(t *testing.T) {
	dir, run, r := skipRepo(t)
	// c3 (reword) conflicts; resolving to a.txt = base makes the index equal HEAD's tree.
	if err := r.RunInteractiveRebase(bg, "HEAD~3", conflictedLast(t, r, "reword", "c3 NEW")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "a.txt", "base\n")
	run("add", "a.txt")
	if r.hookStop(bg) {
		t.Fatal("a resolved conflict was taken for a hook stop")
	}
	prev := head(run, "HEAD")
	_ = r.ContinueOp(bg) // may report an empty commit; it must not touch the previous commit
	if got := strings.TrimSpace(run("log", "-1", "--format=%s", prev)); got != "c2" {
		t.Fatalf("previous commit was amended: %q", got)
	}
}

func TestInteractiveRebaseHookStopKeepsHandAmendedMessage(t *testing.T) {
	dir, run, r := irRepo(t)
	hook := writeHook(t, dir, "#!/bin/sh\necho HOOKFAIL-MARKER >&2\nexit 1\n")
	base := head(run, "HEAD~3")
	items := setActions(todoItems(t, r, "HEAD~3"), "reword", "pick", "pick")
	items[0].Message = "head reworded"
	wantCode(t, r.RunInteractiveRebase(bg, "HEAD~3", items), "rebase_hook_failed")
	_ = os.Remove(hook)
	run("commit", "--amend", "-q", "-m", "USER OWN")
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if got := rangeSubjects(run, base+"..HEAD"); !eq(got, []string{"USER OWN", "c2", "c3"}) {
		t.Fatalf("subjects %v", got)
	}
}

func TestInteractiveRebaseHookRetryUsesSameCleanupAsEditor(t *testing.T) {
	msg := "subj\n\n#123 issue ref\nbody"
	// editor path (no hook)
	_, run1, r1 := irRepo(t)
	b1 := head(run1, "HEAD~3")
	it := setActions(todoItems(t, r1, "HEAD~3"), "reword", "pick", "pick")
	it[0].Message = msg
	if err := r1.RunInteractiveRebase(bg, "HEAD~3", it); err != nil {
		t.Fatal(err)
	}
	// -F retry path (hook fails first)
	dir2, run2, r2 := irRepo(t)
	hook := writeHook(t, dir2, "#!/bin/sh\nexit 1\n")
	b2 := head(run2, "HEAD~3")
	it2 := setActions(todoItems(t, r2, "HEAD~3"), "reword", "pick", "pick")
	it2[0].Message = msg
	wantCode(t, r2.RunInteractiveRebase(bg, "HEAD~3", it2), "rebase_hook_failed")
	_ = os.Remove(hook)
	if err := r2.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	a := run1("log", "--reverse", "--format=%B--", b1+"..HEAD")
	b := run2("log", "--reverse", "--format=%B--", b2+"..HEAD")
	if a != b {
		t.Fatalf("editor path %q != retry path %q", a, b)
	}
}

func TestBoundRebaseEnvDropsMismatchedFolderDuringPlainRebase(t *testing.T) {
	dir, run, r := divergedRepo(t)
	if err := r.Rebase(bg, "other"); err != nil { // stops on a.txt
		t.Fatal(err)
	}
	d := filepath.Join(dir, ".git", "sourcehub-rebase")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(d, "editor.sh"), []byte(editorScript), 0o700)
	_ = os.WriteFile(filepath.Join(d, "binding"), []byte("not this rebase\n"), 0o600)
	h := head(run, "other")
	_ = os.WriteFile(filepath.Join(d, h+".msg"), []byte("STALE\n"), 0o600)
	writeFile(t, dir, "a.txt", "resolved\n")
	run("add", "a.txt")
	if err := r.ContinueOp(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d); err == nil {
		t.Fatal("mismatched folder was kept")
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "main change" {
		t.Fatalf("subject %q", got)
	}
}
