package git

import (
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func TestGitBlame(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\ntwo\nthree\n")
	run("add", ".")
	run("commit", "-q", "-m", "first commit")
	first := strings.TrimSpace(run("rev-parse", "HEAD"))
	writeFile(t, dir, "a.txt", "one\nTWO\nthree\nfour\n")
	run("-c", "user.name=Other", "commit", "-q", "-a", "-m", "second\n\nbody", "--author=Other <o@e.c>")
	second := strings.TrimSpace(run("rev-parse", "HEAD"))

	r := openTest(t, dir)
	lines, err := r.Blame(bg, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("lines = %+v", lines)
	}
	want := []struct {
		text, hash, author string
	}{{"one", first, "Test"}, {"TWO", second, "Other"}, {"three", first, "Test"}, {"four", second, "Other"}}
	for i, w := range want {
		l := lines[i]
		if l.Line != i+1 || l.Text != w.text || l.Hash != w.hash || l.Author != w.author || l.Uncommitted || l.Time == 0 {
			t.Fatalf("line %d = %+v want %+v", i, l, w)
		}
	}
	if lines[0].Summary != "first commit" || lines[1].Summary != "second" {
		t.Fatalf("summaries: %+v", lines)
	}
	// Blame at an older revision.
	old, err := r.Blame(bg, "a.txt", first)
	if err != nil || len(old) != 3 || old[1].Text != "two" || old[1].Hash != first {
		t.Fatalf("old = %+v err=%v", old, err)
	}
}

func TestBlameUncommittedLines(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\ntwo\n")
	run("add", ".")
	run("commit", "-q", "-m", "first")
	writeFile(t, dir, "a.txt", "one\nlocal\ntwo\n")
	r := openTest(t, dir)
	lines, err := r.Blame(bg, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 {
		t.Fatalf("lines = %+v", lines)
	}
	if lines[0].Uncommitted || lines[2].Uncommitted {
		t.Fatalf("committed lines flagged: %+v", lines)
	}
	l := lines[1]
	if !l.Uncommitted || l.Hash != strings.Repeat("0", 40) || l.Text != "local" || l.Author != "" || l.Summary != "" {
		t.Fatalf("uncommitted line = %+v", l)
	}
}

func TestBlameRejectsBinaryAndNonUTF8(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "bin.dat", "ab\x00cd\nx\n")
	writeFile(t, dir, "latin.txt", "caf\xe9\n")
	writeFile(t, dir, "ok.txt", "fine\n")
	run("add", ".")
	run("commit", "-q", "-m", "files")
	r := openTest(t, dir)
	for path, code := range map[string]string{"bin.dat": "blame_binary", "latin.txt": "blame_not_utf8"} {
		_, err := r.Blame(bg, path, "")
		if apperr.Code(err) != code {
			t.Fatalf("%s: err = %v want %s", path, err, code)
		}
	}
	if _, err := r.Blame(bg, "missing.txt", ""); apperr.Code(err) != "blame_untracked" {
		t.Fatalf("missing: %v", err)
	}
	writeFile(t, dir, "new.txt", "x\n")
	if _, err := r.Blame(bg, "new.txt", ""); apperr.Code(err) != "blame_untracked" {
		t.Fatalf("untracked: %v", err)
	}
	if _, err := r.Blame(bg, "../x", ""); err == nil {
		t.Fatal("path outside repo must fail")
	}
}

func TestBlameKeepsCRLFOutOfText(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "w.txt", "a\r\nb\r\n")
	run("add", ".")
	run("commit", "-q", "-m", "crlf")
	lines, err := openTest(t, dir).Blame(bg, "w.txt", "")
	if err != nil || len(lines) != 2 || lines[0].Text != "a" || lines[1].Text != "b" {
		t.Fatalf("lines = %+v err=%v", lines, err)
	}
}

func TestGitFileLogFollowsRename(t *testing.T) {
	dir, run := newTestRepo(t)
	body := "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\n"
	writeFile(t, dir, "old.txt", body)
	writeFile(t, dir, "other.txt", "x\n")
	run("add", ".")
	run("commit", "-q", "-m", "add old")
	run("mv", "old.txt", "new.txt")
	run("commit", "-q", "-m", "rename")
	renamed := strings.TrimSpace(run("rev-parse", "HEAD"))
	writeFile(t, dir, "new.txt", body+"l9\n")
	run("commit", "-q", "-a", "-m", "edit new")
	writeFile(t, dir, "other.txt", "y\n")
	run("commit", "-q", "-a", "-m", "unrelated")

	r := openTest(t, dir)
	log, err := r.FileLog(bg, "new.txt", vcs.LogQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 3 {
		t.Fatalf("log = %+v", log)
	}
	got := []string{log[0].Subject + ":" + log[0].Path + ":" + log[0].OldPath, log[1].Subject + ":" + log[1].Path + ":" + log[1].OldPath, log[2].Subject + ":" + log[2].Path + ":" + log[2].OldPath}
	want := []string{"edit new:new.txt:", "rename:new.txt:old.txt", "add old:old.txt:"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if log[1].Hash != renamed || len(log[1].Parents) != 1 {
		t.Fatalf("rename commit: %+v", log[1])
	}
	// Paging.
	p2, err := r.FileLog(bg, "new.txt", vcs.LogQuery{Skip: 2, Limit: 5})
	if err != nil || len(p2) != 1 || p2[0].Subject != "add old" || p2[0].Path != "old.txt" {
		t.Fatalf("p2 = %+v err=%v", p2, err)
	}
	// Page starting after the rename still reports the older path.
	p1, err := r.FileLog(bg, "new.txt", vcs.LogQuery{Skip: 0, Limit: 2})
	if err != nil || len(p1) != 2 {
		t.Fatalf("p1 = %+v err=%v", p1, err)
	}
}

func TestFileLogEmptyAndUnborn(t *testing.T) {
	dir, run := newTestRepo(t)
	r := openTest(t, dir)
	log, err := r.FileLog(bg, "a.txt", vcs.LogQuery{})
	if err != nil || log == nil || len(log) != 0 {
		t.Fatalf("unborn: %#v %v", log, err)
	}
	run("commit", "-q", "--allow-empty", "-m", "x")
	log, err = r.FileLog(bg, "nope.txt", vcs.LogQuery{})
	if err != nil || len(log) != 0 {
		t.Fatalf("missing: %#v %v", log, err)
	}
}
