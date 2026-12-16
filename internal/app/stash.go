package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// withStash runs fn on the repo's Stasher (Git only).
func (a *App) withStash(id string, acc access, fn func(ctx context.Context, s vcs.Stasher) error) error {
	return a.withRepo(id, acc, func(ctx context.Context, r vcs.Repository) error {
		s, ok := r.(vcs.Stasher)
		if !ok || !r.Capabilities().Stash {
			return errUnsupported
		}
		return fn(ctx, s)
	})
}

func (a *App) StashList(id string) (list []vcs.Stash, err error) {
	err = a.withStash(id, readOnly, func(ctx context.Context, s vcs.Stasher) (e error) {
		list, e = s.StashList(ctx)
		return
	})
	if list == nil {
		list = []vcs.Stash{}
	}
	return
}

// StashSave stashes the working changes. It emits repo:changed with refs so the
// sidebar's stash list reloads.
func (a *App) StashSave(id, message string, includeUntracked, keepIndex bool) error {
	return a.withStash(id, writeRefs, func(ctx context.Context, s vcs.Stasher) error {
		return s.StashSave(ctx, message, includeUntracked, keepIndex)
	})
}

// StashApply applies or pops the stash ref, provided it still has the given hash.
func (a *App) StashApply(id, ref, hash string, pop bool) error {
	return a.withStash(id, writeRefs, func(ctx context.Context, s vcs.Stasher) error {
		return s.StashApply(ctx, ref, hash, pop)
	})
}

func (a *App) StashDrop(id, ref, hash string) error {
	return a.withStash(id, writeRefs, func(ctx context.Context, s vcs.Stasher) error {
		return s.StashDrop(ctx, ref, hash)
	})
}

func (a *App) StashFiles(id, ref string) (files []vcs.FileChange, err error) {
	err = a.withStash(id, readOnly, func(ctx context.Context, s vcs.Stasher) (e error) {
		files, e = s.StashFiles(ctx, ref)
		return
	})
	return
}
