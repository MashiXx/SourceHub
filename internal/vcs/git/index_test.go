package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.LineStager = (*Repo)(nil)

func isCode(err error, code string) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == code
}

// indexText returns the raw blob of path in the index (stage 0).
func indexText(run func(args ...string) string, path string) string {
	return run("cat-file", "blob", ":"+path)
}

func TestSetIndexContentStagesPartial(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\ntwo\nthree\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "ONE\ntwo\nthree\nfour\n")
	r := openTest(t, dir)

	// Stage only the appended line: index = old side + "four".
	if err := r.SetIndexContent(bg, "a.txt", "one\ntwo\nthree\n", "one\ntwo\nthree\nfour\n"); err != nil {
		t.Fatal(err)
	}
	if got := indexText(run, "a.txt"); got != "one\ntwo\nthree\nfour\n" {
		t.Fatalf("index = %q", got)
	}
	// The working file is untouched.
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "ONE\ntwo\nthree\nfour\n" {
		t.Fatalf("working file changed: %q", b)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 1 || len(st.Unstaged) != 1 {
		t.Fatalf("status = %+v", st)
	}
}

func TestSetIndexContentRejectsStale(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	// Someone staged other content after the view was built.
	writeFile(t, dir, "a.txt", "one\nnewer\n")
	run("add", "a.txt")
	r := openTest(t, dir)

	err := r.SetIndexContent(bg, "a.txt", "one\n", "one\nmine\n")
	if !isCode(err, "content_changed") {
		t.Fatalf("err = %v, want content_changed", err)
	}
	if got := indexText(run, "a.txt"); got != "one\nnewer\n" {
		t.Fatalf("index overwritten: %q", got)
	}
}

func TestSetIndexContentRespectsAutocrlf(t *testing.T) {
	dir, run := newTestRepo(t)
	run("config", "core.autocrlf", "true")
	writeFile(t, dir, "a.txt", "one\r\ntwo\r\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "one\r\ntwo\r\nthree\r\nfour\r\n")
	r := openTest(t, dir)

	// The view shows both sides in working-file form (CRLF).
	d, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Old != "one\r\ntwo\r\n" {
		t.Fatalf("index side = %q, want CRLF form", d.Old)
	}
	if err := r.SetIndexContent(bg, "a.txt", d.Old, "one\r\ntwo\r\nthree\r\n"); err != nil {
		t.Fatal(err)
	}
	if got := indexText(run, "a.txt"); got != "one\ntwo\nthree\n" {
		t.Fatalf("index blob = %q, want LF", got)
	}
	// The staged view now reads back in CRLF form, so a second step is not stale.
	d2, err := r.FileDiff(bg, vcs.DiffRequest{Path: "a.txt", Staged: true})
	if err != nil {
		t.Fatal(err)
	}
	if d2.New != "one\r\ntwo\r\nthree\r\n" {
		t.Fatalf("staged new = %q", d2.New)
	}
	if err := r.SetIndexContent(bg, "a.txt", d2.New, "one\r\ntwo\r\n"); err != nil {
		t.Fatal(err)
	}
	if got := indexText(run, "a.txt"); got != "one\ntwo\n" {
		t.Fatalf("index blob after unstage = %q", got)
	}
}

func TestSetIndexContentNewFile(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "base.txt", "x\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "new.txt", "a\nb\nc\n")
	r := openTest(t, dir)

	// Untracked: the index side is absent ("").
	if err := r.SetIndexContent(bg, "new.txt", "", "a\n"); err != nil {
		t.Fatal(err)
	}
	if got := indexText(run, "new.txt"); got != "a\n" {
		t.Fatalf("index = %q", got)
	}
	if mode := strings.Fields(run("ls-files", "--stage", "--", "new.txt"))[0]; mode != "100644" {
		t.Fatalf("mode = %s", mode)
	}
	st, err := r.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Staged) != 1 || st.Staged[0].Kind != vcs.Added || len(st.Unstaged) != 1 || st.Unstaged[0].Kind != vcs.Modified {
		t.Fatalf("status = %+v", st)
	}

	// Unstaging every line of a file HEAD does not have removes it from the
	// index again (untracked), instead of leaving an empty added file.
	if err := r.SetIndexContent(bg, "new.txt", "a\n", ""); err != nil {
		t.Fatal(err)
	}
	if out := run("ls-files", "--stage", "--", "new.txt"); out != "" {
		t.Fatalf("still in index: %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "new.txt")); string(b) != "a\nb\nc\n" {
		t.Fatalf("working file changed: %q", b)
	}
}

func TestSetIndexContentIntentToAdd(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "base.txt", "x\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "new.txt", "a\nb\n")
	run("add", "-N", "new.txt") // intent-to-add: index entry with empty content
	r := openTest(t, dir)

	if err := r.SetIndexContent(bg, "new.txt", "", "b\n"); err != nil {
		t.Fatal(err)
	}
	if got := indexText(run, "new.txt"); got != "b\n" {
		t.Fatalf("index = %q", got)
	}
	// The intent-to-add flag is gone: the content is really staged.
	if out := run("diff", "--cached", "--name-only"); strings.TrimSpace(out) != "new.txt" {
		t.Fatalf("diff --cached = %q", out)
	}
}

func TestSetIndexContentKeepsExecutableMode(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "run.sh", "echo 1\n")
	run("add", ".")
	run("update-index", "--chmod=+x", "run.sh")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "run.sh", "echo 1\necho 2\necho 3\n")
	r := openTest(t, dir)

	if err := r.SetIndexContent(bg, "run.sh", "echo 1\n", "echo 1\necho 2\n"); err != nil {
		t.Fatal(err)
	}
	if mode := strings.Fields(run("ls-files", "--stage", "--", "run.sh"))[0]; mode != "100755" {
		t.Fatalf("mode = %s, want 100755", mode)
	}
	if got := indexText(run, "run.sh"); got != "echo 1\necho 2\n" {
		t.Fatalf("index = %q", got)
	}
}

