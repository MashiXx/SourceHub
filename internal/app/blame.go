package app

import (
	"context"

	"sourcehub/internal/vcs"
)

// Blame annotates path line by line as of rev ("" = the working copy).
func (a *App) Blame(id, path, rev string) (lines []vcs.BlameLine, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		b, ok := r.(vcs.Blamer)
		if !ok || !r.Capabilities().Blame {
			return errUnsupported
		}
		lines, e = b.Blame(ctx, path, rev)
		return
	})
	return
}

// FileLog returns one page of the commits that changed path (see vcs.FileHistorian).
func (a *App) FileLog(id, path string, q vcs.LogQuery) (cs []vcs.Commit, err error) {
	err = a.withRepo(id, readOnly, func(ctx context.Context, r vcs.Repository) (e error) {
		h, ok := r.(vcs.FileHistorian)
		if !ok || !r.Capabilities().FileHistory {
			return errUnsupported
		}
		cs, e = h.FileLog(ctx, path, q)
		return
	})
	return
}
