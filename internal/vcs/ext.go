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
