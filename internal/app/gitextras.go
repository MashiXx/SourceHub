package app

import (
	"context"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// Git extras: submodules, worktrees, LFS and remotes. Every binding answers
// errUnsupported for a backend without the interface or capability (SVN).

func withExt[T any](a *App, id string, acc access, have func(vcs.Capabilities) bool, fn func(ctx context.Context, x T) error) error {
	return a.withRepo(id, acc, func(ctx context.Context, r vcs.Repository) error {
		x, ok := r.(T)
		if !ok || !have(r.Capabilities()) {
			return errUnsupported
		}
		return fn(ctx, x)
	})
}

func capSubmodules(c vcs.Capabilities) bool { return c.Submodules }
func capWorktrees(c vcs.Capabilities) bool  { return c.Worktrees }
func capLFS(c vcs.Capabilities) bool        { return c.LFS }
func capRemotes(c vcs.Capabilities) bool    { return c.Remotes }

// ---- submodules

func (a *App) Submodules(id string) (list []vcs.Submodule, err error) {
	err = withExt(a, id, readOnly, capSubmodules, func(ctx context.Context, m vcs.SubmoduleManager) (e error) {
		list, e = m.Submodules(ctx)
		return
	})
	if list == nil {
		list = []vcs.Submodule{}
	}
	return
}

// StartSubmoduleUpdate updates (and with init clones) the given submodules
// (none = all) as a background op with progress and cancel.
func (a *App) StartSubmoduleUpdate(id string, paths []string, init bool) string {
	return a.startOp(id, "submodule", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		m, ok := r.(vcs.SubmoduleManager)
		if !ok || !r.Capabilities().Submodules {
			return errUnsupported
		}
		return m.SubmoduleUpdate(ctx, paths, init, p)
	})
}

// ---- worktrees

func (a *App) Worktrees(id string) (list []vcs.Worktree, err error) {
	err = withExt(a, id, readOnly, capWorktrees, func(ctx context.Context, m vcs.WorktreeManager) (e error) {
		list, e = m.Worktrees(ctx)
		return
	})
	if list == nil {
		list = []vcs.Worktree{}
	}
	return
}

func (a *App) WorktreeAdd(id, path, branch string, newBranch bool) error {
	return withExt(a, id, writeRefs, capWorktrees, func(ctx context.Context, m vcs.WorktreeManager) error {
		return m.WorktreeAdd(ctx, path, branch, newBranch)
	})
}

// WorktreeRemove removes a linked worktree. One that is open in a tab is
// refused with worktree_open (decision: the user closes the tab first rather
// than the app closing it behind their back; its watcher, ops and unsaved
// merge-editor state would otherwise vanish silently).
func (a *App) WorktreeRemove(id, path string, force bool) error {
	a.mu.Lock()
	_, open := a.repos[repoID(path)]
	a.mu.Unlock()
	if open {
		return apperr.New("worktree_open", "path", path)
	}
	return withExt(a, id, writeRefs, capWorktrees, func(ctx context.Context, m vcs.WorktreeManager) error {
		return m.WorktreeRemove(ctx, path, force)
	})
}

// ---- LFS

func (a *App) LFSInfo(id string) (info vcs.LFSInfo, err error) {
	err = withExt(a, id, readOnly, capLFS, func(ctx context.Context, m vcs.LFSManager) (e error) {
		info, e = m.LFSInfo(ctx)
		return
	})
	if info.Tracked == nil {
		info.Tracked = []string{}
	}
	return
}

// LFSTrack edits .gitattributes through git-lfs; the file then shows up in the
// changes (a worktree change).
func (a *App) LFSTrack(id, pattern string, untrack bool) error {
	return withExt(a, id, writeWorktree, capLFS, func(ctx context.Context, m vcs.LFSManager) error {
		return m.LFSTrack(ctx, pattern, untrack)
	})
}

func (a *App) StartLFSPull(id string) string {
	return a.startOp(id, "lfs", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		m, ok := r.(vcs.LFSManager)
		if !ok || !r.Capabilities().LFS {
			return errUnsupported
		}
		return m.LFSPull(ctx, p)
	})
}

// ---- remotes

func (a *App) Remotes(id string) (list []vcs.Remote, err error) {
	err = withExt(a, id, readOnly, capRemotes, func(ctx context.Context, m vcs.RemoteManager) (e error) {
		list, e = m.Remotes(ctx)
		return
	})
	if list == nil {
		list = []vcs.Remote{}
	}
	return
}

func (a *App) RemoteAdd(id, name, url string) error {
	return withExt(a, id, writeRefs, capRemotes, func(ctx context.Context, m vcs.RemoteManager) error {
		return m.RemoteAdd(ctx, name, url)
	})
}

func (a *App) RemoteRemove(id, name string) error {
	return withExt(a, id, writeRefs, capRemotes, func(ctx context.Context, m vcs.RemoteManager) error {
		return m.RemoteRemove(ctx, name)
	})
}

func (a *App) RemoteRename(id, oldName, newName string) error {
	return withExt(a, id, writeRefs, capRemotes, func(ctx context.Context, m vcs.RemoteManager) error {
		return m.RemoteRename(ctx, oldName, newName)
	})
}

func (a *App) RemoteSetURL(id, name, url string, push bool) error {
	return withExt(a, id, writeRefs, capRemotes, func(ctx context.Context, m vcs.RemoteManager) error {
		return m.RemoteSetURL(ctx, name, url, push)
	})
}
