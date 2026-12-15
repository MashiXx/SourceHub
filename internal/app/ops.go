package app

import (
	"context"
	"fmt"

	"sourcehub/internal/vcs"
)

type opFunc func(ctx context.Context, r vcs.Repository, progress func(string)) error

func (a *App) StartFetch(id string) string {
	return a.startOp(id, "fetch", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		return r.Fetch(ctx, p)
	})
}

func (a *App) StartPull(id string, rebase bool) string {
	return a.startOp(id, "pull", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		return r.Pull(ctx, vcs.PullOptions{Rebase: rebase}, p)
	})
}

func (a *App) StartPush(id string, forceWithLease bool) string {
	return a.startOp(id, "push", func(ctx context.Context, r vcs.Repository, p func(string)) error {
		return r.Push(ctx, vcs.PushOptions{ForceWithLease: forceWithLease}, p)
	})
}

// CancelOp cancels a running fetch/pull/push; unknown or finished ops are ignored.
func (a *App) CancelOp(opID string) {
	a.mu.Lock()
	cancel := a.ops[opID]
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// startOp runs fn in the background and returns its op ID. Progress lines are
// emitted as op:progress; completion as op:done followed by repo:changed.
func (a *App) startOp(id, kind string, fn opFunc) string {
	a.mu.Lock()
	a.opSeq++
	opID := fmt.Sprintf("op-%d", a.opSeq)
	or, ok := a.repos[id]
	if !ok {
		a.mu.Unlock()
		// Emit asynchronously so the caller receives the op ID first.
		go a.send(EventOpDone, OpDone{OpID: opID, RepoID: id, Kind: kind, Error: errRepoNotOpen.Error()})
		return opID
	}
	ctx, cancel := context.WithCancel(a.root)
	a.ops[opID] = cancel
	repo := or.repo
	a.mu.Unlock()

	go func() {
		err := fn(ctx, repo, func(line string) {
			a.send(EventOpProgress, OpProgress{OpID: opID, RepoID: id, Line: line})
		})
		msg := ""
		if err != nil {
			if ctx.Err() != nil {
				msg = "canceled"
			} else {
				msg = err.Error()
			}
		}
		cancel()
		a.mu.Lock()
		delete(a.ops, opID)
		a.mu.Unlock()
		a.send(EventOpDone, OpDone{OpID: opID, RepoID: id, Kind: kind, Error: msg})
		a.changed(id)
	}()
	return opID
}
