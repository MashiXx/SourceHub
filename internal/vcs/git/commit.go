package git

import "context"

// Owned by Task 4.

func (r *Repo) Commit(ctx context.Context, message string, amend bool) error { return errNotImplemented }
func (r *Repo) HeadMessage(ctx context.Context) (string, error)              { return "", errNotImplemented }
