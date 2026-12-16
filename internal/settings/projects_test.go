package settings

import (
	"os"
	"path/filepath"
	"testing"

	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

func TestNormalizeProjects(t *testing.T) {
	old := fsx.CaseInsensitive
	t.Cleanup(func() { fsx.CaseInsensitive = old })
	fsx.CaseInsensitive = func(string) bool { return true }
	root := t.TempDir()
	a, b, c := filepath.Join(root, "A"), filepath.Join(root, "b"), filepath.Join(root, "c")
	s := &Settings{
		ProjectNav: "weird",
		Groups:     []ProjectGroup{{ID: "g2", Name: "two", Order: 5}, {ID: "", Name: "x"}, {ID: "g1", Name: "one", Order: 1}, {ID: "g1", Name: "dup"}},
		Projects: []Project{
			{Path: b, Group: "g1", Order: 7, Kind: "hg"},
			{Path: filepath.Join(root, "a"), Name: "dup of A", Order: 0},
			{Path: "", Name: "empty"},
			{Path: c, Name: "lost", Group: "gone", Order: 3},
			{Path: a, Name: "late dup", Order: 9},
		},
	}
	s.NormalizeProjects()
	if s.ProjectNav != NavTabs {
		t.Fatalf("nav = %q", s.ProjectNav)
	}
	if len(s.Groups) != 2 || s.Groups[0].ID != "g1" || s.Groups[0].Order != 0 || s.Groups[1].ID != "g2" || s.Groups[1].Order != 1 {
		t.Fatalf("groups = %+v", s.Groups)
	}
	// Kept: b (g1, kind dropped, name from path), "dup of A" (first of the two A paths), c (unsorted).
	if len(s.Projects) != 3 {
		t.Fatalf("projects = %+v", s.Projects)
	}
	want := map[string]Project{
		"dup of A": {Group: "", Order: 0},
		"lost":     {Group: "", Order: 1},
		"b":        {Group: "g1", Order: 0},
	}
	for _, p := range s.Projects {
		w, ok := want[p.Name]
		if !ok || p.Group != w.Group || p.Order != w.Order || (p.Name == "b" && p.Kind != "") {
			t.Fatalf("project %+v (want %+v)", p, w)
		}
	}
}

func TestLoadSeedsProjectsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	raw := `{"recent":[{"path":"/r/one","name":"one","kind":"svn","openedAt":1}],"openTabs":["/r/two"]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Projects) != 2 || s.Projects[0].Kind != vcs.KindSVN || s.Projects[1].Name != "two" || s.Projects[1].Order != 1 {
		t.Fatalf("seeded = %+v", s.Projects)
	}
	if s.ProjectNav != NavTabs || s.Groups == nil {
		t.Fatalf("nav %q groups %#v", s.ProjectNav, s.Groups)
	}
	s.Projects = []Project{}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(path)
	if err != nil || len(s2.Projects) != 0 {
		t.Fatalf("re-seeded: %+v %v", s2.Projects, err)
	}
}

func TestAddProject(t *testing.T) {
	s := &Settings{Projects: []Project{{Path: "/r/x", Group: "g"}}, Groups: []ProjectGroup{{ID: "g"}}}
	if !s.AddProject("/r/y", "", vcs.KindGit) || s.Projects[1].Name != "y" || s.Projects[1].Group != "" || s.Projects[1].Order != 0 {
		t.Fatalf("add y: %+v", s.Projects)
	}
	if !s.AddProject("/r/z", "zed", vcs.KindGit) || s.Projects[2].Order != 1 {
		t.Fatalf("add z: %+v", s.Projects)
	}
	if !s.AddProject("/r/x", "x", vcs.KindSVN) || s.Projects[0].Kind != vcs.KindSVN || s.Projects[0].Group != "g" {
		t.Fatalf("kind of x: %+v", s.Projects)
	}
	if s.AddProject("/r/x", "x", vcs.KindGit) {
		t.Fatal("a known project with a kind must not change")
	}
}
