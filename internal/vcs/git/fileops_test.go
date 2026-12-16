package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitMoveRename(t *testing.T) {
	dir, g := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "-d/inner.txt", "i\n")
	g("add", "-A")
	g("commit", "-qm", "base")
	r := openTest(t, dir)

	if err := r.Move(bg, "a.txt", "sub/dir/b.txt"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g("status", "--porcelain"), "R  a.txt -> sub/dir/b.txt") {
		t.Fatalf("not a staged rename:\n%s", g("status", "--porcelain"))
	}
	// Folder with a leading dash, and a case-only rename.
	if err := r.Move(bg, "-d", "--e"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "--e", "inner.txt")); err != nil {
		t.Fatal(err)
	}
	if err := r.Move(bg, "sub/dir/b.txt", "sub/dir/B.txt"); err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
	// An untracked file is renamed on disk only.
	writeFile(t, dir, "loose.txt", "l\n")
	if err := r.Move(bg, "loose.txt", "x/loose2.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "x", "loose2.txt")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, r.Move(bg, "--e", ""), "move_target_empty")
	wantCode(t, r.Move(bg, "--e", "sub/dir/B.txt"), "move_target_exists")
	wantCode(t, r.Move(bg, "--e", "../o"), "path_outside_repo")
	wantCode(t, r.Move(bg, "--e", ".git/o"), "path_in_admin_dir")
	wantCode(t, r.Move(bg, "nope", "o"), "move_source_missing")
	wantCode(t, r.Move(bg, "--e", "--e/z"), "move_into_self")
}

func TestRemoveKeepLocal(t *testing.T) {
	dir, g := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "b.txt", "b\n")
	writeFile(t, dir, "d/c.txt", "c\n")
	g("add", "-A")
	g("commit", "-qm", "base")
	r := openTest(t, dir)
	writeFile(t, dir, "a.txt", "changed\n")
	if err := r.Remove(bg, []string{"a.txt", "d"}, true); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a.txt", "d/c.txt"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Fatalf("keepLocal removed %s", p)
		}
	}
	st := g("status", "--porcelain")
	if !strings.Contains(st, "D  a.txt") || !strings.Contains(st, "D  d/c.txt") || !strings.Contains(st, "?? a.txt") {
		t.Fatalf("status:\n%s", st)
	}
	if err := r.Remove(bg, []string{"b.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err == nil {
		t.Fatal("b.txt still on disk")
	}
	// A glob-like name matches literally.
	writeFile(t, dir, "x[y].txt", "s\n")
	writeFile(t, dir, "xy.txt", "y\n") // would match the glob x[y].txt
	g("add", "-A")
	if err := r.Remove(bg, []string{"x[y].txt"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "xy.txt")); err != nil {
		t.Fatal("pathspec matched as a glob")
	}
}

func TestGitAddAndIgnore(t *testing.T) {
	dir, g := newTestRepo(t)
	writeFile(t, dir, "seed.txt", "s\n")
	g("add", "-A")
	g("commit", "-qm", "base")
	r := openTest(t, dir)
	writeFile(t, dir, "new.txt", "n\n")
	if err := r.Add(bg, []string{"new.txt"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g("status", "--porcelain"), "A  new.txt") {
		t.Fatal("not added")
	}

	// .gitignore without a trailing newline gets one before the new lines.
	writeFile(t, dir, ".gitignore", "*.log")
	writeFile(t, dir, "a#b!.txt", "1\n")
	writeFile(t, dir, "s[1]#.txt", "2\n")
	writeFile(t, dir, "build/o.bin", "3\n")
	if err := r.Ignore(bg, []string{"a#b!.txt", "s[1]#.txt", "build"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Ignore(bg, []string{"build"}); err != nil { // duplicate: not added twice
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	want := "*.log\n/a#b!.txt\n/s\\[1\\]#.txt\n/build/\n"
	if string(b) != want {
		t.Fatalf("gitignore %q, want %q", b, want)
	}
	st := g("status", "--porcelain", "-uall")
	for _, p := range []string{"a#b!.txt", "s[1]#.txt", "build/"} {
		if strings.Contains(st, p) {
			t.Fatalf("%s still listed:\n%s", p, st)
		}
	}
	// CRLF files keep CRLF.
	writeFile(t, dir, ".gitignore", "x\r\n")
	if err := r.Ignore(bg, []string{"new.txt"}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, ".gitignore"))
	if string(b) != "x\r\n/new.txt\r\n" {
		t.Fatalf("crlf: %q", b)
	}
	wantCode(t, r.Ignore(bg, []string{"../x"}), "path_outside_repo")
}

func TestIgnoreLine(t *testing.T) {
	for in, want := range map[string]string{
		"a/b.txt":  "/a/b.txt",
		"a b ":     `/a b\ `,
		"#x":       "/#x",
		"back\\sl": `/back\\sl`,
		"w*i?l[d]": `/w\*i\?l\[d\]`,
	} {
		if got := ignoreLine(in, false); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
	if ignoreLine("d", true) != "/d/" {
		t.Fatal("dir")
	}
}
