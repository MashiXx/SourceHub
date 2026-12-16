// Package vcs defines the VCS-neutral types shared by the Git and SVN backends and the UI.
package vcs

import "context"

type Kind string

const (
	KindGit Kind = "git"
	KindSVN Kind = "svn"
)

type ChangeKind string

const (
	Modified   ChangeKind = "modified"
	Added      ChangeKind = "added"
	Deleted    ChangeKind = "deleted"
	Renamed    ChangeKind = "renamed"
	Copied     ChangeKind = "copied"
	TypeChange ChangeKind = "typechange"
	Untracked  ChangeKind = "untracked"
	Conflicted ChangeKind = "conflicted"
)

type FileChange struct {
	Path    string     `json:"path"`
	OldPath string     `json:"oldPath"`
	Kind    ChangeKind `json:"kind"`
	Staged  bool       `json:"staged"`
	// Changelist (SVN): the changelist the file belongs to ("" = none).
	Changelist string `json:"changelist"`
	// LockOwner (SVN): who holds a lock on the file ("" = not locked).
	LockOwner string `json:"lockOwner"`
}

// FileLock is one locked path of an SVN working copy (changed or not). Mine:
// this working copy holds the lock token (so it can commit and unlock it).
type FileLock struct {
	Path  string `json:"path"`
	Owner string `json:"owner"`
	Mine  bool   `json:"mine"`
}

type Status struct {
	Branch    string       `json:"branch"`
	Upstream  string       `json:"upstream"`
	HeadShort string       `json:"headShort"`
	Detached  bool         `json:"detached"`
	NoCommits bool         `json:"noCommits"`
	Ahead     int          `json:"ahead"`
	Behind    int          `json:"behind"`
	Staged    []FileChange `json:"staged"`
	Unstaged  []FileChange `json:"unstaged"`
	// Operation is the multi-step operation in progress (Git): "" (none),
	// "merge", "rebase", "cherry-pick" or "revert". Conflicted files are in
	// Unstaged with Kind "conflicted".
	Operation string `json:"operation"`
	// OperationStep is the rebase position "current/total" (e.g. "3/7"); "" otherwise.
	OperationStep string `json:"operationStep"`
	// Locks (SVN): every locked path. The working copy's own locks come from
	// the local status; locks held by others are those the last "check for
	// updates" (Fetch, which asks the server) saw. Never nil for SVN.
	Locks []FileLock `json:"locks"`
}

type Capabilities struct {
	Staging bool `json:"staging"`
	Stash   bool `json:"stash"`
	Rebase  bool `json:"rebase"`
	// VirtualStaging: Stage/Unstage only mark paths for the next commit (SVN);
	// there is no index, so "staged" diffs equal working diffs.
	VirtualStaging bool `json:"virtualStaging"`
	Amend          bool `json:"amend"`
	Push           bool `json:"push"`
	Fetch          bool `json:"fetch"` // SVN: "check for updates" (no download)
	Branches       bool `json:"branches"`
	// BranchOps: RefManager branch operations (create/checkout/rename/delete/
	// upstream). Branches only means "has a branch list" (SVN lists branches too).
	BranchOps bool `json:"branchOps"`
	// Tags: RefManager tag operations (create/delete/push).
	Tags    bool `json:"tags"`
	Cleanup bool `json:"cleanup"` // implements Cleaner
	Resolve bool `json:"resolve"` // implements Resolver
	// LineStaging: LineStager (stage/unstage/discard single hunks and lines).
	LineStaging bool `json:"lineStaging"`
	// HistoryEdit: HistoryEditor (merge, rebase onto, cherry-pick, revert,
	// reset, and continue/skip/abort of a stopped operation). Git only; SVN
	// merge has its own API.
	HistoryEdit bool `json:"historyEdit"`
	// InteractiveRebase: InteractiveRebaser (reorder/reword/squash/fixup/drop/
	// edit the commits after a chosen one). Git only.
	InteractiveRebase bool `json:"interactiveRebase"`
	// Conflicts3: ConflictResolver (three-way merge editor for conflicted files).
	Conflicts3 bool `json:"conflicts3"`
	// Blame: Blamer. FileHistory: FileHistorian.
	Blame       bool `json:"blame"`
	FileHistory bool `json:"fileHistory"`
	// FileOps: FileOps (add, delete, rename/move). UpdateToRev: Updater
	// (update the working copy to a chosen revision; SVN). Ignore: Ignorer
	// (add paths to an ignore list; Git appends to .gitignore).
	FileOps     bool `json:"fileOps"`
	UpdateToRev bool `json:"updateToRev"`
	Ignore      bool `json:"ignore"`
	// SVNBranch: SVNBrancher (branch/tag copy, switch). SVNMerge: SVNMerger.
	// Locks: Locker. Changelists: Changelister. Properties: PropertyEditor.
	SVNBranch   bool `json:"svnBranch"`
	SVNMerge    bool `json:"svnMerge"`
	Locks       bool `json:"locks"`
	Changelists bool `json:"changelists"`
	Properties  bool `json:"properties"`
	// Submodules: SubmoduleManager. Worktrees: WorktreeManager. LFS:
	// LFSManager (the UI still hides LFS when git-lfs is not installed).
	// Remotes: RemoteManager.
	Submodules bool `json:"submodules"`
	Worktrees  bool `json:"worktrees"`
	LFS        bool `json:"lfs"`
	Remotes    bool `json:"remotes"`
	// RepoBrowser: RepoBrowser (repository browser, revision graph).
	RepoBrowser bool `json:"repoBrowser"`
	// Explorer: Explorer (project explorer snapshot and remote state).
	// ExplorerLastCommits: ExplorerHistorian (last commit per path; Git).
	Explorer            bool `json:"explorer"`
	ExplorerLastCommits bool `json:"explorerLastCommits"`
}

