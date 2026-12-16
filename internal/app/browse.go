package app

import (
	"context"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

// Repository browser and revision graph bindings (SVN, Capabilities.RepoBrowser). The reads go
// over the network and can be slow, so each carries a token the UI can pass to
// SVNBrowseCancel; they do not use the one-op-per-repo queue of startOp, so a browse never
// blocks an update or commit. An unknown token ("") just means "not cancellable".

// withBrowse is withRepo for a read that SVNBrowseCancel(token) can stop.
func (a *App) withBrowse(id, token string, fn func(ctx context.Context, b vcs.RepoBrowser) error) error {
	r, err := a.repo(id)
	if err != nil {
		return err
	}
	b, ok := r.(vcs.RepoBrowser)
	if !ok || !r.Capabilities().RepoBrowser {
		return errUnsupported
	}
	ctx, cancel := context.WithTimeout(a.root, readTimeout)
	defer cancel()
	if token != "" {
		a.browse.Store(token, cancel)
		defer a.browse.Delete(token)
	}
	if err := callSafe(func() error { return fn(ctx, b) }); err != nil {
		if ctx.Err() == context.Canceled {
			return apperr.New("canceled")
		}
		return apperr.Public(err)
	}
	return nil
}

// SVNBrowseCancel stops the read started with token; finished or unknown tokens are ignored.
func (a *App) SVNBrowseCancel(token string) {
	if c, ok := a.browse.Load(token); ok {
		c.(context.CancelFunc)()
	}
}

// SVNList lists the repository folder url at rev ("" = HEAD).
func (a *App) SVNList(id, url, rev, token string) (es []vcs.RemoteEntry, err error) {
	err = a.withBrowse(id, token, func(ctx context.Context, b vcs.RepoBrowser) (e error) {
		es, e = b.List(ctx, url, rev)
		return
	})
	return
}

// SVNCat reads the repository file url at rev for a preview (New = the content).
func (a *App) SVNCat(id, url, rev, token string) (d vcs.FileDiff, err error) {
	err = a.withBrowse(id, token, func(ctx context.Context, b vcs.RepoBrowser) (e error) {
		d, e = b.Cat(ctx, url, rev)
		return
	})
	return
}

// SVNRevisionGraph builds the branch/tag/merge graph of the newest limit revisions.
func (a *App) SVNRevisionGraph(id string, limit int, token string) (g vcs.RevGraph, err error) {
	err = a.withBrowse(id, token, func(ctx context.Context, b vcs.RepoBrowser) (e error) {
		g, e = b.RevisionGraph(ctx, limit)
		return
	})
	return
}

// SVNRevisionInfo reads revision rev of the repository (log entry and changed paths) for the
// path url the user was looking at; it works for revisions outside the working copy's history.
func (a *App) SVNRevisionInfo(id, url, rev, token string) (ri vcs.RevisionInfo, err error) {
	err = a.withBrowse(id, token, func(ctx context.Context, b vcs.RepoBrowser) (e error) {
		ri, e = b.RevisionInfo(ctx, url, rev)
		return
	})
	return
}
