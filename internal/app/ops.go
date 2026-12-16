package app

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

type opFunc func(ctx context.Context, r vcs.Repository, progress func(string)) error

// runningOp is a fetch/pull/push in flight.
type runningOp struct {
	repoID string
	cancel context.CancelFunc
}

// panicError is returned by callSafe when fn panicked.
type panicError struct{ v any }

func (e *panicError) Error() string {
	return apperr.New("internal").WithDetail(fmt.Sprint(e.v)).Error()
}

// callSafe runs fn and turns a panic into an error so a backend bug cannot
// crash the app.
func callSafe(fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			log.Printf("panic: %v\n%s", v, debug.Stack())
			err = &panicError{v}
		}
	}()
	return fn()
}

// recoverLog swallows and logs a panic in a background goroutine.
func recoverLog(what string) {
	if v := recover(); v != nil {
		log.Printf("panic in %s: %v\n%s", what, v, debug.Stack())
	}
}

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
	op := a.ops[opID]
	a.mu.Unlock()
	if op != nil {
		op.cancel()
	}
}

// startOp runs fn in the background and returns its op ID. Progress lines are
// emitted as op:progress; completion as op:done followed by
// repo:changed{refs:true} (if the repo is still open). Closing the repo or
// shutting down cancels the op. Only one op runs per repo: while one is
// active, startOp returns "" and emits nothing.
func (a *App) startOp(id, kind string, fn opFunc) string {
	a.mu.Lock()
	for _, op := range a.ops {
		if op.repoID == id {
			a.mu.Unlock()
			return ""
		}
	}
	a.opSeq++
	opID := fmt.Sprintf("op-%d", a.opSeq)
	or, ok := a.repos[id]
	if !ok {
		a.mu.Unlock()
		// Emit asynchronously so the caller receives the op ID first.
		go a.send(EventOpDone, OpDone{OpID: opID, RepoID: id, Kind: kind, Error: errRepoNotOpen.Error()})
		return opID
	}
	// User-origin: the console shows these processes' output even for read commands.
	ctx, cancel := context.WithCancel(execx.WithUser(a.root))
	a.ops[opID] = &runningOp{repoID: id, cancel: cancel}
	repo := or.repo
	a.mu.Unlock()

	go func() {
		defer recoverLog("op " + opID) // emit callbacks must not crash the app either
		err := callSafe(func() error {
			return fn(ctx, repo, func(line string) {
				a.send(EventOpProgress, OpProgress{OpID: opID, RepoID: id, Line: line})
			})
		})
		msg := ""
		if err != nil {
			if _, panicked := err.(*panicError); ctx.Err() != nil && !panicked {
				msg = "canceled"
			} else {
				msg = apperr.Public(err).Error()
			}
		}
		cancel()
		a.mu.Lock()
		delete(a.ops, opID)
		_, stillOpen := a.repos[id]
		a.mu.Unlock()
		a.send(EventOpDone, OpDone{OpID: opID, RepoID: id, Kind: kind, Error: msg})
		if stillOpen {
			a.changed(id, true)
		}
	}()
	return opID
}
