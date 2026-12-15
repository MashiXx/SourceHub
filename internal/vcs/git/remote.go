package git

import (
	"context"

	"sourcehub/internal/vcs"
)

// Owned by Task 5.

func (r *Repo) Fetch(ctx context.Context, progress func(string)) error { return errNotImplemented }
func (r *Repo) Pull(ctx context.Context, o vcs.PullOptions, progress func(string)) error {
	return errNotImplemented
}
func (r *Repo) Push(ctx context.Context, o vcs.PushOptions, progress func(string)) error {
	return errNotImplemented
}
