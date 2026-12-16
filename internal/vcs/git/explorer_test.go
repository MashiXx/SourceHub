package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

var _ vcs.Explorer = (*Repo)(nil)
var _ vcs.ExplorerHistorian = (*Repo)(nil)

func entryMap(t *testing.T, snap vcs.ExplorerSnapshot) map[string]vcs.ExplorerEntry {
	t.Helper()
	m := map[string]vcs.ExplorerEntry{}
	for i, e := range snap.Entries {
		if _, dup := m[e.Path]; dup {
			t.Errorf("duplicate entry %q", e.Path)
		}
		if i > 0 && snap.Entries[i-1].Path >= e.Path {
			t.Errorf("entries not sorted: %q before %q", snap.Entries[i-1].Path, e.Path)
		}
		m[e.Path] = e
	}
	return m
}

func wantLocal(t *testing.T, m map[string]vcs.ExplorerEntry, path, local string, dir bool) {
	t.Helper()
	e, ok := m[path]
	if !ok {
		t.Errorf("%q: missing from snapshot", path)
		return
	}
	if e.Local != local || e.Dir != dir {
		t.Errorf("%q: got local=%q dir=%v, want %q dir=%v", path, e.Local, e.Dir, local, dir)
	}
}

func TestGitExplorerStates(t *testing.T) {
	dir, run := newTestRepo(t)
	for _, f := range []string{"unchanged.txt", "mod.txt", "gone.txt", "staged-del.txt", "ren-old.txt", "conflict.txt", "sub/inner.txt"} {
		writeFile(t, dir, f, "base "+f+"\n")
	}
	writeFile(t, dir, ".gitignore", "build/\n*.log\n")
	run("add", ".")
	run("commit", "-qm", "base")
	run("checkout", "-q", "-b", "other")
	writeFile(t, dir, "conflict.txt", "other\n")
	run("commit", "-qam", "other")
	run("checkout", "-q", "main")
	writeFile(t, dir, "conflict.txt", "main\n")
	run("commit", "-qam", "main")
	// The merge stops on the conflict (non-zero exit): run it without failing.
	mergeNoFail(t, dir, "other")

	writeFile(t, dir, "mod.txt", "changed\n")
	writeFile(t, dir, "added.txt", "new\n")
	run("add", "added.txt")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	run("rm", "-q", "staged-del.txt")
	run("mv", "ren-old.txt", "ren-new.txt")
	writeFile(t, dir, "new.txt", "untracked\n")
	writeFile(t, dir, "build/out.o", "obj")
	writeFile(t, dir, "build/deep/x.o", "obj")
	writeFile(t, dir, "x.log", "log")

	snap, err := openTest(t, dir).ExplorerTree(bg)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Truncated {
		t.Error("unexpected truncation")
	}
	m := entryMap(t, snap)
	wantLocal(t, m, "unchanged.txt", vcs.LocalUnchanged, false)
	wantLocal(t, m, "mod.txt", vcs.LocalModified, false)
	wantLocal(t, m, "added.txt", vcs.LocalAdded, false)
	wantLocal(t, m, "gone.txt", vcs.LocalMissing, false)
	wantLocal(t, m, "staged-del.txt", vcs.LocalDeleted, false)
	wantLocal(t, m, "ren-new.txt", vcs.LocalRenamed, false)
	wantLocal(t, m, "new.txt", vcs.LocalUntracked, false)
	wantLocal(t, m, "build", vcs.LocalIgnored, true)
	wantLocal(t, m, "x.log", vcs.LocalIgnored, false)
	wantLocal(t, m, "conflict.txt", vcs.LocalConflicted, false)
	wantLocal(t, m, "sub", vcs.LocalUnchanged, true)
	wantLocal(t, m, "sub/inner.txt", vcs.LocalUnchanged, false)
	for _, p := range []string{"ren-old.txt", "build/out.o", "build/deep", "build/deep/x.o", ".git"} {
		if _, ok := m[p]; ok {
			t.Errorf("%q should not be listed", p)
		}
	}
	if got, want := m["unchanged.txt"].Size, int64(len("base unchanged.txt\n")); got != want {
		t.Errorf("size = %d, want %d", got, want)
	}
	if m["gone.txt"].Size != 0 || m["sub"].Size != 0 {
		t.Error("missing files and folders must have size 0")
	}
}

