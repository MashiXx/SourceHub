package app

import (
	"context"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// withHistory runs fn on the repo's HistoryEditor (Git only) as a refs-changing
// write: repo:changed{refs:true} also follows a stop on conflicts (nil error),
// so status (Operation, conflicted files) and history reload.
func (a *App) withHistory(id string, fn func(ctx context.Context, h vcs.HistoryEditor) error) error {
	return a.withRepo(id, writeRefs, func(ctx context.Context, r vcs.Repository) error {
		h, ok := r.(vcs.HistoryEditor)
		if !ok || !r.Capabilities().HistoryEdit {
			return errUnsupported
		}
		return fn(ctx, h)
	})
}

// Merge merges ref into the current branch.
// A squash merge stopped on conflicts fails with squash_conflicts (there is
// no operation for the banner), yet the working tree changed: repo:changed is
// emitted for it too.
func (a *App) Merge(id, ref string, o vcs.MergeOptions) error {
	err := a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.Merge(ctx, ref, o) })
	if apperr.Code(err) == "squash_conflicts" {
		a.changed(id, true)
	}
	return err
}

// Rebase rebases the current branch onto onto.
func (a *App) Rebase(id, onto string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.Rebase(ctx, onto) })
}

func (a *App) CherryPick(id string, hashes []string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.CherryPick(ctx, hashes) })
}

func (a *App) Revert(id string, hashes []string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.Revert(ctx, hashes) })
}

// Reset moves the current branch to target; mode is "soft", "mixed" or "hard".
func (a *App) Reset(id, target, mode string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.Reset(ctx, target, mode) })
}

// ContinueOp continues the stopped merge/rebase/cherry-pick/revert (default message kept).
func (a *App) ContinueOp(id string) error {
	err := a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.ContinueOp(ctx) })
	if apperr.Code(err) == "rebase_hook_failed" {
		a.changed(id, true) // stopped again at the same commit
	}
	return err
}

func (a *App) SkipOp(id string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.SkipOp(ctx) })
}

func (a *App) AbortOp(id string) error {
	return a.withHistory(id, func(ctx context.Context, h vcs.HistoryEditor) error { return h.AbortOp(ctx) })
}

// RebaseTodo lists the commits base..HEAD (oldest first) an interactive rebase
// from base would edit; see vcs.InteractiveRebaser.
func (a *App) RebaseTodo(id, base string) (items []vcs.RebaseItem, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		ir, ok := r.(vcs.InteractiveRebaser)
		if !ok || !r.Capabilities().InteractiveRebase {
			return errUnsupported
		}
		items, e = ir.RebaseTodo(ctx, base)
		return
	})
	return
}

// InteractiveRebase rewrites base..HEAD to items. A stop on conflicts or at an
// `edit` item returns nil: the banner (Continue/Skip/Abort) takes over.
func (a *App) InteractiveRebase(id, base string, items []vcs.RebaseItem) error {
	err := a.interactiveRebase(id, base, items)
	// A hook refusing a message stops the rebase (an error for the user), yet the
	// repo changed: reload the status so the banner shows.
	if apperr.Code(err) == "rebase_hook_failed" {
		a.changed(id, true)
	}
	return err
}

func (a *App) interactiveRebase(id, base string, items []vcs.RebaseItem) error {
	return a.withRepo(id, writeRefs, func(ctx context.Context, r vcs.Repository) error {
		ir, ok := r.(vcs.InteractiveRebaser)
		if !ok || !r.Capabilities().InteractiveRebase {
			return errUnsupported
		}
		return ir.RunInteractiveRebase(ctx, base, items)
	})
}
