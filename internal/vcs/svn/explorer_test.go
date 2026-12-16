package svn

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

var _ vcs.Explorer = (*Repo)(nil)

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
		if e.Path == "" || strings.Contains(e.Path, "\\") || strings.HasPrefix(e.Path, "./") {
			t.Errorf("bad path %q", e.Path)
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

func mustTree(t *testing.T, r *Repo) vcs.ExplorerSnapshot {
	t.Helper()
	snap, err := r.ExplorerTree(bg)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestSVNExplorerStates(t *testing.T) {
	f := newFixture(t)
	for _, p := range []string{"unchanged.txt", "mod.txt", "gone.txt", "del.txt", "rep.txt", "mv-old.txt", "lock.txt", "conflict.txt", "dir/inner.txt"} {
		writeFile(t, f.wc, p, "base "+p+"\n")
	}
	commitAll(t, f.wc, "base") // r2
	sv(t, f.wc, "update")
	sv(t, f.wc, "propset", "svn:ignore", "*.log\nbuild", ".")
	sv(t, f.wc, "commit", "-m", "ignore") // r3

	// A conflict: another working copy changes conflict.txt first.
	other := f.checkout(t, "other")
	writeFile(t, other, "conflict.txt", "theirs\n")
	sv(t, other, "commit", "-m", "theirs") // r4
	writeFile(t, f.wc, "conflict.txt", "mine\n")
	sv(t, f.wc, "update", "--accept", "postpone")

	writeFile(t, f.wc, "mod.txt", "changed\n")
	writeFile(t, f.wc, "added.txt", "new\n")
	sv(t, f.wc, "add", "added.txt")
	if err := os.Remove(filepath.Join(f.wc, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	sv(t, f.wc, "rm", "del.txt")
	sv(t, f.wc, "rm", "rep.txt")
	writeFile(t, f.wc, "rep.txt", "again\n")
	sv(t, f.wc, "add", "rep.txt")
	sv(t, f.wc, "mv", "mv-old.txt", "mv-new.txt")
	sv(t, f.wc, "lock", "lock.txt", "-m", "mine")
	writeFile(t, f.wc, "new.txt", "u\n")
	writeFile(t, f.wc, "newdir/a.txt", "u\n")
	writeFile(t, f.wc, "x.log", "log")
	writeFile(t, f.wc, "build/out.o", "obj")

	snap := mustTree(t, f.repo)
	m := entryMap(t, snap)
	wantLocal(t, m, "unchanged.txt", vcs.LocalUnchanged, false)
	wantLocal(t, m, "mod.txt", vcs.LocalModified, false)
	wantLocal(t, m, "added.txt", vcs.LocalAdded, false)
	wantLocal(t, m, "gone.txt", vcs.LocalMissing, false)
	wantLocal(t, m, "del.txt", vcs.LocalDeleted, false)
	wantLocal(t, m, "rep.txt", vcs.LocalReplaced, false)
	wantLocal(t, m, "mv-new.txt", vcs.LocalRenamed, false)
	wantLocal(t, m, "lock.txt", vcs.LocalUnchanged, false)
	wantLocal(t, m, "conflict.txt", vcs.LocalConflicted, false)
	wantLocal(t, m, "new.txt", vcs.LocalUntracked, false)
	wantLocal(t, m, "newdir", vcs.LocalUntracked, true)
	wantLocal(t, m, "newdir/a.txt", vcs.LocalUntracked, false)
	wantLocal(t, m, "x.log", vcs.LocalIgnored, false)
	wantLocal(t, m, "build", vcs.LocalIgnored, true)
	wantLocal(t, m, "dir", vcs.LocalUnchanged, true)
	wantLocal(t, m, "dir/inner.txt", vcs.LocalUnchanged, false)
	if _, ok := m["build/out.o"]; ok {
		t.Error("ignored folder contents must not be listed")
	}
	for p := range m {
		if strings.Contains(p, ".svn") {
			t.Errorf("admin path listed: %q", p)
		}
	}
	u := m["unchanged.txt"]
	if u.LastRev != "2" || u.Author == "" || u.Size != int64(len("base unchanged.txt\n")) {
		t.Errorf("unchanged.txt = %+v", u)
	}
	if m["conflict.txt"].LastRev != "4" {
		t.Errorf("conflict.txt rev = %q, want 4", m["conflict.txt"].LastRev)
	}
	if m["lock.txt"].LockOwner == "" || m["unchanged.txt"].LockOwner != "" {
		t.Errorf("lock owners: lock.txt=%q unchanged.txt=%q", m["lock.txt"].LockOwner, m["unchanged.txt"].LockOwner)
	}
	if m["gone.txt"].Size != 0 || m["dir"].Size != 0 {
		t.Error("missing files and folders must have size 0")
	}
}

func TestSVNExplorerRemote(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "a\n")
	writeFile(t, f.wc, "gone.txt", "g\n")
	commitAll(t, f.wc, "base") // r2
	rem, err := f.repo.ExplorerRemote(bg)
	if err != nil || len(rem) != 0 {
		t.Fatalf("up to date: %v %v", rem, err)
	}

	other := f.checkout(t, "other")
	writeFile(t, other, "a.txt", "a2\n")
	writeFile(t, other, "b.txt", "b\n")
	sv(t, other, "add", "b.txt")
	sv(t, other, "rm", "gone.txt")
	sv(t, other, "commit", "-m", "theirs") // r3

	rem, err = f.repo.ExplorerRemote(bg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range rem {
		got[e.Path] = e.State + "@" + e.Rev
	}
	want := map[string]string{"a.txt": "modified@3", "b.txt": "added@3", "gone.txt": "deleted@3"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("remote = %v, want %v", got, want)
	}
}

func TestExplorerOddNames(t *testing.T) {
	f := newFixture(t)
	names := []string{"tệp mới.txt", "a@b.txt", "-dash.txt", "with space/x.txt"}
	for _, n := range names {
		writeFile(t, f.wc, n, "v1 "+n)
	}
	commitAll(t, f.wc, "odd")
	for _, n := range names {
		writeFile(t, f.wc, n, "v2 "+n)
	}
	writeFile(t, f.wc, "mới/@new -x.txt", "u")
	m := entryMap(t, mustTree(t, f.repo))
	for _, n := range names {
		wantLocal(t, m, n, vcs.LocalModified, false)
	}
	wantLocal(t, m, "with space", vcs.LocalUnchanged, true)
	wantLocal(t, m, "mới", vcs.LocalUntracked, true)
	wantLocal(t, m, "mới/@new -x.txt", vcs.LocalUntracked, false)

	// Remote state with odd names.
	other := f.checkout(t, "other")
	for _, n := range names {
		writeFile(t, other, n, "v3 "+n)
	}
	sv(t, other, "commit", "-m", "theirs")
	rem, err := f.repo.ExplorerRemote(bg)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range rem {
		seen[e.Path] = e.State == "modified"
	}
	for _, n := range names {
		if !seen[n] {
			t.Errorf("remote: %q not reported modified (%v)", n, rem)
		}
	}
}

func TestExplorerTruncates(t *testing.T) {
	old := vcs.ExplorerMaxEntries
	vcs.ExplorerMaxEntries = 3
	t.Cleanup(func() { vcs.ExplorerMaxEntries = old })
	f := newFixture(t)
	for _, p := range []string{"a.txt", "b/c.txt", "b/d.txt", "e.txt", "f.txt"} {
		writeFile(t, f.wc, p, p)
	}
	commitAll(t, f.wc, "x")
	snap := mustTree(t, f.repo)
	var paths []string
	for _, e := range snap.Entries {
		paths = append(paths, e.Path)
	}
	if !snap.Truncated || strings.Join(paths, ",") != "a.txt,b,b/c.txt" {
		t.Errorf("truncated=%v kept %v", snap.Truncated, paths)
	}
}
