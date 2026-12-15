package git

import (
	"testing"

	"sourcehub/internal/vcs"
)

func TestBranches(t *testing.T) {
	dir, run := newTestRepo(t)
	run("commit", "-q", "--allow-empty", "-m", "one")
	run("branch", "feature")
	run("tag", "v1")
	// A fake remote-tracking branch plus its symbolic HEAD, which must be skipped.
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r := openTest(t, dir)
	bs, err := r.Branches(bg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]vcs.Branch{}
	for _, b := range bs {
		got[b.Name] = b
	}
	if len(bs) != 4 {
		t.Fatalf("branches = %#v", bs)
	}
	if b := got["main"]; !b.Current || b.Remote || b.Tag || b.Hash == "" {
		t.Fatalf("main = %#v", b)
	}
	if b := got["feature"]; b.Current || b.Remote || b.Tag {
		t.Fatalf("feature = %#v", b)
	}
	if b := got["v1"]; !b.Tag || b.Remote || b.Current {
		t.Fatalf("v1 = %#v", b)
	}
	if b := got["origin/main"]; !b.Remote || b.Tag || b.Current {
		t.Fatalf("origin/main = %#v", b)
	}
}

func TestBranchesEmptyRepo(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	bs, err := r.Branches(bg)
	if err != nil || bs == nil || len(bs) != 0 {
		t.Fatalf("branches = %#v, %v", bs, err)
	}
}
