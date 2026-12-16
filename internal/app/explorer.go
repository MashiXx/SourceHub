package app

import (
	"context"
	"time"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

// Project explorer bindings (Capabilities.Explorer / ExplorerLastCommits).
// All three are reads: they never use the one-op-per-repo queue of startOp nor
// the repo's write queue, so the explorer never blocks an update or commit.

// explorerRemoteTimeout bounds ExplorerRemote: on SVN it is `svn status -u`
// over the whole working copy against the server, which can take longer than
// an ordinary read; the UI can stop it earlier with ExplorerRemoteCancel.
var explorerRemoteTimeout = 5 * time.Minute

// ExplorerTree returns the flat list of every entry of the working tree with
// its local state (see vcs.Explorer).
func (a *App) ExplorerTree(id string) (snap vcs.ExplorerSnapshot, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		x, ok := r.(vcs.Explorer)
		if !ok || !r.Capabilities().Explorer {
			return errUnsupported
		}
		snap, e = x.ExplorerTree(ctx)
		return
	})
	return
}

// ExplorerRemote lists the paths the next update/pull would change (Git: from
// the last fetch; SVN: asks the server). Not cancellable; see
// ExplorerRemoteCancelable.
func (a *App) ExplorerRemote(id string) ([]vcs.ExplorerRemote, error) {
	return a.ExplorerRemoteCancelable(id, "", false)
}

// ExplorerRemoteCancelable is ExplorerRemote with a token the UI can pass to
// ExplorerRemoteCancel (token "" = not cancellable). A cancelled call fails
// with "canceled". user marks a refresh the user asked for (the explorer's
// refresh button): its commands show in the console as user commands, like a
// fetch/update; automatic refreshes stay background reads.
func (a *App) ExplorerRemoteCancelable(id, token string, user bool) ([]vcs.ExplorerRemote, error) {
	r, err := a.repo(id)
	if err != nil {
		return nil, err
	}
	x, ok := r.(vcs.Explorer)
	if !ok || !r.Capabilities().Explorer {
		return nil, errUnsupported
	}
	base := a.root
	if user {
		base = execx.WithUser(base)
	}
	ctx, cancel := context.WithTimeout(base, explorerRemoteTimeout)
	defer cancel()
	if token != "" {
		a.browse.Store(token, cancel)
		defer a.browse.Delete(token)
	}
	var res []vcs.ExplorerRemote
	if err := callSafe(func() (e error) { res, e = x.ExplorerRemote(ctx); return }); err != nil {
		if ctx.Err() == context.Canceled {
			return nil, apperr.New("canceled")
		}
		return nil, apperr.Public(err)
	}
	return res, nil
}

// ExplorerRemoteCancel stops the ExplorerRemoteCancelable call started with
// token; finished or unknown tokens are ignored.
func (a *App) ExplorerRemoteCancel(token string) { a.SVNBrowseCancel(token) }

// ExplorerLastCommits returns the newest commit touching each path (Git; the
// UI asks for the rows on screen). More than vcs.ExplorerLastCommitsMax paths
// fail with over_limit.
func (a *App) ExplorerLastCommits(id string, paths []string) (cs map[string]vcs.Commit, err error) {
	if len(paths) > vcs.ExplorerLastCommitsMax {
		return nil, apperr.Public(apperr.New("over_limit", "max", vcs.ExplorerLastCommitsMax))
	}
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		h, ok := r.(vcs.ExplorerHistorian)
		if !ok || !r.Capabilities().ExplorerLastCommits {
			return errUnsupported
		}
		cs, e = h.ExplorerLastCommits(ctx, paths)
		return
	})
	return
}