func mergeNoFail(t *testing.T, dir, ref string) {
	t.Helper()
	r := NewRunner("git")
	_, _ = r.Run(bg, dir, "-c", "user.name=T", "-c", "user.email=t@e", "merge", "--no-edit", ref)
}

func TestGitExplorerSubmoduleIsDir(t *testing.T) {
	sub, srun := newTestRepo(t)
	writeFile(t, sub, "s.txt", "s\n")
	srun("add", ".")
	srun("commit", "-qm", "s")
	dir, run := newTestRepo(t)
	run("-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "mods/lib")
	run("commit", "-qm", "sub")
	writeFile(t, dir, "mods/lib/s.txt", "changed\n")
	m := entryMap(t, mustTree(t, dir))
	wantLocal(t, m, "mods", vcs.LocalUnchanged, true)
	wantLocal(t, m, "mods/lib", vcs.LocalModified, true)
	if _, ok := m["mods/lib/s.txt"]; ok {
		t.Error("submodule contents must not be listed")
	}
}

func mustTree(t *testing.T, dir string) vcs.ExplorerSnapshot {
	t.Helper()
	snap, err := openTest(t, dir).ExplorerTree(bg)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestGitExplorerRemote(t *testing.T) {
	up, urun := newTestRepo(t)
	writeFile(t, up, "a.txt", "a\n")
	writeFile(t, up, "gone.txt", "g\n")
	urun("add", ".")
	urun("commit", "-qm", "one")

	parent := t.TempDir()
	gitIn(t, parent)("clone", "-q", up, "wc")
	wc := filepath.Join(parent, "wc")
	r := openTest(t, wc)

	rem, err := r.ExplorerRemote(bg)
	if err != nil || len(rem) != 0 {
		t.Fatalf("up to date: %v %v", rem, err)
	}

	writeFile(t, up, "a.txt", "a2\n")
	writeFile(t, up, "b.txt", "b\n")
	urun("rm", "-q", "gone.txt")
	urun("add", ".")
	urun("commit", "-qm", "two")
	gitIn(t, wc)("fetch", "-q")

	rem, err = r.ExplorerRemote(bg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range rem {
		got[e.Path] = e.State
		if e.Rev == "" {
			t.Errorf("%s: empty rev", e.Path)
		}
	}
	want := map[string]string{"a.txt": "modified", "b.txt": "added", "gone.txt": "deleted"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("remote = %v, want %v", got, want)
	}

	// No upstream: empty, not an error.
	lone, lrun := newTestRepo(t)
	writeFile(t, lone, "x", "x")
	lrun("add", ".")
	lrun("commit", "-qm", "x")
	if rem, err := openTest(t, lone).ExplorerRemote(bg); err != nil || len(rem) != 0 {
		t.Errorf("no upstream: %v %v", rem, err)
	}
	// Unborn branch: empty too.
	empty, _ := newTestRepo(t)
	if rem, err := openTest(t, empty).ExplorerRemote(bg); err != nil || len(rem) != 0 {
		t.Errorf("unborn: %v %v", rem, err)
	}
}

func TestGitExplorerLastCommits(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, dir, "d/x.txt", "x\n")
	run("add", ".")
	run("commit", "-qm", "first")
	first := strings.TrimSpace(run("rev-parse", "HEAD"))
	writeFile(t, dir, "b.txt", "b\n")
	run("add", ".")
	run("commit", "-qm", "second")
	second := strings.TrimSpace(run("rev-parse", "HEAD"))
	writeFile(t, dir, "untracked.txt", "u")

	r := openTest(t, dir)
	got, err := r.ExplorerLastCommits(bg, []string{"a.txt", "b.txt", "d", "untracked.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got["a.txt"].Hash != first || got["b.txt"].Hash != second || got["d"].Hash != first {
		t.Errorf("hashes: a=%s b=%s d=%s, want a=d=%s b=%s", got["a.txt"].Hash, got["b.txt"].Hash, got["d"].Hash, first, second)
	}
	if got["b.txt"].Subject != "second" || got["b.txt"].Author != "Test" || got["b.txt"].Time == 0 || got["b.txt"].ShortHash == "" {
		t.Errorf("commit fields: %+v", got["b.txt"])
	}
	if _, ok := got["untracked.txt"]; ok {
		t.Error("untracked path must be absent")
	}

	many := make([]string, vcs.ExplorerLastCommitsMax+1)
	for i := range many {
		many[i] = fmt.Sprintf("f%d.txt", i)
	}
	if _, err := r.ExplorerLastCommits(bg, many); apperr.Code(err) != "invalid_request" {
		t.Errorf("501 paths: err = %v, want invalid_request", err)
	}
	if got, err := r.ExplorerLastCommits(bg, many[:vcs.ExplorerLastCommitsMax]); err != nil || len(got) != 0 {
		t.Errorf("500 unknown paths: %v %v", got, err)
	}

	empty, _ := newTestRepo(t)
	if got, err := openTest(t, empty).ExplorerLastCommits(bg, []string{"a"}); err != nil || len(got) != 0 {
		t.Errorf("unborn: %v %v", got, err)
	}
}

func TestExplorerOddNames(t *testing.T) {
	dir, run := newTestRepo(t)
	names := []string{"tệp mới.txt", "a@b.txt", "-dash.txt", "with space/x.txt"}
	for _, n := range names {
		writeFile(t, dir, n, "v1 "+n)
	}
	run("add", "--", ".")
	run("commit", "-qm", "odd")
	for _, n := range names {
		writeFile(t, dir, n, "v2 "+n)
	}
	writeFile(t, dir, "mới/@new -x.txt", "u")
	r := openTest(t, dir)
	m := entryMap(t, mustTree(t, dir))
	for _, n := range names {
		wantLocal(t, m, n, vcs.LocalModified, false)
	}
	wantLocal(t, m, "with space", vcs.LocalUnchanged, true)
	wantLocal(t, m, "mới/@new -x.txt", vcs.LocalUntracked, false)
	wantLocal(t, m, "mới", vcs.LocalUntracked, true) // only untracked content

	got, err := r.ExplorerLastCommits(bg, append(append([]string{}, names...), "with space"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(names)+1 {
		t.Errorf("last commits for odd names: %v", got)
	}
}

func TestExplorerTruncates(t *testing.T) {
	old := vcs.ExplorerMaxEntries
	vcs.ExplorerMaxEntries = 3
	t.Cleanup(func() { vcs.ExplorerMaxEntries = old })
	dir, run := newTestRepo(t)
	for _, f := range []string{"a.txt", "b/c.txt", "b/d.txt", "e.txt", "f.txt"} {
		writeFile(t, dir, f, f)
	}
	run("add", ".")
	run("commit", "-qm", "x")
	snap := mustTree(t, dir)
	if !snap.Truncated || len(snap.Entries) != 3 {
		t.Fatalf("truncated=%v entries=%v", snap.Truncated, snap.Entries)
	}
	var paths []string
	for _, e := range snap.Entries {
		paths = append(paths, e.Path)
	}
	if strings.Join(paths, ",") != "a.txt,b,b/c.txt" {
		t.Errorf("kept %v (a folder must precede its contents)", paths)
	}
}

// countRecords counts the commit records last-commits walks deliver.
func countRecords(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	onLastCommitRecord = func() { n.Add(1) }
	t.Cleanup(func() { onLastCommitRecord = nil })
	return &n
}

func TestGitExplorerLastCommitsSkipsPathsNotInHead(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "keep.txt", "k\n")
	writeFile(t, dir, "gone.txt", "g\n")
	writeFile(t, dir, ".gitignore", "*.log\n")
	run("add", ".")
	run("commit", "-qm", "one")
	run("rm", "-q", "gone.txt")
	run("commit", "-qm", "two")
	writeFile(t, dir, "untracked.txt", "u")
	writeFile(t, dir, "x.log", "ignored")
	writeFile(t, dir, "staged.txt", "s")
	run("add", "staged.txt")

	n := countRecords(t)
	start := time.Now()
	got, err := openTest(t, dir).ExplorerLastCommits(bg, []string{"untracked.txt", "x.log", "gone.txt", "staged.txt", "nope/deep"})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want nothing", got, err)
	}
	if n.Load() != 0 {
		t.Errorf("a history walk ran for paths not in HEAD (%d records)", n.Load())
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

// fastImport writes n commits on main: commit i changes noise.txt; the
// last one also changes src/deep/x.txt.
func fastImport(t *testing.T, dir string, n int) {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "commit refs/heads/main\nmark :%d\ncommitter T <t@e> %d +0000\ndata 2\nc\n", i, 1700000000+i)
		if i > 1 {
			fmt.Fprintf(&b, "from :%d\n", i-1)
		}
		fmt.Fprintf(&b, "M 100644 inline noise.txt\ndata %d\n%d\n", len(strconv.Itoa(i))+1, i)
		if i == 1 || i == n {
			fmt.Fprintf(&b, "M 100644 inline src/deep/x.txt\ndata %d\n%d\n", len(strconv.Itoa(i))+1, i)
		}
		b.WriteString("\n")
	}
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(b.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v\n%s", err, out)
	}
	gitIn(t, dir)("reset", "-q", "--hard", "main")
}

func TestGitExplorerLastCommitsStopsEarly(t *testing.T) {
	const commits = 20000
	dir, run := newTestRepo(t)
	fastImport(t, dir, commits)
	head := strings.TrimSpace(run("rev-parse", "HEAD"))

	n := countRecords(t)
	got, err := openTest(t, dir).ExplorerLastCommits(bg, []string{"src", "src/deep", "noise.txt"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"src", "src/deep", "noise.txt"} {
		if got[p].Hash != head {
			t.Errorf("%s: %q, want HEAD %s (a folder resolves to its latest commit)", p, got[p].Hash, head)
		}
	}
	if n.Load() >= commits/2 {
		t.Errorf("the walk was not stopped: %d of %d records delivered", n.Load(), commits)
	}
	t.Logf("records delivered: %d of %d", n.Load(), commits)
}

func TestGitExplorerLastCommitsTimeoutIsPartial(t *testing.T) {
	dir, run := newTestRepo(t)
	writeFile(t, dir, "a.txt", "a\n")
	run("add", ".")
	run("commit", "-qm", "one")
	old := lastCommitsTimeout
	lastCommitsTimeout = time.Nanosecond
	t.Cleanup(func() { lastCommitsTimeout = old })
	got, err := openTest(t, dir).ExplorerLastCommits(bg, []string{"a.txt"})
	if err != nil || got == nil {
		t.Errorf("timeout: got %v, %v; want partial results, no error", got, err)
	}
}

func TestGitExplorerLastCommitsQuotedName(t *testing.T) {
	dir, run := newTestRepo(t)
	names := []string{`q"uote.txt`, `back\slash.txt`, "tab\there.txt"}
	if runtime.GOOS == "windows" {
		names = []string{"tệp \u00e9.txt", "semi;colon.txt"} // '"', '\\' and tabs are not valid Windows names
	}
	for _, nm := range names {
		writeFile(t, dir, nm, "x")
	}
	run("add", ".")
	run("commit", "-qm", "odd")
	got, err := openTest(t, dir).ExplorerLastCommits(bg, names)
	if err != nil || len(got) != len(names) {
		t.Errorf("got %v, %v", got, err)
	}
}
