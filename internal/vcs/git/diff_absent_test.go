package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

// Review round 3 item 6: a side is empty only when verifiably absent.
func TestFileDiffAbsentPaths(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "sub/b.txt", "b\n")
	writeFile(t, dir, "[ab].txt", "g\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	writeFile(t, dir, "c.txt", "c\n")
	run("add", "-A")
	run("commit", "-q", "-m", "two")
	r := openTest(t, dir)
	log, _ := r.Log(bg, logQuery(0, 0))

	// Added in the commit: old side verified absent.
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "c.txt", Commit: log[0].Hash})
	if err != nil || d.Old != "" || d.New != "c\n" {
		t.Fatalf("added in commit = %#v, %v", d, err)
	}
	// Not in either tree: both sides absent, no error.
	d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "nope.txt", Commit: log[0].Hash})
	if err != nil || d.Old != "" || d.New != "" {
		t.Fatalf("missing path = %#v, %v", d, err)
	}
	// A directory is not a blob: absent.
	if d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "sub", Staged: true}); err != nil || d.Old != "" || d.New != "" {
		t.Fatalf("directory = %#v, %v", d, err)
	}
	// Pathspec magic characters are literal.
	writeFile(t, dir, "[ab].txt", "g2\n")
	if d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "[ab].txt"}); err != nil || d.Old != "g\n" || d.New != "g2\n" {
		t.Fatalf("literal path = %#v, %v", d, err)
	}
	if d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "[ab].txt", Staged: true}); err != nil || d.Old != "g\n" || d.New != "g\n" {
		t.Fatalf("literal path staged = %#v, %v", d, err)
	}
	// An unknown commit is an error, not an empty diff.
	if _, err = r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Commit: strings.Repeat("e", 40)}); err == nil {
		t.Fatal("unknown commit should fail")
	}
}

// A blob whose object file is gone is an error on every side that needs it.
func TestFileDiffCorruptObject(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	oid := strings.TrimSpace(run("rev-parse", "HEAD:a.txt"))
	obj := filepath.Join(dir, ".git", "objects", oid[:2], oid[2:])
	if err := os.Chmod(obj, 0o644); err != nil { // loose objects are read-only
		t.Fatal(err)
	}
	if err := os.Remove(obj); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "a.txt", "a2\n")
	r := openTest(t, dir)
	log, _ := r.Log(bg, logQuery(0, 0))
	for name, req := range map[string]vcs.DiffRequest{
		"working": {Path: "a.txt"},
		"staged":  {Path: "a.txt", Staged: true},
		"commit":  {Path: "a.txt", Commit: log[0].Hash},
	} {
		if d, err := r.FileDiff(bg, req); err == nil {
			t.Errorf("%s: corrupt object shown as %#v", name, d)
		}
	}
}

// A failing filter (e.g. git-lfs not installed) still falls back to the raw
// blob.
func TestFileDiffFailingFilterFallsBack(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, ".gitattributes", "*.bin filter=broken\n")
	writeFile(t, dir, "x.bin", "raw content\n")
	run("add", "-A")
	run("commit", "-q", "-m", "one")
	run("config", "filter.broken.smudge", "false") // always fails
	run("config", "filter.broken.required", "true")
	writeFile(t, dir, "x.bin", "raw content 2\n")
	r := openTest(t, dir)
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "x.bin"})
	if err != nil || d.Old != "raw content\n" || d.New != "raw content 2\n" {
		t.Fatalf("fallback = %#v, %v", d, err)
	}
	log, _ := r.Log(bg, logQuery(0, 0))
	if d, err = r.FileDiff(bg, vcs.DiffRequest{Path: "x.bin", Commit: log[0].Hash}); err != nil || d.New != "raw content\n" || d.Old != "" {
		t.Fatalf("fallback commit = %#v, %v", d, err)
	}
}
