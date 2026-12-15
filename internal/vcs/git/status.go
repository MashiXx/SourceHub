package git

import (
	"context"

	"sourcehub/internal/vcs"
)

// Owned by Task 3.

func (r *Repo) Status(ctx context.Context) (vcs.Status, error) { return vcs.Status{}, errNotImplemented }
func (r *Repo) Stage(ctx context.Context, paths []string) error  { return errNotImplemented }
func (r *Repo) Unstage(ctx context.Context, paths []string) error {
	return errNotImplemented
}
func (r *Repo) Discard(ctx context.Context, changes []vcs.FileChange) error {
	return errNotImplemented
}
