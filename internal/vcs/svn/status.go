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

	"sourcehub/internal/fsx"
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
	wi := wcInfo{Revision: int64(e.Revision), URL: e.URL, RelativeURL: e.RelativeURL, RepoRoot: e.RepoRoot}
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
	return expandUnversioned(r.root, entries, r.expandBudget), nil
}

// collapseReason says why an unversioned directory is one status entry.
type collapseReason string

const (
	collapseNone   collapseReason = ""       // not a collapsed directory
	collapseEmpty  collapseReason = "empty"  // no files: safe to add with --depth empty
	collapseUnsafe collapseReason = "unsafe" // is/holds a link or a nested .svn/.git: never added
	collapseLarge  collapseReason = "large"  // expansion budget spent: never added recursively
)

// expandUnversioned replaces each unversioned directory by the files inside it
// (like git's --untracked-files=all), so single files can be selected. A
// directory is kept as one entry (with its Collapsed reason) when it is
// empty, is or holds a symlink/junction or a nested working copy or
// repository (.svn / .git), or the expansion budget is spent. Commit refuses
// the last two kinds: their contents were never listed for the user to see.
func expandUnversioned(root string, entries []statusEntry, budget int) []statusEntry {
	var res []statusEntry
	for _, e := range entries {
		if e.Item != "unversioned" || e.Path == "" {
			res = append(res, e)
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(e.Path))
		fi, err := os.Lstat(abs)
		if err != nil {
			res = append(res, e)
			continue
		}
		if link, _ := fsx.IsLink(abs); link {
			if st, err := os.Stat(abs); err != nil || st.IsDir() {
				e.Collapsed = collapseUnsafe // a junction / directory link (or a dangling one)
			}
			res = append(res, e)
			continue
		}
		if !fi.IsDir() {
			res = append(res, e)
			continue
		}
		files, why := listFiles(abs, e.Path, budget)
		if why != collapseNone || len(files) == 0 {
			if why == collapseNone {
				why = collapseEmpty
			}
			e.Collapsed = why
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

// listFiles returns the files under dir (as rel-prefixed slash paths), or a
// reason it can't be expanded: collapseUnsafe when dir holds .svn/.git or a
// symlink/junction anywhere (or can't be read completely), collapseLarge past
// max files.
func listFiles(dir, rel string, max int) ([]string, collapseReason) {
	var files []string
	why := collapseNone
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if isAdminName(d.Name()) {
			why = collapseUnsafe
			return filepath.SkipAll
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			// Irregular also covers reparse points that are not links (cloud
			// placeholders); only name surrogates redirect elsewhere.
			if link, err := fsx.IsLink(p); err != nil || link {
				why = collapseUnsafe
				return filepath.SkipAll
			}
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
			why = collapseLarge
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil && why == collapseNone {
		why = collapseUnsafe // couldn't inspect all of it: never add it recursively
	}
	if why != collapseNone {
		return nil, why
	}
	return files, collapseNone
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
	c := vcs.FileChange{Path: e.Path, Changelist: e.Changelist, LockOwner: e.LockOwner}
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

// locksOf lists the locked paths: the lock tokens this working copy holds
// (from the local status) and, for other paths, the repository locks of
// others the last "check for updates" recorded in remote.
func locksOf(entries []statusEntry, remote map[string]string) []vcs.FileLock {
	locks := []vcs.FileLock{}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.LockOwner == "" {
			continue
		}
		p := e.Path
		if p == "" {
			p = "."
		}
		seen[p] = true
		locks = append(locks, vcs.FileLock{Path: p, Owner: e.LockOwner, Mine: true})
	}
	for p, owner := range remote {
		if !seen[p] {
			locks = append(locks, vcs.FileLock{Path: p, Owner: owner})
		}
	}
	sort.Slice(locks, func(i, j int) bool { return locks[i].Path < locks[j].Path })
	return locks
}

// splitSelection splits changes into staged (selected) and unstaged. A
// selection key selects exactly the row with that path: selecting a
// directory row (a property change, an added or deleted directory) never
// selects the changed rows under it. Callers hold r.mu.
func splitSelection[V any](sel map[string]V, all []vcs.FileChange) (staged, unstaged []vcs.FileChange) {
	staged, unstaged = []vcs.FileChange{}, []vcs.FileChange{}
	for _, c := range all {
		if _, ok := sel[c.Path]; ok {
			c.Staged = true
			staged = append(staged, c)
			continue
		}
		unstaged = append(unstaged, c)
	}
	return staged, unstaged
}

// pruneSelection drops selected paths that match no change in all. Callers
// hold r.mu.
func pruneSelection[V any](sel map[string]V, all []vcs.FileChange) {
	rows := make(map[string]struct{}, len(all))
	for _, c := range all {
		rows[c.Path] = struct{}{}
	}
	for s := range sel {
		if _, ok := rows[s]; !ok {
			delete(sel, s)
		}
	}
}

// stateGen is the generation pair a Status snapshot is taken under.
type stateGen struct{ sel, wc uint64 }

// gens returns the current generations and whether a WC mutation is running.
// Callers hold r.mu.
func (r *Repo) gens() (stateGen, bool) {
	return stateGen{sel: r.selGen, wc: r.wcGen}, r.wcActive > 0
}

// tryLockSelection takes selLock only if it is free (never waits).
func (r *Repo) tryLockSelection() bool {
	select {
	case r.selLock <- struct{}{}:
		return true
	default:
		return false
	}
}

// Status returns the WC state. Selected (virtually staged) changes go to
// Staged, the rest to Unstaged.
//
// Selections that no longer match a change are dropped, but only when the
// snapshot is provably current: no selection change and no working-copy
// mutation through this Repo (commit, discard, update, resolve, cleanup)
// started or finished between the snapshot's start and the prune, none is
// running, and selLock is free (a commit holds it). Otherwise the snapshot
// may be stale or transient (e.g. taken between a commit's `svn add` and its
// `svn commit`), and it only filters what is displayed: r.selected is left
// untouched.
func (r *Repo) Status(ctx context.Context) (vcs.Status, error) {
	st := vcs.Status{Staged: []vcs.FileChange{}, Unstaged: []vcs.FileChange{}}
	r.mu.Lock()
	start, busy := r.gens()
	r.mu.Unlock()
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
	if r.beforePrune != nil {
		r.beforePrune()
	}
	locked := !busy && r.tryLockSelection()
	if locked {
		defer r.unlockSelection()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st.Behind = r.behind
	st.Locks = locksOf(entries, r.remoteLocks)
	if now, active := r.gens(); locked && !active && now == start {
		pruneSelection(r.selected, all)
	}
	st.Staged, st.Unstaged = splitSelection(r.selected, all)
	return st, nil
}

// mark selects p with a new version. Callers hold r.mu.
func (r *Repo) mark(p string) {
	r.selGen++
	r.selected[p] = r.selGen
}

// Stage selects paths (rows of Status) for the next commit (no svn command
// runs). It waits while a Commit is running (see Repo.selLock).
func (r *Repo) Stage(ctx context.Context, paths []string) error {
	if err := r.lockSelection(ctx); err != nil {
		return err
	}
	defer r.unlockSelection()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range paths {
		if p = cleanRel(p); p != "" {
			r.mark(p)
		} else {
			r.mark(".")
		}
	}
	return nil
}

// Unstage deselects exactly the given paths (rows of Status; a directory
// row's descendants keep their own selection). It waits while a Commit is
// running.
func (r *Repo) Unstage(ctx context.Context, paths []string) error {
	if err := r.lockSelection(ctx); err != nil {
		return err
	}
	defer r.unlockSelection()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.selGen++
	for _, p := range paths {
		if p = cleanRel(p); p == "" {
			p = "."
		}
		delete(r.selected, p)
	}
	return nil
}
