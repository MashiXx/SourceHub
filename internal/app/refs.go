package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// withRefs runs fn on the repo's RefManager (Git only) as a refs-changing write.
func (a *App) withRefs(id string, fn func(ctx context.Context, m vcs.RefManager) error) error {
	return a.withRepo(id, writeRefs, func(ctx context.Context, r vcs.Repository) error {
		m, ok := r.(vcs.RefManager)
		if !ok {
			return errUnsupported
		}
		return fn(ctx, m)
	})
}

func (a *App) CreateBranch(id, name, start string, checkout bool) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.CreateBranch(ctx, name, start, checkout)
	})
}

func (a *App) CheckoutBranch(id, name string) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error { return m.CheckoutBranch(ctx, name) })
}

func (a *App) RenameBranch(id, oldName, newName string) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.RenameBranch(ctx, oldName, newName)
	})
}

func (a *App) DeleteBranch(id, name string, force bool) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.DeleteBranch(ctx, name, force)
	})
}

func (a *App) SetUpstream(id, branch, upstream string) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.SetUpstream(ctx, branch, upstream)
	})
}

func (a *App) CreateTag(id, name, target, message string) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.CreateTag(ctx, name, target, message)
	})
}

func (a *App) DeleteTag(id, name string) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error { return m.DeleteTag(ctx, name) })
}

func (a *App) PushTag(id, remote, name string, del bool) error {
	return a.withRefs(id, func(ctx context.Context, m vcs.RefManager) error {
		return m.PushTag(ctx, remote, name, del)
	})
}
