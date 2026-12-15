package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

func TestFileDiffWorkingStagedCommit(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "f.txt", "v1\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, "f.txt", "v2\n")
	run("add", "-A")
	run("commit", "-q", "-m", "two")
	writeFile(t, dir, "f.txt", "v3\n")
	run("add", "-A")
	writeFile(t, dir, "f.txt", "v4\n")
	r := openTest(t, dir)

	check := func(name string, req vcs.DiffRequest, old, new string) {
		t.Helper()
		d, err := r.FileDiff(bg, req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d.Path != req.Path || d.Old != old || d.New != new || d.Binary || d.TooLarge {
			t.Fatalf("%s: got %#v", name, d)
		}
	}
	check("working", vcs.DiffRequest{Path: "f.txt"}, "v3\n", "v4\n")
	check("staged", vcs.DiffRequest{Path: "f.txt", Staged: true}, "v2\n", "v3\n")
	log, err := r.Log(bg, logQuery(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	check("commit", vcs.DiffRequest{Path: "f.txt", Commit: log[0].Hash}, "v1\n", "v2\n")
	check("root commit", vcs.DiffRequest{Path: "f.txt", Commit: log[1].Hash}, "", "v1\n")
}

func TestFileDiffRenameUsesOldPath(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "same\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("mv", "a.txt", "b.txt")
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "b.txt", OldPath: "a.txt", Staged: true})
	if err != nil || d.Old != "same\n" || d.New != "same\n" {
		t.Fatalf("staged rename = %#v, %v", d, err)
	}
	run("commit", "-q", "-m", "rename")
	log, _ := r.Log(bg, logQuery(0, 1))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "b.txt", OldPath: "a.txt", Commit: log[0].Hash})
	if err != nil || d.Old != "same\n" || d.New != "same\n" {
		t.Fatalf("commit rename = %#v, %v", d, err)
	}
}

func TestFileDiffBinary(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "bin.dat", "abc\x00def")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, "bin.dat", "abc\x00xyz")
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "bin.dat"})
	if err != nil || !d.Binary || d.Old != "" || d.New != "" || d.TooLarge {
		t.Fatalf("diff = %#v, %v", d, err)
	}
	log, _ := r.Log(bg, logQuery(0, 1))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "bin.dat", Commit: log[0].Hash})
	if err != nil || !d.Binary || d.Old != "" || d.New != "" {
		t.Fatalf("commit diff = %#v, %v", d, err)
	}
}

func TestFileDiffTooLarge(t *testing.T) {
	dir, run := newTestRepo(t)
	big := strings.Repeat("0123456789abcdef\n", 3<<20/17+1) // ~3 MB text
	writeFile(t, dir, "big.txt", "small\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, "big.txt", big)
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "big.txt"})
	if err != nil || !d.TooLarge || d.Old != "" || d.New != "" || d.Binary {
		t.Fatalf("working diff TooLarge=%v Binary=%v len(old)=%d len(new)=%d err=%v", d.TooLarge, d.Binary, len(d.Old), len(d.New), err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "big")
	log, _ := r.Log(bg, logQuery(0, 1))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "big.txt", Commit: log[0].Hash})
	if err != nil || !d.TooLarge || d.Old != "" || d.New != "" {
		t.Fatalf("commit diff TooLarge=%v len(old)=%d len(new)=%d err=%v", d.TooLarge, len(d.Old), len(d.New), err)
	}
}

func TestFileDiffUntrackedAndDeleted(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "gone.txt", "bye\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, "new.txt", "hello\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "new.txt"})
	if err != nil || d.Old != "" || d.New != "hello\n" {
		t.Fatalf("untracked = %#v, %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "gone.txt"})
	if err != nil || d.Old != "bye\n" || d.New != "" {
		t.Fatalf("deleted = %#v, %v", d, err)
	}
	// Staged deletion and a deleted-in-commit file.
	run("rm", "-q", "gone.txt")
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "gone.txt", Staged: true})
	if err != nil || d.Old != "bye\n" || d.New != "" {
		t.Fatalf("staged deleted = %#v, %v", d, err)
	}
	run("commit", "-q", "-m", "rm")
	log, _ := r.Log(bg, logQuery(0, 1))
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "gone.txt", Commit: log[0].Hash})
	if err != nil || d.Old != "bye\n" || d.New != "" {
		t.Fatalf("commit deleted = %#v, %v", d, err)
	}
}

func TestFileDiffNoCommitsStaged(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	run("add", "-A")
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Staged: true})
	if err != nil || d.Old != "" || d.New != "a\n" {
		t.Fatalf("staged no HEAD = %#v, %v", d, err)
	}
}

func TestFileDiffUnicodePath(t *testing.T) {
	dir, run := newTestRepo(t)
	p := "thư mục/tệp.txt"
	writeFile(t, dir, p, "một\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, p, "hai\n")
	run("add", "-A")
	writeFile(t, dir, p, "ba\n")
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: p})
	if err != nil || d.Old != "hai\n" || d.New != "ba\n" || d.Path != p {
		t.Fatalf("working = %#v, %v", d, err)
	}
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: p, Staged: true})
	if err != nil || d.Old != "một\n" || d.New != "hai\n" {
		t.Fatalf("staged = %#v, %v", d, err)
	}
	log, _ := r.Log(bg, logQuery(0, 1))
	files, err := r.CommitFiles(bg, log[0].Hash)
	if err != nil || len(files) != 1 || files[0].Path != p {
		t.Fatalf("commit files = %#v, %v", files, err)
	}
}

func TestFileDiffAutocrlfNoSpuriousChange(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "f.txt", "one\ntwo\n")
	run("add", "-A")
	run("commit", "-q", "-m", "lf")
	run("config", "core.autocrlf", "true")
	if err := os.Remove(filepath.Join(dir, "f.txt")); err != nil {
		t.Fatal(err)
	}
	run("checkout", "--", "f.txt")
	if b, _ := os.ReadFile(filepath.Join(dir, "f.txt")); string(b) != "one\r\ntwo\r\n" {
		t.Fatalf("checked-out file = %q, want CRLF", b)
	}
	d, err := openTest(t, dir).FileDiff(bg, vcs.DiffRequest{Path: "f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Old != d.New {
		t.Fatalf("spurious diff: old %q new %q", d.Old, d.New)
	}
}
