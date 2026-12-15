package git

import (
	"testing"

	"sourcehub/internal/apperr"
)

func TestCommitAndAmend(t *testing.T) {
	dir, run := newTestRepo(t)
	r := openTest(t, dir)
	writeFile(t, dir, "a.txt", "a\n")
	run("add", "a.txt")
	if err := r.Commit(bg, "first\n\nbody", false); err != nil {
		t.Fatal(err)
	}
	log, err := r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Subject != "first" || log[0].Body != "body" {
		t.Fatalf("log = %+v", log)
	}
	// Amend with nothing staged rewords.
	if err := r.Commit(bg, "fixed", true); err != nil {
		t.Fatal(err)
	}
	log, err = r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Subject != "fixed" || log[0].Body != "" {
		t.Fatalf("after amend log = %+v", log)
	}
	msg, err := r.HeadMessage(bg)
	if err != nil || msg != "fixed" {
		t.Fatalf("HeadMessage = %q, %v", msg, err)
	}
}

func TestCommitEmptyMessageRejected(t *testing.T) {
	// A Repo pointing at a non-repo dir proves no git call is made: the error must be ours.
	r := openTest(t, t.TempDir())
	for _, m := range []string{"", "   ", "\n\t \n"} {
		err := r.Commit(bg, m, false)
		if err == nil || apperr.Code(err) != "empty_commit_message" {
			t.Fatalf("Commit(%q) err = %v", m, err)
		}
	}
}

func TestHeadMessageNoCommits(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	msg, err := r.HeadMessage(bg)
	if err != nil || msg != "" {
		t.Fatalf("HeadMessage = %q, %v", msg, err)
	}
}
