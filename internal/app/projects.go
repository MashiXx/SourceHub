package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/detect"
	"sourcehub/internal/fsx"
	"sourcehub/internal/settings"
	"sourcehub/internal/vcs"
)

// EventProjectsChanged: the project list changed in the backend (OpenRepo added
// a project or learned its kind); the frontend reloads it with Projects().
// Changes the frontend makes itself (SaveProjects, SetProjectNav,
// RelocateProject) are not echoed.
const EventProjectsChanged = "projects:changed"

var (
	errInvalidRequest   = apperr.New("invalid_request")
	errNotARepository   = apperr.New("not_a_repository")
	errRepoKindMismatch = apperr.New("repo_kind_mismatch")
)

// maxProjects bounds the list a SaveProjects call may store (a sanity limit,
// far above what a person arranges by hand).
const maxProjects = 2000

// missingTimeout bounds how long Projects() waits for the folder checks: a
// path on a disconnected network drive can block os.Stat for a long time, and
// a slow check simply reports "not missing".
const missingTimeout = 1500 * time.Millisecond

// ProjectView is a settings.Project as the frontend sees it: plus ID, the
// repository id it gets when open (RepoInfo.ID, see repoID), and Missing, true
// when the folder no longer exists.
type ProjectView struct {
	ID      string   `json:"id"`
	Path    string   `json:"path"`
	Name    string   `json:"name"`
	Kind    vcs.Kind `json:"kind"`
	Group   string   `json:"group"`
	Order   int      `json:"order"`
	Missing bool     `json:"missing"`
}

// ProjectsState is the project list with its groups and navigation mode.
type ProjectsState struct {
	Nav      string                  `json:"nav"` // "tabs" | "list"
	Projects []ProjectView           `json:"projects"`
	Groups   []settings.ProjectGroup `json:"groups"`
}

// Projects returns the project list (seeded from Recent and the open tabs the
// first time), its groups and the navigation mode.
func (a *App) Projects() ProjectsState {
	a.mu.Lock()
	a.set.EnsureProjects()
	nav := a.set.ProjectNav
	ps := append([]settings.Project(nil), a.set.Projects...)
	gs := append([]settings.ProjectGroup{}, a.set.Groups...)
	a.mu.Unlock()
	return ProjectsState{Nav: nav, Projects: projectViews(ps), Groups: gs}
}

func projectViews(ps []settings.Project) []ProjectView {
	missing := missingPaths(ps)
	out := make([]ProjectView, len(ps))
	for i, p := range ps {
		out[i] = ProjectView{ID: repoID(p.Path), Path: p.Path, Name: p.Name, Kind: p.Kind, Group: p.Group, Order: p.Order, Missing: missing[i]}
	}
	return out
}

// missingPaths checks the project folders in parallel; checks that don't
// finish within missingTimeout count as present.
func missingPaths(ps []settings.Project) []bool {
	res := make([]bool, len(ps))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, p := range ps {
		wg.Add(1)
		go func(i int, path string) {
			defer wg.Done()
			fi, err := os.Stat(path)
			gone := (err != nil && os.IsNotExist(err)) || (err == nil && !fi.IsDir())
			mu.Lock()
			res[i] = gone
			mu.Unlock()
		}(i, p.Path)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(missingTimeout):
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]bool(nil), res...)
}

