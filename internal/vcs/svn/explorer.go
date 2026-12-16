package svn

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"

	"sourcehub/internal/fsx"
	"sourcehub/internal/vcs"
)

// xmlStatusEntries returns every entry of `svn status --xml` output (the
// targets' and the changelists'), with the revision the -u run compared
// against (0 without -u).
func xmlStatusEntries(out []byte) ([]xEntry, int64, error) {
	var x xStatus
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, 0, xmlErr("status", err)
	}
	var all []xEntry
	var against int64
	for _, t := range x.Targets {
		all = append(all, t.Entries...)
		if t.Against != nil {
			against = t.Against.Revision
		}
	}
	for _, c := range x.Changelists {
		all = append(all, c.Entries...)
	}
	return all, against, nil
}

// ExplorerTree lists the working copy for the project explorer from one
// `svn status -v --no-ignore --xml` of the root (externals left out: their
// folder and contents). Each entry carries the last-changed revision and
// author and this working copy's lock owner. An unversioned folder is
// expanded into its files like Status does (kept as one entry when it is or
// holds a link or a nested working copy/repository, or is too large); an
// ignored folder is one entry. Read-only (not queued, like Status).
func (r *Repo) ExplorerTree(ctx context.Context) (vcs.ExplorerSnapshot, error) {
	out, err := r.run(ctx, false, "status", "-v", "--no-ignore", "--xml", "--depth", "infinity", "--ignore-externals")
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	entries, _, err := xmlStatusEntries(out)
	if err != nil {
		return vcs.ExplorerSnapshot{}, err
	}
	m := make(map[string]*vcs.ExplorerEntry, len(entries))
	budget := vcs.ExplorerMaxEntries
	for _, x := range entries {
		p := cleanRel(x.Path)
		local := svnExplorerLocal(x.WC)
		if p == "" || local == "" {
			continue
		}
		e := &vcs.ExplorerEntry{Path: p, Local: local}
		if x.WC.Commit != nil && x.WC.Commit.Revision > 0 {
			e.LastRev = strconv.FormatInt(x.WC.Commit.Revision, 10)
			e.Author = x.WC.Commit.Author
		}
		if x.WC.Lock != nil {
			e.LockOwner = x.WC.Lock.Owner
		}
		abs := filepath.Join(r.root, filepath.FromSlash(p))
		if fi, err := os.Lstat(abs); err == nil && fi.IsDir() {
			e.Dir = true
		}
		m[p] = e
		if local != vcs.LocalUntracked || !e.Dir || budget <= 0 {
			continue
		}
		if link, _ := fsx.IsLink(abs); link {
			continue // a junction: listed, never walked
		}
		files, why := listFiles(abs, p, budget)
		if why != collapseNone {
			continue
		}
		budget -= len(files)
		for _, f := range files {
			if _, ok := m[f]; !ok {
				m[f] = &vcs.ExplorerEntry{Path: f, Local: vcs.LocalUntracked}
			}
		}
	}
	return vcs.BuildExplorerSnapshot(ctx, r.root, m)
}

// svnExplorerLocal maps a wc-status to an explorer state ("" = not listed:
// externals and items svn reports without a state).
func svnExplorerLocal(s xWCStatus) string {
	switch {
	case s.Item == "external" || s.Item == "none" || s.Item == "":
		if s.Item == "none" && (s.Props == "conflicted" || s.TreeConflicted == "true") {
			return vcs.LocalConflicted
		}
		return ""
	case s.Item == "conflicted" || s.Props == "conflicted" || s.TreeConflicted == "true",
		s.Item == "obstructed", s.Item == "incomplete":
		return vcs.LocalConflicted
	case s.Item == "unversioned":
		return vcs.LocalUntracked
	case s.Item == "ignored":
		return vcs.LocalIgnored
	case s.Item == "missing":
		return vcs.LocalMissing
	case s.Item == "deleted":
		return vcs.LocalDeleted
	case s.Item == "replaced":
		return vcs.LocalReplaced
	case s.Item == "added":
		if s.MovedFrom != "" {
			return vcs.LocalRenamed
		}
		return vcs.LocalAdded
	case s.Item == "modified", s.Props == "modified":
		return vcs.LocalModified
	}
	return vcs.LocalUnchanged
}

// ExplorerRemote asks the repository which items an update would change
// (`svn status -u --xml`, a network call; externals left out). Rev is the
// HEAD revision the status compared against. Read-only: unlike Fetch it
// does not go through the write queue and leaves Behind alone.
func (r *Repo) ExplorerRemote(ctx context.Context) ([]vcs.ExplorerRemote, error) {
	out, err := r.run(ctx, true, "status", "-u", "--xml", "--depth", "infinity", "--ignore-externals")
	if err != nil {
		return nil, err
	}
	entries, against, err := xmlStatusEntries(out)
	if err != nil {
		return nil, err
	}
	rev := ""
	if against > 0 {
		rev = strconv.FormatInt(against, 10)
	}
	res := []vcs.ExplorerRemote{}
	for _, x := range entries {
		p := cleanRel(x.Path)
		if p == "" || x.Repos == nil {
			continue
		}
		item, props := x.Repos.Item, x.Repos.Props
		if (item == "" || item == "none") && (props == "" || props == "none") {
			continue
		}
		state := "modified"
		switch item {
		case "added":
			state = "added"
		case "deleted":
			state = "deleted"
		}
		res = append(res, vcs.ExplorerRemote{Path: p, State: state, Rev: rev})
	}
	return res, nil
}
