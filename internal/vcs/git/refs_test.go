package git

import (
	"errors"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
)

func codeOf(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func seeded(t *testing.T) (string, func(...string) string, *Repo) {
	t.Helper()
	dir, run := newTestRepo(t)
	commitFile(t, dir, run, "a.txt", "a\n", "init")
	return dir, run, openTest(t, dir)
}

func current(run func(...string) string) string {
	return strings.TrimSpace(run("rev-parse", "--abbrev-ref", "HEAD"))
}

func TestCreateAndCheckoutBranch(t *testing.T) {
	_, run, r := seeded(t)
	if err := r.CreateBranch(bg, "feat", "", false); err != nil {
		t.Fatal(err)
	}
	if current(run) != "main" {
		t.Fatal("create without checkout must stay on main")
	}
	if err := r.CreateBranch(bg, "feat2", "main", true); err != nil {
		t.Fatal(err)
	}
	if current(run) != "feat2" {
		t.Fatalf("on %s", current(run))
	}
	if err := r.CheckoutBranch(bg, "feat"); err != nil {
		t.Fatal(err)
	}
	if current(run) != "feat" {
		t.Fatalf("on %s", current(run))
	}
}

func TestCheckoutRemoteBranchCreatesTracking(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	run("push", "-q", "origin", "main:refs/heads/topic")
	run("fetch", "-q")
	r := openTest(t, dir)
	if err := r.CheckoutBranch(bg, "origin/topic"); err != nil {
		t.Fatal(err)
	}
	if current(run) != "topic" {
		t.Fatalf("on %s", current(run))
	}
	if got := upstreamOf(run); got != "origin/topic" {
		t.Fatalf("upstream %q", got)
	}
}

func TestRenameBranch(t *testing.T) {
	_, run, r := seeded(t)
	run("branch", "old")
	if err := r.RenameBranch(bg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if out := run("branch", "--list", "new"); !strings.Contains(out, "new") {
		t.Fatalf("missing new: %q", out)
	}
	if out := run("branch", "--list", "old"); strings.TrimSpace(out) != "" {
		t.Fatalf("old remains: %q", out)
	}
}

func TestDeleteUnmergedBranchNeedsForce(t *testing.T) {
	dir, run, r := seeded(t)
	run("checkout", "-q", "-b", "topic")
	commitFile(t, dir, run, "b.txt", "b\n", "topic work")
	run("checkout", "-q", "main")
	err := r.DeleteBranch(bg, "topic", false)
	if codeOf(err) != "branch_not_merged" {
		t.Fatalf("want branch_not_merged, got %v", err)
	}
	if err := r.DeleteBranch(bg, "topic", true); err != nil {
		t.Fatal(err)
	}
	if out := run("branch", "--list", "topic"); strings.TrimSpace(out) != "" {
		t.Fatalf("still there: %q", out)
	}
}

func TestCreateBranchRejectsBadName(t *testing.T) {
	_, _, r := seeded(t)
	for _, n := range []string{"bad..name", "-x", "", "a b", "x.lock"} {
		if c := codeOf(r.CreateBranch(bg, n, "", false)); c != "invalid_ref_name" {
			t.Errorf("%q: code %q", n, c)
		}
	}
	if c := codeOf(r.RenameBranch(bg, "main", "bad..name")); c != "invalid_ref_name" {
		t.Errorf("rename: code %q", c)
	}
	if c := codeOf(r.CreateTag(bg, "-t", "", "")); c != "invalid_ref_name" {
		t.Errorf("tag: code %q", c)
	}
}

func TestCreateAnnotatedTagAndDelete(t *testing.T) {
	_, run, r := seeded(t)
	if err := r.CreateTag(bg, "v1", "", "release one"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("cat-file", "-t", "v1")); got != "tag" {
		t.Fatalf("type %q", got)
	}
	if err := r.CreateTag(bg, "light", "main", ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("cat-file", "-t", "light")); got != "commit" {
		t.Fatalf("type %q", got)
	}
	if err := r.DeleteTag(bg, "v1"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(run("tag", "--list"), "v1") {
		t.Fatal("v1 not deleted")
	}
}

func TestPushAndDeleteRemoteTag(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	r := openTest(t, dir)
	run("tag", "v9")
	if err := r.PushTag(bg, "origin", "v9", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gitIn(t, bare)("tag", "--list"), "v9") {
		t.Fatal("tag not pushed")
	}
	if err := r.PushTag(bg, "", "v9", true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gitIn(t, bare)("tag", "--list"), "v9") {
		t.Fatal("remote tag not deleted")
	}
}

func TestSetUpstream(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	r := openTest(t, dir)
	run("branch", "--unset-upstream")
	if err := r.SetUpstream(bg, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if upstreamOf(run) != "origin/main" {
		t.Fatal("upstream not set")
	}
	if err := r.SetUpstream(bg, "main", ""); err != nil {
		t.Fatal(err)
	}
}

func TestCheckoutWithDirtyTreeConflictReportsError(t *testing.T) {
	dir, run, r := seeded(t)
	run("checkout", "-q", "-b", "other")
	commitFile(t, dir, run, "a.txt", "other\n", "change a")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "dirty\n")
	err := r.CheckoutBranch(bg, "other")
	if codeOf(err) != "checkout_would_overwrite" {
		t.Fatalf("want checkout_would_overwrite, got %v", err)
	}
	if current(run) != "main" {
		t.Fatal("must stay on main")
	}
}

func TestCheckoutRemoteBranchWithExistingLocal(t *testing.T) {
	bare := seededRemote(t)
	dir, run := cloneOf(t, bare)
	run("push", "-q", "origin", "main:refs/heads/topic")
	run("branch", "topic", "main") // local namesake, not tracking origin/topic
	run("fetch", "-q")
	before := strings.TrimSpace(run("rev-parse", "refs/heads/topic"))
	r := openTest(t, dir)
	if err := r.CheckoutBranch(bg, "origin/topic"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run("symbolic-ref", "HEAD")); got != "refs/heads/topic" {
		t.Fatalf("HEAD = %s", got)
	}
	if got := strings.TrimSpace(run("rev-parse", "refs/heads/topic")); got != before {
		t.Fatalf("local branch moved: %s -> %s", before, got)
	}
}
