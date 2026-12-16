package svn

import (
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func TestSVNBlame(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "one\ntwo\nthree\n")
	commitAll(t, f.wc, "first commit")
	writeFile(t, f.wc, "a.txt", "one\nTWO\nthree\nfour\r\n")
	sv(t, f.wc, "commit", "-m", "second change\n\nbody")
	sv(t, f.wc, "update")

	lines, err := f.repo.Blame(bg, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("lines = %+v", lines)
	}
	wantRev := []string{"2", "3", "2", "3"}
	wantText := []string{"one", "TWO", "three", "four"}
	for i, l := range lines {
		if l.Line != i+1 || l.Text != wantText[i] || l.Hash != wantRev[i] || l.Uncommitted || l.Author == "" || l.Time == 0 {
			t.Fatalf("line %d = %+v", i, l)
		}
	}
	if lines[0].Summary != "first commit" || lines[1].Summary != "second change" {
		t.Fatalf("summaries = %q %q", lines[0].Summary, lines[1].Summary)
	}
	old, err := f.repo.Blame(bg, "a.txt", "2")
	if err != nil || len(old) != 3 || old[1].Text != "two" || old[1].Hash != "2" {
		t.Fatalf("old = %+v err=%v", old, err)
	}
}

func TestSVNBlameBinaryAndMissing(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "bin.dat", "a\x00b\n")
	writeFile(t, f.wc, "latin.txt", "caf\xe9\n")
	commitAll(t, f.wc, "files")
	for path, code := range map[string]string{"bin.dat": "blame_binary", "latin.txt": "blame_not_utf8"} {
		if _, err := f.repo.Blame(bg, path, ""); apperr.Code(err) != code {
			t.Fatalf("%s: %v want %s", path, err, code)
		}
	}
	writeFile(t, f.wc, "new.txt", "x\n")
	if _, err := f.repo.Blame(bg, "new.txt", ""); apperr.Code(err) != "blame_untracked" {
		t.Fatalf("unversioned: %v", err)
	}
	if _, err := f.repo.Blame(bg, "../x", ""); err == nil {
		t.Fatal("outside path must fail")
	}
}

func TestSVNFileLog(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "old.txt", "1\n2\n3\n")
	writeFile(t, f.wc, "other.txt", "x\n")
	commitAll(t, f.wc, "add old")
	sv(t, f.wc, "mv", "old.txt", "new.txt")
	sv(t, f.wc, "commit", "-m", "rename")
	writeFile(t, f.wc, "new.txt", "1\n2\n3\n4\n")
	sv(t, f.wc, "commit", "-m", "edit new")
	writeFile(t, f.wc, "other.txt", "y\n")
	sv(t, f.wc, "commit", "-m", "unrelated")
	sv(t, f.wc, "update")

	log, err := f.repo.FileLog(bg, "new.txt", vcs.LogQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range log {
		got = append(got, c.Subject+":"+c.Path+":"+c.OldPath+":"+c.ShortHash)
	}
	want := []string{"edit new:new.txt::r4", "rename:new.txt:old.txt:r3", "add old:old.txt::r2"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", got, want)
	}
	if len(log[0].Parents) != 1 || log[0].Parents[0] != "3" || len(log[2].Parents) != 0 {
		t.Fatalf("parents: %+v", log)
	}
	p2, err := f.repo.FileLog(bg, "new.txt", vcs.LogQuery{Skip: 2, Limit: 5})
	if err != nil || len(p2) != 1 || p2[0].Path != "old.txt" {
		t.Fatalf("p2 = %+v err=%v", p2, err)
	}
	p1, err := f.repo.FileLog(bg, "new.txt", vcs.LogQuery{Limit: 1})
	if err != nil || len(p1) != 1 || p1[0].Subject != "edit new" {
		t.Fatalf("p1 = %+v err=%v", p1, err)
	}
}

func TestSVNFileLogBranchSubfolder(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "1\n")
	commitAll(t, f.wc, "trunk add")
	writeFile(t, f.wc, "f.txt", "1\n2\n")
	sv(t, f.wc, "commit", "-m", "trunk edit")
	sv(t, "", "copy", "-m", "branch", f.url+"/trunk", f.url+"/branches/b")
	bwc := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b", bwc)
	writeFile(t, bwc, "f.txt", "1\n2\n3\n")
	sv(t, bwc, "commit", "-m", "branch edit")
	br := openTest(t, bwc)

	log, err := br.FileLog(bg, "f.txt", vcs.LogQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range log {
		got = append(got, c.Subject+":"+c.Path+":"+c.OldPath)
	}
	want := []string{"branch edit:f.txt:", "branch:f.txt:^/trunk/f.txt", "trunk edit:^/trunk/f.txt:", "trunk add:^/trunk/f.txt:"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", got, want)
	}
	// The diff of a pre-branch commit works with its repository path.
	d, err := br.FileDiff(bg, vcs.DiffRequest{Commit: log[2].Hash, Path: log[2].Path, OldPath: log[2].OldPath})
	if err != nil || !strings.Contains(d.New, "2") || d.Old != "1\n" {
		t.Fatalf("diff = %+v err=%v", d, err)
	}
}

func TestSVNBlameLeadingDashFile(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "-notes.txt", "a\nb\n")
	commitAll(t, f.wc, "add dash file")
	lines, err := f.repo.Blame(bg, "-notes.txt", "")
	if err != nil || len(lines) != 2 || lines[0].Summary != "add dash file" {
		t.Fatalf("lines = %+v err=%v", lines, err)
	}
	old, err := f.repo.Blame(bg, "-notes.txt", "2")
	if err != nil || len(old) != 2 {
		t.Fatalf("rev blame = %+v err=%v", old, err)
	}
	log, err := f.repo.FileLog(bg, "-notes.txt", vcs.LogQuery{})
	if err != nil || len(log) != 1 {
		t.Fatalf("log = %+v err=%v", log, err)
	}
}

func TestSVNBlameBranchSubfolder(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "one\n")
	commitAll(t, f.wc, "trunk add")
	writeFile(t, f.wc, "f.txt", "one\ntwo\n")
	sv(t, f.wc, "commit", "-m", "trunk edit")
	sv(t, "", "copy", "-m", "branch", f.url+"/trunk", f.url+"/branches/b")
	bwc := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b", bwc)
	writeFile(t, bwc, "f.txt", "one\ntwo\nthree\n")
	sv(t, bwc, "commit", "-m", "branch edit")
	sv(t, bwc, "update")
	lines, err := openTest(t, bwc).Blame(bg, "f.txt", "")
	if err != nil || len(lines) != 3 {
		t.Fatalf("lines = %+v err=%v", lines, err)
	}
	want := []string{"trunk add", "trunk edit", "branch edit"}
	for i, w := range want {
		if lines[i].Summary != w || lines[i].Author == "" {
			t.Fatalf("line %d = %+v want summary %q", i, lines[i], w)
		}
	}
}
