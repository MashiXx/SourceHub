package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/fsx"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
)

// writeSettings writes raw settings JSON and returns an App reading it (no watcher, fake opener).
func appWithSettings(t *testing.T, raw string) (*App, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewApp(path, nil)
	a.watch = nil
	a.openRepo = func(root string, kind vcs.Kind) (vcs.Repository, error) { return &fakeRepo{root: root}, nil }
	t.Cleanup(func() { shutdownApp(a) })
	return a, path
}

func jsonPath(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }

func projectPaths(ps []ProjectView) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Path
	}
	return out
}

// Settings written before projects existed: the list is seeded once from Recent, then the
// open tabs that are not recent, all unsorted; "tabs" is the default navigation.
func TestProjectsSeedFromRecent(t *testing.T) {
	r1, r2, tab := makeRepoDir(t, ".git"), makeRepoDir(t, ".svn"), makeRepoDir(t, ".git")
	raw := `{"recent":[{"path":"` + jsonPath(r1) + `","name":"one","kind":"git","openedAt":2},` +
		`{"path":"` + jsonPath(r2) + `","name":"two","kind":"svn","openedAt":1}],` +
		`"openTabs":["` + jsonPath(r1) + `","` + jsonPath(tab) + `"],"kindChoice":{},"theme":"dark"}`
	a, path := appWithSettings(t, raw)
	st := a.Projects()
	if st.Nav != "tabs" {
		t.Fatalf("nav = %q, want tabs", st.Nav)
	}
	if got := projectPaths(st.Projects); len(got) != 3 || got[0] != r1 || got[1] != r2 || got[2] != tab {
		t.Fatalf("projects = %v", got)
	}
	p := st.Projects[1]
	if p.Name != "two" || p.Kind != vcs.KindSVN || p.Group != "" || p.Order != 1 || p.Missing {
		t.Fatalf("seeded project = %+v", p)
	}
	if st.Projects[2].Name != filepath.Base(tab) {
		t.Fatalf("tab-only project name = %q", st.Projects[2].Name)
	}
	if st.Projects[0].ID != repoID(r1) {
		t.Fatalf("id = %q, want %q", st.Projects[0].ID, repoID(r1))
	}
	if len(st.Groups) != 0 {
		t.Fatalf("groups = %+v", st.Groups)
	}

	// Seeded once: an explicitly empty list stays empty.
	if err := a.SaveProjects([]settings.Project{}, nil); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Projects == nil || len(s.Projects) != 0 {
		t.Fatalf("saved projects = %#v", s.Projects)
	}
	b := NewApp(path, nil)
	if n := len(b.Projects().Projects); n != 0 {
		t.Fatalf("re-seeded %d projects", n)
	}
}

