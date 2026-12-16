package app

import (
	"context"
	"fmt"
	"path/filepath"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
	"sourcehub/internal/vcs/git"
)

// StartClone clones url into dir in the background and returns the op ID ("" if
// a clone is already running). Progress is emitted as op:progress and the end
// as op:done, both with repoId "" and kind "clone"; on success the done event
// carries the opened repository in Repo. Cancel with CancelClone.
//
// Clone is app-level (no repository exists yet), so it has no vcs.Capabilities
// flag; the op registry is shared with fetch/pull/push (repoID "" is the
// clone slot, so only one clone runs at a time).
func (a *App) StartClone(url, dir string, recursive bool) string {
	return a.startRepoless("clone", func(ctx context.Context, progress func(string)) (*RepoInfo, error) {
		if gi := a.ensureGit(); !gi.OK {
			return nil, a.gitErr
		}
		dir = filepath.Clean(dir)
		if err := git.Clone(ctx, git.NewRunner(a.gitPath), url, dir, recursive, progress); err != nil {
			return nil, err
		}
		info, err := a.OpenRepoAs(dir, vcs.KindGit)
		if err != nil {
			return nil, err
		}
		return &info, nil
	})
}

// CancelClone stops a running clone (killing git's process tree and removing
// what it created); a no-op otherwise.
func (a *App) CancelClone() {
	a.mu.Lock()
	var cancel context.CancelFunc
	for _, op := range a.ops {
		if op.repoID == "" {
			cancel = op.cancel
		}
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// InitRepo runs `git init` in dir (created if missing) and opens it as a tab.
// A dir that is already a repository root fails with already_repo.
func (a *App) InitRepo(dir string) (RepoInfo, error) {
	if gi := a.ensureGit(); !gi.OK {
		return RepoInfo{}, a.gitErr
	}
	dir = filepath.Clean(dir)
	err := callSafe(func() error { return git.Init(a.root, git.NewRunner(a.gitPath), dir) })
	if err != nil {
		return RepoInfo{}, apperr.Public(err)
	}
	return a.OpenRepoAs(dir, vcs.KindGit)
}

type replessFunc func(ctx context.Context, progress func(string)) (*RepoInfo, error)

// startRepoless runs fn as a background op that belongs to no repository.
func (a *App) startRepoless(kind string, fn replessFunc) string {
	a.mu.Lock()
	for _, op := range a.ops {
		if op.repoID == "" {
			a.mu.Unlock()
			return ""
		}
	}
	a.opSeq++
	opID := fmt.Sprintf("op-%d", a.opSeq)
	ctx, cancel := context.WithCancel(execx.WithUser(a.root))
	a.ops[opID] = &runningOp{repoID: "", cancel: cancel}
	a.mu.Unlock()

	go func() {
		defer recoverLog("op " + opID)
		var info *RepoInfo
		err := callSafe(func() (e error) {
			info, e = fn(ctx, func(line string) {
				a.send(EventOpProgress, OpProgress{OpID: opID, RepoID: "", Line: line})
			})
			return
		})
		msg := ""
		if err != nil {
			info = nil
			// A cleanup failure is reported even after a cancel: the user must learn the leftover path.
			if _, panicked := err.(*panicError); ctx.Err() != nil && !panicked && apperr.Code(err) != "clone_cleanup_failed" {
				msg = "canceled"
			} else {
				msg = apperr.Public(err).Error()
			}
		}
		cancel()
		a.mu.Lock()
		delete(a.ops, opID)
		a.mu.Unlock()
		a.send(EventOpDone, OpDone{OpID: opID, RepoID: "", Kind: kind, Error: msg, Repo: info})
	}()
	return opID
}
