package vcs

import "context"

// RefManager is implemented by backends that can create, switch, rename and
// delete branches and tags (Git). It is an optional interface: SVN does not
// implement it and reports Capabilities.BranchOps/Tags false; the App layer
// answers errUnsupported.
type RefManager interface {
	// CreateBranch creates name at startPoint ("" = HEAD); checkout switches to it.
	CreateBranch(ctx context.Context, name, startPoint string, checkout bool) error
	// CheckoutBranch switches to a local branch. For a remote-tracking name
	// such as "origin/feat" it creates and tracks a local branch.
	CheckoutBranch(ctx context.Context, name string) error
	RenameBranch(ctx context.Context, oldName, newName string) error
	// DeleteBranch fails with code branch_not_merged unless force is set.
	DeleteBranch(ctx context.Context, name string, force bool) error
	// SetUpstream sets branch's upstream; upstream == "" removes it.
	SetUpstream(ctx context.Context, branch, upstream string) error
	// CreateTag creates a tag at target ("" = HEAD); annotated when message != "".
	CreateTag(ctx context.Context, name, target, message string) error
	DeleteTag(ctx context.Context, name string) error
	// PushTag pushes tag name to remote ("" = default remote), or deletes it
	// from the remote when del is set.
	PushTag(ctx context.Context, remote, name string, del bool) error
}

// LineStager writes whole-file content built by the UI from a diff it showed
// (hunk/line staging, unstaging and discarding). Both methods compare the
// current side with expected (the text the UI showed, in working-file form)
// and fail with code content_changed when it differs, so a stale view never
// overwrites newer index or working-tree content. Git only; SVN has no index
// and reports Capabilities.LineStaging false.
type LineStager interface {
	// SetIndexContent replaces path's index (stage 0) content. content is in
	// working-file form; clean filters (core.autocrlf, …) are applied.
	SetIndexContent(ctx context.Context, path, expectedIndex, content string) error
	// SetWorkingContent replaces the working file (mode kept; written via a
	// temporary file in the same directory and renamed into place).
	SetWorkingContent(ctx context.Context, path, expectedWorking, content string) error
}

// Stash is one entry of the Git stash stack. Hash identifies it stably:
// Ref ("stash@{n}") shifts whenever an entry above it is dropped or popped.
type Stash struct {
	Ref     string `json:"ref"`
	Index   int    `json:"index"`
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Branch  string `json:"branch"`
	Time    int64  `json:"time"`
}

// Stasher is implemented by backends with a stash (Git; Capabilities.Stash).
// StashApply/StashDrop take the entry's Hash as seen by the UI and, inside the
// write queue job, refuse with code stash_changed when ref no longer points
// at it, so a stale list never acts on a different stash.
type Stasher interface {
	StashList(ctx context.Context) ([]Stash, error)
	// StashSave stashes tracked changes (plus untracked files when
	// includeUntracked). Fails with stash_no_commits on an unborn branch and
	// stash_nothing when there is nothing to save.
	StashSave(ctx context.Context, message string, includeUntracked, keepIndex bool) error
	// StashApply applies (and with pop removes) the stash. A conflicting
	// apply fails with stash_conflict and the stash is kept.
	StashApply(ctx context.Context, ref, hash string, pop bool) error
	StashDrop(ctx context.Context, ref, hash string) error
	// StashFiles lists the files a stash changes, untracked ones included.
	StashFiles(ctx context.Context, ref string) ([]FileChange, error)
}

// MergeOptions: NoFF always creates a merge commit; Squash stages the merged
// changes without committing (no merge in progress afterwards).
type MergeOptions struct {
	NoFF   bool `json:"noFF"`
	Squash bool `json:"squash"`
}

// HistoryEditor is implemented by backends that can merge, rebase,
// cherry-pick, revert and reset (Git; Capabilities.HistoryEdit). Stopping on
// conflicts is not an error: the call returns nil and Status reports
// Operation plus the conflicted files. Commit messages are never edited
// interactively: the default message is kept.
type HistoryEditor interface {
	// Merge merges ref into the current branch. Local changes the merge would
	// overwrite fail with merge_would_overwrite.
	Merge(ctx context.Context, ref string, o MergeOptions) error
	// Rebase rebases the current branch (or detached HEAD) onto onto. A dirty
	// tree fails with rebase_dirty.
	Rebase(ctx context.Context, onto string) error
	// CherryPick / Revert apply (undo) the commits in the given order. Merge
	// commits are refused with merge_commit_needs_parent.
	CherryPick(ctx context.Context, hashes []string) error
	Revert(ctx context.Context, hashes []string) error
	// Reset moves the current branch (or HEAD) to target; mode is "soft",
	// "mixed" or "hard" (hard discards uncommitted changes).
	Reset(ctx context.Context, target, mode string) error
	// ContinueOp / SkipOp / AbortOp act on the operation in progress; with
	// none they fail with nothing_to_continue / nothing_to_skip / nothing_to_abort.
	ContinueOp(ctx context.Context) error
	SkipOp(ctx context.Context) error
	AbortOp(ctx context.Context) error
}
