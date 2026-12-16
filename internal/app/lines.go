package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// withLines runs fn on the repo's LineStager (Git only) as a worktree write.
func (a *App) withLines(id string, fn func(ctx context.Context, s vcs.LineStager) error) error {
	return a.withRepo(id, writeWorktree, func(ctx context.Context, r vcs.Repository) error {
		s, ok := r.(vcs.LineStager)
		if !ok || !r.Capabilities().LineStaging {
			return errUnsupported
		}
		return fn(ctx, s)
	})
}

// StageLines writes content (built by the UI from the diff it showed) as
// path's index content — staging or unstaging hunks/lines — unless the index
// no longer holds expectedIndex (content_changed).
func (a *App) StageLines(id, path, expectedIndex, content string) error {
	return a.withLines(id, func(ctx context.Context, s vcs.LineStager) error {
		return s.SetIndexContent(ctx, path, expectedIndex, content)
	})
}

// DiscardLines writes content as path's working file — discarding hunks/lines
// — unless the file no longer holds expectedWorking (content_changed).
func (a *App) DiscardLines(id, path, expectedWorking, content string) error {
	return a.withLines(id, func(ctx context.Context, s vcs.LineStager) error {
		return s.SetWorkingContent(ctx, path, expectedWorking, content)
	})
}
