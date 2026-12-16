package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// SVN phase 3 bindings: branch/tag copy, switch, merge, locks, changelists
// and properties. Every one answers errUnsupported for a repository whose
// backend lacks the interface or the capability (Git).

func withSVN[T any](a *App, id string, acc access, have func(vcs.Capabilities) bool, fn func(ctx context.Context, x T) error) error {
	return a.withRepo(id, acc, func(ctx context.Context, r vcs.Repository) error {
		x, ok := r.(T)
		if !ok || !have(r.Capabilities()) {
			return errUnsupported
		}
		return fn(ctx, x)
	})
}

func capBranch(c vcs.Capabilities) bool { return c.SVNBranch }
func capMerge(c vcs.Capabilities) bool  { return c.SVNMerge }

// SVNLayout describes the working copy's place in the repository (trunk /
// branches / tags URLs of the standard layout).
func (a *App) SVNLayout(id string) (l vcs.SVNLayout, err error) {
	err = withSVN(a, id, readOnly, capBranch, func(ctx context.Context, b vcs.SVNBrancher) (e error) {
		l, e = b.Layout(ctx)
		return
	})
	return
}

// SVNBranchTag copies srcURL (may end in @rev) to dstURL on the server.
func (a *App) SVNBranchTag(id, srcURL, dstURL, message string) error {
	return withSVN(a, id, writeRefs, capBranch, func(ctx context.Context, b vcs.SVNBrancher) error {
		return b.SVNBranchTag(ctx, srcURL, dstURL, message)
	})
}

// StartSwitch switches the working copy to url as a background op.
func (a *App) StartSwitch(id, url, rev string) string {
	return a.startOp(id, "switch", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		b, ok := r.(vcs.SVNBrancher)
		if !ok || !r.Capabilities().SVNBranch {
			return errUnsupported
		}
		return b.Switch(ctx, url, rev, p)
	})
}

func runMerge(ctx context.Context, m vcs.SVNMerger, src, mode, revs string, dry bool, p func(string)) ([]vcs.MergeEntry, error) {
	if mode == "range" {
		return m.MergeRange(ctx, src, revs, dry, p)
	}
	return m.MergeAuto(ctx, src, dry, p)
}

// SVNMergePreview is a merge dry run: it lists what a merge of src would do
// (mode "range" with revs, or "auto") and changes nothing.
func (a *App) SVNMergePreview(id, src, mode, revs string) (es []vcs.MergeEntry, err error) {
	err = withSVN(a, id, readOnly, capMerge, func(ctx context.Context, m vcs.SVNMerger) (e error) {
		es, e = runMerge(ctx, m, src, mode, revs, true, nil)
		return
	})
	return
}

// StartSVNMerge merges src into the working copy as a background op.
// Conflicts are postponed and appear in the changes list.
func (a *App) StartSVNMerge(id, src, mode, revs string) string {
	return a.startOp(id, "merge", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		m, ok := r.(vcs.SVNMerger)
		if !ok || !r.Capabilities().SVNMerge {
			return errUnsupported
		}
		_, err := runMerge(ctx, m, src, mode, revs, false, p)
		return err
	})
}

// LockFiles locks paths; steal takes a lock another user holds.
func (a *App) LockFiles(id string, paths []string, message string, steal bool) error {
	return withSVN(a, id, writeWorktree, func(c vcs.Capabilities) bool { return c.Locks }, func(ctx context.Context, l vcs.Locker) error {
		return l.Lock(ctx, paths, message, steal)
	})
}

// UnlockFiles releases locks; force breaks a lock another user holds. The UI
// confirms a forced unlock first.
func (a *App) UnlockFiles(id string, paths []string, force bool) error {
	return withSVN(a, id, writeWorktree, func(c vcs.Capabilities) bool { return c.Locks }, func(ctx context.Context, l vcs.Locker) error {
		return l.Unlock(ctx, paths, force)
	})
}

func capCL(c vcs.Capabilities) bool    { return c.Changelists }
func capProps(c vcs.Capabilities) bool { return c.Properties }

// ChangelistAdd puts paths into the named changelist.
func (a *App) ChangelistAdd(id, name string, paths []string) error {
	return withSVN(a, id, writeWorktree, capCL, func(ctx context.Context, c vcs.Changelister) error {
		return c.ChangelistAdd(ctx, name, paths)
	})
}

// ChangelistRemove takes paths out of their changelist.
func (a *App) ChangelistRemove(id string, paths []string) error {
	return withSVN(a, id, writeWorktree, capCL, func(ctx context.Context, c vcs.Changelister) error {
		return c.ChangelistRemove(ctx, paths)
	})
}

// Properties returns the versioned properties of path ("" = working copy root).
func (a *App) Properties(id, path string) (res PropertyList, err error) {
	err = withSVN(a, id, readOnly, capProps, func(ctx context.Context, p vcs.PropertyEditor) (e error) {
		res.Values, res.ReadOnly, e = p.PropertiesEx(ctx, path)
		return
	})
	return
}

// PropertyList: property values plus the names that are not valid UTF-8 text
// (shown read-only: editing them would be lossy).
type PropertyList struct {
	Values   map[string]string `json:"values"`
	ReadOnly []string          `json:"readOnly"`
}

func (a *App) SetProperty(id, path, name, value string) error {
	return withSVN(a, id, writeWorktree, capProps, func(ctx context.Context, p vcs.PropertyEditor) error {
		return p.SetProperty(ctx, path, name, value)
	})
}

func (a *App) DeleteProperty(id, path, name string) error {
	return withSVN(a, id, writeWorktree, capProps, func(ctx context.Context, p vcs.PropertyEditor) error {
		return p.DeleteProperty(ctx, path, name)
	})
}