// SetProjectNav stores the navigation mode: "tabs" or "list".
func (a *App) SetProjectNav(nav string) error {
	if nav != settings.NavTabs && nav != settings.NavList {
		return errInvalidRequest
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.EnsureProjects()
	a.set.ProjectNav = nav
	return apperr.Public(a.saveLocked())
}

// SaveProjects replaces the project list and its groups (the frontend sends
// its whole arrangement after a drag, rename, removal or group edit). Every
// project needs an absolute path and a kind of "", "git" or "svn", else the
// call is refused with invalid_request and nothing changes. The rest is
// normalized (see settings.NormalizeProjects): duplicate paths are dropped,
// projects in unknown groups become unsorted.
func (a *App) SaveProjects(projects []settings.Project, groups []settings.ProjectGroup) error {
	if len(projects) > maxProjects || len(groups) > maxProjects {
		return errInvalidRequest
	}
	for _, p := range projects {
		if strings.TrimSpace(p.Path) == "" || !filepath.IsAbs(p.Path) {
			return errInvalidRequest
		}
		if p.Kind != "" && p.Kind != vcs.KindGit && p.Kind != vcs.KindSVN {
			return errInvalidRequest
		}
		// A project is a folder: an existing file is refused (RevealProject must never be able
		// to "open" an executable). A missing path is fine: it is listed as missing.
		if fi, err := os.Stat(p.Path); err == nil && !fi.IsDir() {
			return errInvalidRequest
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.EnsureProjects()
	a.set.Projects = append([]settings.Project{}, projects...)
	a.set.Groups = append([]settings.ProjectGroup{}, groups...)
	a.set.NormalizeProjects()
	return apperr.Public(a.saveLocked())
}

// RelocateProject points the project at oldPath to the working copy containing
// newPath (its root, when newPath is a subfolder), keeping its name, group and
// position; an entry that already listed that root is dropped. The folder
// must be a working copy (not_a_repository) of the project's kind
// (repo_kind_mismatch; a folder holding both .git and .svn suits either).
func (a *App) RelocateProject(oldPath, newPath string) (ProjectsState, error) {
	res, err := detect.Detect(newPath)
	if err != nil {
		return ProjectsState{}, errNotARepository
	}
	a.mu.Lock()
	a.set.EnsureProjects()
	idx := -1
	for i, p := range a.set.Projects {
		if fsx.SamePath(p.Path, oldPath) {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		return ProjectsState{}, errInvalidRequest
	}
	p := a.set.Projects[idx]
	if p.Kind != "" && p.Kind != res.Kind && !(res.Ambiguous && p.Kind == vcs.KindSVN) {
		a.mu.Unlock()
		return ProjectsState{}, errRepoKindMismatch
	}
	if p.Kind == "" {
		p.Kind = res.Kind
	}
	p.Path = res.Root
	out := make([]settings.Project, 0, len(a.set.Projects))
	for i, q := range a.set.Projects {
		switch {
		case i == idx:
			out = append(out, p)
		case fsx.SamePath(q.Path, res.Root):
			// The new root was listed already: the relocated entry takes its place.
		default:
			out = append(out, q)
		}
	}
	a.set.Projects = out
	a.set.NormalizeProjects()
	err = a.saveLocked()
	a.mu.Unlock()
	if err != nil {
		return ProjectsState{}, apperr.Public(err)
	}
	return a.Projects(), nil
}

// RevealProject shows a listed project's folder in the file manager (the
// project need not be open). Paths that are not in the list, or that are not
// an existing directory, are refused with invalid_request: the file manager
// launchers (explorer, open, xdg-open) would run a file instead of showing it.
func (a *App) RevealProject(path string) error {
	a.mu.Lock()
	a.set.EnsureProjects()
	listed := ""
	for _, p := range a.set.Projects {
		if fsx.SamePath(p.Path, path) {
			listed = p.Path
			break
		}
	}
	a.mu.Unlock()
	if listed == "" {
		return errInvalidRequest
	}
	if fi, err := os.Stat(listed); err != nil || !fi.IsDir() {
		return errInvalidRequest
	}
	if err := launchExplorer(listed); err != nil {
		return apperr.Public(apperr.Wrap("open_explorer_failed", err))
	}
	return nil
}

// addProjectLocked lists an opened repository (unsorted, when absent) and
// reports whether the list changed. a.mu must be held; the caller saves and
// emits EventProjectsChanged after unlocking.
func (a *App) addProjectLocked(info RepoInfo) bool {
	return a.set.AddProject(info.Root, info.Name, info.Kind)
}
