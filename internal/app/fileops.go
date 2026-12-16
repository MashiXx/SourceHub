package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// AddFiles puts untracked paths under version control (Git: stage; SVN: svn add).
func (a *App) AddFiles(id string, paths []string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		f, ok := r.(vcs.FileOps)
		if !ok || !r.Capabilities().FileOps {
			return errUnsupported
		}
		return f.Add(ctx, paths)
	})
}

// RemoveFiles deletes tracked paths from version control and from disk; with
// keepLocal only from version control. The UI confirms before calling it.
func (a *App) RemoveFiles(id string, paths []string, keepLocal bool) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		f, ok := r.(vcs.FileOps)
		if !ok || !r.Capabilities().FileOps {
			return errUnsupported
		}
		return f.Remove(ctx, paths, keepLocal)
	})
}

// MoveFile renames or moves a file or folder (target validated by the backend).
func (a *App) MoveFile(id, from, to string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		f, ok := r.(vcs.FileOps)
		if !ok || !r.Capabilities().FileOps {
			return errUnsupported
		}
		return f.Move(ctx, from, to)
	})
}

// IgnoreFiles appends paths to the ignore list (Git: root .gitignore).
func (a *App) IgnoreFiles(id string, paths []string) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		f, ok := r.(vcs.Ignorer)
		if !ok || !r.Capabilities().Ignore {
			return errUnsupported
		}
		return f.Ignore(ctx, paths)
	})
}

// StartUpdate updates the working copy to rev ("" = HEAD) as a background op
// with progress (SVN). Text conflicts are postponed and show up in Status.
func (a *App) StartUpdate(id, rev string) string {
	return a.startOp(id, "update", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		u, ok := r.(vcs.Updater)
		if !ok || !r.Capabilities().UpdateToRev {
			return errUnsupported
		}
		return u.Update(ctx, rev, p)
	})
}
