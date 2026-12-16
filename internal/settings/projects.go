package settings

import (
	"path/filepath"
	"sort"

	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

// Project navigation modes (Settings.ProjectNav).
const (
	NavTabs = "tabs"
	NavList = "list"
)

// EnsureProjects seeds the project list the first time it is read (Projects
// nil: settings written before the list existed) from Recent, then from the
// open tabs that are not recent, all unsorted; then normalizes the list.
// An empty, non-nil list is never re-seeded.
func (s *Settings) EnsureProjects() {
	if s.Projects == nil {
		s.Projects = []Project{}
		for _, r := range s.Recent {
			s.Projects = append(s.Projects, Project{Path: r.Path, Name: r.Name, Kind: r.Kind, Order: len(s.Projects)})
		}
		for _, p := range s.OpenTabs {
			s.Projects = append(s.Projects, Project{Path: p, Name: filepath.Base(p), Order: len(s.Projects)})
		}
	}
	s.NormalizeProjects()
}

// NormalizeProjects makes the project list consistent: the navigation mode is
// "tabs" unless it is "list"; groups without an ID or with a repeated ID are
// dropped; projects with an empty path or a path already listed (same
// fsx.PathKey; the first one is kept) are dropped; projects in an unknown
// group become unsorted; an unknown kind becomes "". Groups, and projects
// within each group, are renumbered 0..n-1 keeping their relative order.
func (s *Settings) NormalizeProjects() {
	if s.ProjectNav != NavList {
		s.ProjectNav = NavTabs
	}
	groups := make([]ProjectGroup, 0, len(s.Groups))
	known := map[string]bool{}
	for _, g := range s.Groups {
		if g.ID == "" || known[g.ID] {
			continue
		}
		known[g.ID] = true
		groups = append(groups, g)
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Order < groups[j].Order })
	for i := range groups {
		groups[i].Order = i
	}
	s.Groups = groups

	projects := make([]Project, 0, len(s.Projects))
	seen := map[string]bool{}
	for _, p := range s.Projects {
		if p.Path == "" {
			continue
		}
		p.Path = filepath.Clean(p.Path)
		key := fsx.PathKey(p.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		if !known[p.Group] {
			p.Group = ""
		}
		if p.Kind != vcs.KindGit && p.Kind != vcs.KindSVN {
			p.Kind = ""
		}
		if p.Name == "" {
			p.Name = filepath.Base(p.Path)
		}
		projects = append(projects, p)
	}
	sort.SliceStable(projects, func(i, j int) bool { return projects[i].Order < projects[j].Order })
	next := map[string]int{}
	for i := range projects {
		projects[i].Order = next[projects[i].Group]
		next[projects[i].Group]++
	}
	s.Projects = projects
}

// AddProject puts path at the end of the unsorted projects unless it is
// already listed (same fsx.PathKey); a listed project of unknown kind gets
// kind. Reports whether the list changed.
func (s *Settings) AddProject(path, name string, kind vcs.Kind) bool {
	s.EnsureProjects()
	key := fsx.PathKey(path)
	order := 0
	for i, p := range s.Projects {
		if fsx.PathKey(p.Path) == key {
			if p.Kind == "" && kind != "" {
				s.Projects[i].Kind = kind
				return true
			}
			return false
		}
		if p.Group == "" && p.Order >= order {
			order = p.Order + 1
		}
	}
	if name == "" {
		name = filepath.Base(path)
	}
	s.Projects = append(s.Projects, Project{Path: filepath.Clean(path), Name: name, Kind: kind, Order: order})
	return true
}
