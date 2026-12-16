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
