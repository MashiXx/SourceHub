package git

import (
	"context"

	"sourcehub/internal/vcs"
)

// Owned by Task 4.

func (r *Repo) Log(ctx context.Context, q vcs.LogQuery) ([]vcs.Commit, error) {
	return nil, errNotImplemented
}
func (r *Repo) CommitFiles(ctx context.Context, hash string) ([]vcs.FileChange, error) {
	return nil, errNotImplemented
}