// Resolver marks conflicted paths as resolved (SVN: keep the working file).
type Resolver interface {
	Resolve(ctx context.Context, paths []string) error
}

// Cleaner repairs an interrupted working copy (svn cleanup).
type Cleaner interface {
	Cleanup(ctx context.Context) error
}

// CredentialSetter takes credentials (kept in memory only) for network commands.
type CredentialSetter interface {
	SetCredentials(user, pass string)
}

type Commit struct {
	Hash      string   `json:"hash"`
	ShortHash string   `json:"shortHash"`
	Parents   []string `json:"parents"`
	Author    string   `json:"author"`
	Email     string   `json:"email"`
	Time      int64    `json:"time"` // unix seconds (author date)
	Subject   string   `json:"subject"`
	Body      string   `json:"body"`
	Refs      []string `json:"refs"` // as printed by %D, e.g. "HEAD -> main", "tag: v1", "origin/main"
	// Path / OldPath: set by FileHistorian.FileLog only — the file's path at
	// this commit and, when the commit renamed it, the path before.
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
}

// BlameLine attributes one line of a file to the commit that last changed it.
type BlameLine struct {
	Line    int    `json:"line"` // 1-based
	Text    string `json:"text"` // the line, without its line ending
	Hash    string `json:"hash"` // Git: full hash; SVN: revision number
	Author  string `json:"author"`
	Time    int64  `json:"time"` // unix seconds
	Summary string `json:"summary"`
	// Uncommitted: the line is not in any commit yet (Git: all-zero hash).
	Uncommitted bool `json:"uncommitted"`
}

type Branch struct {
	Name     string `json:"name"`
	Upstream string `json:"upstream"`
	Hash     string `json:"hash"`
	Remote   bool   `json:"remote"`
	Current  bool   `json:"current"`
	Tag      bool   `json:"tag"`
}

// DiffRequest selects one file's two sides. Commit == "" means the working tree:
// Staged=false → index vs working file; Staged=true → HEAD vs index.
// Commit != "" → first parent vs commit.
type DiffRequest struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath"`
	Staged  bool   `json:"staged"`
	Commit  string `json:"commit"`
	// KnownImageKey: the ImageKey of the image diff the caller already holds. When the file's
	// images still hash to it, FileDiff omits the (large) data URLs and sets ImageUnchanged.
	KnownImageKey string `json:"knownImageKey"`
}

type FileDiff struct {
	Path     string `json:"path"`
	Old      string `json:"old"`
	New      string `json:"new"`
	Binary   bool   `json:"binary"`
	TooLarge bool   `json:"tooLarge"`
	// NotUTF8: a side is not valid UTF-8 (the text reaching the UI is lossy).
	NotUTF8 bool `json:"notUtf8"`
	// NotRegular: a side is a symlink or a submodule (gitlink) rather than a file.
	NotRegular bool `json:"notRegular"`
	// OldImage / NewImage: base64 data URLs of the two sides when the file is a previewable
	// image (png/jpg/gif/bmp/webp/svg/ico, each side up to MaxImageBytes). "" = absent side.
	OldImage string `json:"oldImage"`
	NewImage string `json:"newImage"`
	// ImageKey identifies the two image sides (hash of their bytes); ImageUnchanged: it equals
	// the request's KnownImageKey, so OldImage/NewImage were left empty (reuse the held ones).
	ImageKey       string `json:"imageKey"`
	ImageUnchanged bool   `json:"imageUnchanged"`
}

type LogQuery struct {
	Skip  int `json:"skip"`
	Limit int `json:"limit"`
	// Search filters the history; SearchKind is "message", "author", "hash" or "all" (empty = "all").
	Search     string `json:"search"`
	SearchKind string `json:"searchKind"`
	// All lists every branch, tag and remote (Git; HEAD alone when false — the zero value, so existing callers are unchanged).
	All bool `json:"all"`
}

type PullOptions struct {
	Rebase bool `json:"rebase"`
}

type PushOptions struct {
	ForceWithLease bool `json:"forceWithLease"`
}

// CheckedDiscarder is implemented by repositories that can run a
// pre-discard verification inside the same write-queue job as the discard
// itself, so no queued mutation can change the target in between.
// verify runs first; its error aborts the discard untouched.
type CheckedDiscarder interface {
	DiscardChecked(ctx context.Context, changes []FileChange, verify func(context.Context) error) error
}

// Repository is the common interface the app uses for any VCS.
type Repository interface {
	Kind() Kind
	Root() string
	Capabilities() Capabilities

	Status(ctx context.Context) (Status, error)
	Stage(ctx context.Context, paths []string) error
	Unstage(ctx context.Context, paths []string) error
	Discard(ctx context.Context, changes []FileChange) error

	Commit(ctx context.Context, message string, amend bool) error
	HeadMessage(ctx context.Context) (string, error)

	Log(ctx context.Context, q LogQuery) ([]Commit, error)
	CommitFiles(ctx context.Context, hash string) ([]FileChange, error)
	FileDiff(ctx context.Context, req DiffRequest) (FileDiff, error)
	Branches(ctx context.Context) ([]Branch, error)

	Fetch(ctx context.Context, progress func(string)) error
	Pull(ctx context.Context, o PullOptions, progress func(string)) error
	Push(ctx context.Context, o PushOptions, progress func(string)) error
}
