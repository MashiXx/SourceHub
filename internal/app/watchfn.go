package app

import (
	"context"

	"sourcehub/internal/watch"
)

// defaultWatch watches a repo's working tree (see internal/watch).
// onDegraded receives failures to watch a linked git directory (worktree or
// submodule gitdir/commondir): watching goes on, but ref changes may be missed.
func defaultWatch(ctx context.Context, root string, onChange func(refs bool), onDegraded func(error)) error {
	return watch.WatchOpts(ctx, root, watch.Options{Debounce: watchDebounce, OnChange: onChange, OnDegraded: onDegraded})
}