// Paths differing only by case are one project on a case-insensitive volume; a folder that
// vanished is listed as missing instead of being dropped.
func TestProjectsDedupAndMissing(t *testing.T) {
	old := fsx.CaseInsensitive
	t.Cleanup(func() { fsx.CaseInsensitive = old })
	fsx.CaseInsensitive = func(string) bool { return true }

	keep := makeRepoDir(t, ".git")
	gone := makeRepoDir(t, ".git")
	upper := strings.ToUpper(keep)
	if upper == keep {
		upper = strings.ToLower(keep)
	}
	a, _ := appWithSettings(t, `{"recent":[],"openTabs":[],"projects":[],"groups":[]}`)
	err := a.SaveProjects([]settings.Project{
		{Path: keep, Name: "first", Kind: vcs.KindGit},
		{Path: upper, Name: "dup", Kind: vcs.KindGit},
		{Path: gone, Name: "gone", Kind: vcs.KindGit},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	st := a.Projects()
	if len(st.Projects) != 2 {
		t.Fatalf("projects = %+v", st.Projects)
	}
	if st.Projects[0].Name != "first" || st.Projects[0].Missing {
		t.Fatalf("kept = %+v", st.Projects[0])
	}
	if st.Projects[1].Name != "gone" || !st.Projects[1].Missing {
		t.Fatalf("vanished folder = %+v", st.Projects[1])
	}

	// Opening the case-variant path does not add a second entry either.
	if _, err := a.OpenRepo(upper); err != nil {
		t.Fatal(err)
	}
	if n := len(a.Projects().Projects); n != 2 {
		t.Fatalf("after open: %d projects", n)
	}
}

func TestOpenRepoAddsProject(t *testing.T) {
	a, rec, _, _ := newTestApp(t)
	if err := a.SaveProjects([]settings.Project{}, []settings.ProjectGroup{{ID: "g1", Name: "Work"}}); err != nil {
		t.Fatal(err)
	}
	d1, d2 := makeRepoDir(t, ".git"), makeRepoDir(t, ".git")
	if _, err := a.OpenRepo(d1); err != nil {
		t.Fatal(err)
	}
	// The user files d1 into a group; reopening it later must not move it back.
	if err := a.SaveProjects([]settings.Project{{Path: d1, Name: "renamed", Kind: vcs.KindGit, Group: "g1"}}, []settings.ProjectGroup{{ID: "g1", Name: "Work"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenRepo(d2); err != nil {
		t.Fatal(err)
	}
	info, err := a.OpenRepo(d1)
	if err != nil {
		t.Fatal(err)
	}
	st := a.Projects()
	if len(st.Projects) != 2 {
		t.Fatalf("projects = %+v", st.Projects)
	}
	byPath := map[string]ProjectView{}
	for _, p := range st.Projects {
		byPath[p.Path] = p
	}
	if p := byPath[d1]; p.Group != "g1" || p.Name != "renamed" || p.ID != info.ID {
		t.Fatalf("d1 = %+v", p)
	}
	if p := byPath[d2]; p.Group != "" || p.Name != filepath.Base(d2) || p.Kind != vcs.KindGit {
		t.Fatalf("d2 = %+v", p)
	}
	n := 0
	rec.mu.Lock()
	for _, e := range rec.events {
		if e.name == EventProjectsChanged {
			n++
		}
	}
	rec.mu.Unlock()
	if n != 2 { // d1 and d2 were added; the reopen changed nothing
		t.Fatalf("projects:changed emitted %d times, want 2", n)
	}
}

func TestSaveProjectsRejectsBadGroup(t *testing.T) {
	a, _, path, _ := newTestApp(t)
	d1, d2 := makeRepoDir(t, ".git"), makeRepoDir(t, ".git")
	err := a.SaveProjects([]settings.Project{
		{Path: d1, Name: "a", Kind: vcs.KindGit, Group: "nope"},
		{Path: d2, Name: "b", Kind: vcs.KindGit, Group: "g1"},
	}, []settings.ProjectGroup{{ID: "g1", Name: "Work"}, {ID: "", Name: "no id"}, {ID: "g1", Name: "dup id"}})
	if err != nil {
		t.Fatal(err)
	}
	st := a.Projects()
	if len(st.Groups) != 1 || st.Groups[0].Name != "Work" {
		t.Fatalf("groups = %+v", st.Groups)
	}
	if st.Projects[0].Group != "" || st.Projects[1].Group != "g1" {
		t.Fatalf("projects = %+v", st.Projects)
	}
	s, err := settings.Load(path)
	if err != nil || len(s.Groups) != 1 || s.Projects[0].Group != "" {
		t.Fatalf("saved = %+v %v", s, err)
	}

	// Malformed requests are refused and change nothing.
	bad := [][]settings.Project{
		{{Path: "", Name: "x", Kind: vcs.KindGit}},
		{{Path: "relative/dir", Name: "x", Kind: vcs.KindGit}},
		{{Path: d1, Name: "x", Kind: "hg"}},
	}
	for _, ps := range bad {
		if err := a.SaveProjects(ps, nil); apperr.Code(err) != "invalid_request" {
			t.Fatalf("SaveProjects(%+v) = %v, want invalid_request", ps, err)
		}
	}
	if n := len(a.Projects().Projects); n != 2 {
		t.Fatalf("a refused save changed the list: %d", n)
	}
}

func TestSetProjectNavValidates(t *testing.T) {
	a, _, path, _ := newTestApp(t)
	if err := a.SetProjectNav("list"); err != nil {
		t.Fatal(err)
	}
	if a.Projects().Nav != "list" {
		t.Fatal("nav not list")
	}
	for _, bad := range []string{"", "tree", "LIST"} {
		if err := a.SetProjectNav(bad); apperr.Code(err) != "invalid_request" {
			t.Fatalf("SetProjectNav(%q) = %v", bad, err)
		}
	}
	s, err := settings.Load(path)
	if err != nil || s.ProjectNav != "list" {
		t.Fatalf("saved nav = %q (%v)", s.ProjectNav, err)
	}
	if !isWireJSON(a.SetProjectNav("x").Error()) {
		t.Fatal("error must be structured")
	}
}

func TestRelocateProject(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	old := filepath.Join(t.TempDir(), "moved-away")
	newGit := makeRepoDir(t, ".git")
	newSVN := makeRepoDir(t, ".svn")
	plain := t.TempDir()
	if err := a.SaveProjects([]settings.Project{
		{Path: old, Name: "proj", Kind: vcs.KindGit, Group: "g"},
		{Path: newGit, Name: "other", Kind: vcs.KindGit},
	}, []settings.ProjectGroup{{ID: "g", Name: "G"}}); err != nil {
		t.Fatal(err)
	}
	if !a.Projects().Projects[0].Missing {
		t.Fatal("old path should be missing")
	}
	if _, err := a.RelocateProject(old, plain); apperr.Code(err) != "not_a_repository" {
		t.Fatalf("plain folder: %v", err)
	}
	if _, err := a.RelocateProject(old, newSVN); apperr.Code(err) != "repo_kind_mismatch" {
		t.Fatalf("svn for a git project: %v", err)
	}
	if _, err := a.RelocateProject(filepath.Join(t.TempDir(), "unknown"), newGit); apperr.Code(err) != "invalid_request" {
		t.Fatalf("unknown project: %v", err)
	}
	// A subfolder resolves to its working-copy root; the relocated entry keeps its name and
	// group, and replaces the entry that already listed that root.
	sub := filepath.Join(newGit, "src")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := a.RelocateProject(old, sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Projects) != 1 {
		t.Fatalf("projects = %+v", st.Projects)
	}
	p := st.Projects[0]
	if p.Path != newGit || p.Name != "proj" || p.Group != "g" || p.Missing || p.ID != repoID(newGit) {
		t.Fatalf("relocated = %+v", p)
	}
}

func TestRevealProjectOnlyListed(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	if err := a.RevealProject(t.TempDir()); apperr.Code(err) != "invalid_request" {
		t.Fatalf("unlisted path: %v", err)
	}
}

// A project path must never name a file: the file manager launchers would run it
// (an .exe/.bat on Windows, a .desktop file on Linux) instead of showing a folder.
func TestProjectsRefuseFiles(t *testing.T) {
	a, _, _, _ := newTestApp(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "evil.bat")
	if err := os.WriteFile(file, []byte("echo pwned"), 0o644); err != nil {
		t.Fatal(err)
	}
	// SaveProjects does not touch the disk (a dead \\server\share would stall every edit):
	// a file path is stored, and RevealProject refuses it when used.
	if err := a.SaveProjects([]settings.Project{{Path: file, Name: "evil"}}, nil); err != nil {
		t.Fatalf("SaveProjects(file) = %v", err)
	}
	if err := a.RevealProject(file); apperr.Code(err) != "invalid_request" {
		t.Fatalf("RevealProject(listed file) = %v, want invalid_request", err)
	}
	// A missing path is accepted too (shown greyed as missing).
	gone := filepath.Join(dir, "gone")
	if err := a.SaveProjects([]settings.Project{{Path: gone, Name: "gone"}}, nil); err != nil {
		t.Fatalf("SaveProjects(missing) = %v", err)
	}
	// Listed but not a directory (missing, or a file that took the folder's place): Reveal refuses.
	if err := a.RevealProject(gone); apperr.Code(err) != "invalid_request" {
		t.Fatalf("RevealProject(missing) = %v", err)
	}
	if err := os.WriteFile(gone, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.RevealProject(gone); apperr.Code(err) != "invalid_request" {
		t.Fatalf("RevealProject(file) = %v", err)
	}
}
