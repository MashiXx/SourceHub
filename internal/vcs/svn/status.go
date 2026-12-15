package svn

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"sourcehub/internal/vcs"
)

// maxUntrackedExpand caps how many files of unversioned directories Status
// lists one by one; past it, an unversioned directory is listed as one entry.
const maxUntrackedExpand = 5000

// info returns the working-copy root's revision and URLs.
func (r *Repo) info(ctx context.Context) (wcInfo, error) {
	out, err := r.run(ctx, false, "info", "--xml", pegEscape("."))
	if err != nil {
		return wcInfo{}, err
	}
	entries, err := parseInfo(out)
	if err != nil {
		return wcInfo{}, err
	}
	if len(entries) == 0 {
		return wcInfo{}, xmlErr("info", errors.New("no entry"))
	}
	e := entries[0]
	wi := wcInfo{Revision: e.Revision, URL: e.URL, RelativeURL: e.RelativeURL, RepoRoot: e.RepoRoot}
	r.mu.Lock()
	r.repoURL = e.URL
	r.mu.Unlock()
	return wi, nil
}

// effectiveRev is the WC root revision, or a newer revision committed through
// this Repo (after a commit the root directory keeps its old revision until
// the next update — a mixed-revision working copy).
func (r *Repo) effectiveRev(wi wcInfo) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.commitRev > wi.Revision {
		return r.commitRev
	}
	return wi.Revision
}

// localStatus runs `svn status --xml` (externals ignored) and returns the
// changed entries, with unversioned directories expanded into their files.
func (r *Repo) localStatus(ctx context.Context) ([]statusEntry, error) {
	out, err := r.run(ctx, false, "status", "--xml", "--depth", "infinity", "--ignore-externals")
	if err != nil {
		return nil, err
	}
	entries, err := parseStatus(out)
	if err != nil {
		return nil, err
	}
	return expandUnversioned(r.root, entries), nil
}

// expandUnversioned replaces each unversioned directory by the files inside it
// (like git's --untracked-files=all), so single files can be selected. A
// directory is kept as one entry when it is empty, holds a nested working
// copy or repository (.svn / .git), or the expansion budget is spent.
func expandUnversioned(root string, entries []statusEntry) []statusEntry {
	budget := maxUntrackedExpand
	var res []statusEntry
	for _, e := range entries {
		if e.Item != "unversioned" || e.Path == "" {
			res = append(res, e)
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(e.Path))
		fi, err := os.Lstat(abs)
		if err != nil || !fi.IsDir() {
			res = append(res, e)
			continue
		}
		files, ok := listFiles(abs, e.Path, budget)
		if !ok || len(files) == 0 {
			res = append(res, e)
			continue
		}
		budget -= len(files)
		for _, f := range files {
			res = append(res, statusEntry{Path: f, Item: "unversioned"})
		}
	}
	return res
}

