package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// withConflicts runs fn on the repo's ConflictResolver (three-way merge editor).
func (a *App) withConflicts(id string, acc access, fn func(ctx context.Context, c vcs.ConflictResolver) error) error {
	return a.withRepo(id, acc, func(ctx context.Context, r vcs.Repository) error {
		c, ok := r.(vcs.ConflictResolver)
		if !ok || !r.Capabilities().Conflicts3 {
			return errUnsupported
		}
		return fn(ctx, c)
	})
}

// ConflictSides returns base / ours / theirs / working of a conflicted file.
func (a *App) ConflictSides(id, path string) (s vcs.ConflictSides, err error) {
	err = a.withConflicts(id, readOnly, func(ctx context.Context, c vcs.ConflictResolver) (e error) {
		s, e = c.ConflictSides(ctx, path)
		return
	})
	return
}

// ResolveConflict writes the merged content and marks path resolved, unless
// the working file no longer holds expectedWorking (content_changed).
func (a *App) ResolveConflict(id, path, expectedWorking, content string) error {
	return a.withConflicts(id, writeWorktree, func(ctx context.Context, c vcs.ConflictResolver) error {
		return c.ResolveContent(ctx, path, expectedWorking, content)
	})
}

// ResolveConflictSide resolves path with one side's whole file ("ours" /
// "theirs"); expectedHash is ConflictSides.WorkingHash.
func (a *App) ResolveConflictSide(id, path, side, expectedHash string) error {
	return a.withConflicts(id, writeWorktree, func(ctx context.Context, c vcs.ConflictResolver) error {
		return c.ResolveSide(ctx, path, side, expectedHash)
	})
}