func TestSetIndexContentRefusesConflict(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "base\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "a.txt", "other\n")
	run("commit", "-q", "-am", "other")
	run("checkout", "-q", "main")
	writeFile(t, dir, "a.txt", "main\n")
	run("commit", "-q", "-am", "main")
	cmd := exec.Command("git", "merge", "other")
	cmd.Dir = dir
	_ = cmd.Run() // conflicts
	r := openTest(t, dir)

	err := r.SetIndexContent(bg, "a.txt", "", "x\n")
	if !isCode(err, "line_staging_unsupported") {
		t.Fatalf("err = %v, want line_staging_unsupported", err)
	}
}

func TestSetWorkingContentDiscardsLines(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\ntwo\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "one\nTWO\nthree\n")
	r := openTest(t, dir)

	if err := r.SetWorkingContent(bg, "a.txt", "one\nTWO\nthree\n", "one\ntwo\nthree\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\ntwo\nthree\n" {
		t.Fatalf("working = %q", b)
	}
	// No temp files are left behind.
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.Name() != ".git" && e.Name() != "a.txt" {
			t.Fatalf("leftover file %s", e.Name())
		}
	}
	if got := indexText(run, "a.txt"); got != "one\ntwo\n" {
		t.Fatalf("index changed: %q", got)
	}
}

func TestSetWorkingContentRejectsStale(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "one\nedited later\n")
	r := openTest(t, dir)

	err := r.SetWorkingContent(bg, "a.txt", "one\nseen\n", "one\n")
	if !isCode(err, "content_changed") {
		t.Fatalf("err = %v, want content_changed", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\nedited later\n" {
		t.Fatalf("working file overwritten: %q", b)
	}
}

func TestSetWorkingContentKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no executable bit on Windows")
	}
	dir, run := newTestRepo(t)
	writeFile(t, dir, "run.sh", "echo 1\n")
	p := filepath.Join(dir, "run.sh")
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "run.sh", "echo 1\necho 2\n")
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	r := openTest(t, dir)
	if err := r.SetWorkingContent(bg, "run.sh", "echo 1\necho 2\n", "echo 1\n"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v", fi.Mode().Perm())
	}
}

func TestSetWorkingContentRestoresDeletedFile(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "one\ntwo\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	r := openTest(t, dir)
	// Deleted file: the working side is absent (""); reverting one deleted line recreates it.
	if err := r.SetWorkingContent(bg, "a.txt", "", "two\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "two\n" {
		t.Fatalf("working = %q", b)
	}
}

func TestLineStagingRefusesNonUTF8(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "caf\xe9\n")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	writeFile(t, dir, "a.txt", "caf\xe9\nmore\n")
	r := openTest(t, dir)
	// The UI receives U+FFFD for the invalid byte, so the text can never match.
	if err := r.SetIndexContent(bg, "a.txt", "caf�\n", "caf�\nmore\n"); !isCode(err, "line_staging_unsupported") {
		t.Fatalf("index err = %v", err)
	}
	if err := r.SetWorkingContent(bg, "a.txt", "caf�\nmore\n", "caf�\n"); !isCode(err, "line_staging_unsupported") {
		t.Fatalf("working err = %v", err)
	}
}

func TestLineStagingRejectsBadPath(t *testing.T) {
	dir, _ := newTestRepo(t)
	r := openTest(t, dir)
	for _, p := range []string{"../x", ".git/config", ""} {
		if err := r.SetWorkingContent(bg, p, "", "x"); err == nil {
			t.Fatalf("%q: no error", p)
		}
		if err := r.SetIndexContent(bg, p, "", "x"); err == nil {
			t.Fatalf("%q: no error", p)
		}
	}
}

func TestSetIndexContentStagedDeletionTakesHeadMode(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "run.sh", "echo 1\necho 2\n")
	run("add", ".")
	run("update-index", "--chmod=+x", "run.sh")
	run("commit", "-q", "-m", "init")
	run("rm", "-q", "--cached", "run.sh") // staged deletion; HEAD has 100755
	r := openTest(t, dir)

	// Unstaging one deleted line: the index side is absent ("").
	if err := r.SetIndexContent(bg, "run.sh", "", "echo 1\n"); err != nil {
		t.Fatal(err)
	}
	if mode := strings.Fields(run("ls-files", "--stage", "--", "run.sh"))[0]; mode != "100755" {
		t.Fatalf("mode = %s, want HEAD's 100755", mode)
	}
}