// listFiles returns the files under dir (as rel-prefixed slash paths), or
// ok=false when dir holds .svn/.git anywhere, a symlink/junction, or more than max files.
func listFiles(dir, rel string, max int) ([]string, bool) {
	var files []string
	ok := true
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if isAdminName(d.Name()) {
			ok = false
			return filepath.SkipAll
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			ok = false
			return filepath.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		sub, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		files = append(files, rel+"/"+filepath.ToSlash(sub))
		if len(files) > max {
			ok = false
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, false
	}
	return files, ok
}

func isAdminName(name string) bool {
	return strings.EqualFold(name, ".svn") || strings.EqualFold(name, ".git")
}

// toChange maps one svn status entry to a FileChange; ok=false for entries
// that are not changes (normal, external, ignored, the moved-away half of a move).
//
// Mapping: modified / props-modified → modified; added → added (renamed with
// OldPath when it is the moved-here half of `svn mv`); deleted, missing →
// deleted; replaced → modified; unversioned → untracked; text/property/tree
// conflicts → conflicted. obstructed (wrong kind on disk) and incomplete
// (interrupted update) also map to conflicted: both need the user's attention
// (update / cleanup) before a commit can succeed.
func toChange(e statusEntry, moveTargets map[string]bool) (vcs.FileChange, bool) {
	c := vcs.FileChange{Path: e.Path}
	switch {
	case e.Conflict, e.Item == "obstructed", e.Item == "incomplete":
		c.Kind = vcs.Conflicted
	case e.Item == "modified", e.Item == "replaced":
		c.Kind = vcs.Modified
	case e.Item == "added":
		c.Kind = vcs.Added
		if e.MovedFrom != "" {
			c.Kind = vcs.Renamed
			c.OldPath = e.MovedFrom
		}
	case e.Item == "deleted":
		if e.MovedTo != "" && moveTargets[e.MovedTo] {
			return c, false // shown as the rename's OldPath
		}
		c.Kind = vcs.Deleted
	case e.Item == "missing":
		c.Kind = vcs.Deleted
	case e.Item == "unversioned":
		c.Kind = vcs.Untracked
	case e.Props == "modified":
		c.Kind = vcs.Modified
	default:
		return c, false
	}
	if c.Path == "" {
		c.Path = "." // the WC root itself (e.g. property change)
	}
	return c, true
}

// changes maps entries to FileChanges (sorted by path).
func changes(entries []statusEntry) []vcs.FileChange {
	moveTargets := map[string]bool{}
	for _, e := range entries {
		if e.Item == "added" && e.MovedFrom != "" {
			moveTargets[e.Path] = true
		}
	}
	var res []vcs.FileChange
	for _, e := range entries {
		if c, ok := toChange(e, moveTargets); ok {
			res = append(res, c)
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	return res
}

// covered reports whether p equals a selected path or lies under one.
func covered(sel map[string]bool, p string) bool {
	if sel[p] {
		return true
	}
	for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
		if sel[p[:i]] {
			return true
		}
	}
	return false
}

// splitSelection splits changes into staged (selected) and unstaged, and drops
// selected paths that no longer cover any change. Must hold r.mu.
func splitSelection(sel map[string]bool, all []vcs.FileChange) (staged, unstaged []vcs.FileChange) {
	staged, unstaged = []vcs.FileChange{}, []vcs.FileChange{}
	used := map[string]bool{}
	for _, c := range all {
		if covered(sel, c.Path) {
			c.Staged = true
			staged = append(staged, c)
			for s := range sel {
				if c.Path == s || strings.HasPrefix(c.Path, s+"/") {
					used[s] = true
				}
			}
			continue
		}
		unstaged = append(unstaged, c)
	}
	for s := range sel {
		if !used[s] {
			delete(sel, s)
		}
	}
	return staged, unstaged
}

// Status returns the WC state. Selected (virtually staged) changes go to
// Staged, the rest to Unstaged; stale selections are dropped.
func (r *Repo) Status(ctx context.Context) (vcs.Status, error) {
	st := vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}
	wi, err := r.info(ctx)
	if err != nil {
		return st, err
	}
	entries, err := r.localStatus(ctx)
	if err != nil {
		return st, err
	}
	all := changes(entries)
	rev := r.effectiveRev(wi)
	st.Branch, _ = branchName(wi.RelativeURL)
	st.Upstream = wi.URL
	if rev == 0 {
		st.NoCommits = true
	} else {
		st.HeadShort = "r" + strconv.FormatInt(rev, 10)
	}
	r.mu.Lock()
	st.Behind = r.behind
	st.Staged, st.Unstaged = splitSelection(r.selected, all)
	r.lastKeys = r.lastKeys[:0]
	for _, c := range all {
		r.lastKeys = append(r.lastKeys, c.Path)
	}
	r.mu.Unlock()
	return st, nil
}

// Stage selects paths for the next commit (no svn command runs).
func (r *Repo) Stage(_ context.Context, paths []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range paths {
		if p = cleanRel(p); p != "" {
			r.selected[p] = true
		} else {
			r.selected["."] = true
		}
	}
	return nil
}

// Unstage deselects paths (and everything under them). A path covered by a
// selected ancestor directory is carved out: the ancestor is replaced by its
// other changed paths from the last Status.
func (r *Repo) Unstage(_ context.Context, paths []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range paths {
		p = cleanRel(p)
		if p == "" {
			p = "."
		}
		for s := range r.selected {
			if s == p || strings.HasPrefix(s, p+"/") {
				delete(r.selected, s)
			}
		}
		for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
			anc := p[:i]
			if !r.selected[anc] {
				continue
			}
			delete(r.selected, anc)
			for _, k := range r.lastKeys {
				if strings.HasPrefix(k, anc+"/") && k != p && !strings.HasPrefix(k, p+"/") {
					r.selected[k] = true
				}
			}
		}
	}
	return nil
}
