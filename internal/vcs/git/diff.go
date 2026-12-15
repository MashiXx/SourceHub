package git

import (
	"context"

	"sourcehub/internal/vcs"
)

// Owned by Task 4.

func (r *Repo) FileDiff(ctx context.Context, req vcs.DiffRequest) (vcs.FileDiff, error) {
	return vcs.FileDiff{}, errNotImplemented
}
