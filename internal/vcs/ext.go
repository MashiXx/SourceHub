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

// ConflictSides are the versions of one conflicted file the three-way merge
// editor shows. Text fields are in working-file form; they are left empty when
// Binary is set (a side is binary, not valid UTF-8, a link/submodule or too
// large): such files are resolved only by taking one side's whole file.
type ConflictSides struct {
	Path    string `json:"path"`
	Base    string `json:"base"`
	Ours    string `json:"ours"`
	Theirs  string `json:"theirs"`
	Working string `json:"working"`
	// HasBase/HasOurs/HasTheirs: the side exists. No base: both sides added
	// the file (add/add). A missing ours/theirs: that side deleted it
	// (modify/delete); such conflicts are resolved by keeping or deleting the file.
	HasBase    bool `json:"hasBase"`
	HasOurs    bool `json:"hasOurs"`
	HasTheirs  bool `json:"hasTheirs"`
	HasWorking bool `json:"hasWorking"`
	Binary     bool `json:"binary"`
	// WorkingHash is the SHA-256 (hex) of the working file's bytes ("" when
	// missing): ResolveSide refuses with content_changed when it changed since.
	WorkingHash string `json:"workingHash"`
	// Operation that produced the conflict: Git "merge", "rebase",
	// "cherry-pick", "revert" or "" (e.g. a squash merge or stash apply);
	// SVN "update", "switch" or "merge". The UI names the sides from it.
	Operation string `json:"operation"`
	// OursLabel/TheirsLabel describe the sides (ref names, commit hash and
	// subject, revisions); the UI adds the localized role (ours/upstream/…).
	OursLabel   string `json:"oursLabel"`
	TheirsLabel string `json:"theirsLabel"`
}

// ConflictResolver is the three-way merge editor's backend
// (Capabilities.Conflicts3). "ours" is Git's stage 2 / SVN's local (mine)
// version, "theirs" Git's stage 3 / SVN's incoming version.
type ConflictResolver interface {
	// ConflictSides reads path's versions. A path without a conflict fails
	// with not_conflicted; an SVN tree or property conflict with
	// tree_conflict / property_conflict (no text to merge).
	ConflictSides(ctx context.Context, path string) (ConflictSides, error)
	// ResolveContent writes content as the working file (only when it still
	// holds expectedWorking, else content_changed; atomically, mode kept,
	// never through a linked parent directory) and marks path resolved
	// (git add / svn resolve --accept working).
	ResolveContent(ctx context.Context, path, expectedWorking, content string) error
	// ResolveSide resolves path by taking one side's whole file, side "ours"
	// or "theirs" (a side that deleted the file deletes it). expectedHash is
	// ConflictSides.WorkingHash (content_changed when the file changed).
	// SVN tree conflicts skip the hash check: svn resolve --accept
	// mine-full/theirs-full decides them.
	ResolveSide(ctx context.Context, path, side, expectedHash string) error
}

// Blamer annotates a file line by line (Capabilities.Blame).
type Blamer interface {
	// Blame annotates path (repo-relative, slash-separated) as of rev; rev ""
	// is the working copy (Git: uncommitted lines get an all-zero hash and
	// Uncommitted). A binary file fails with blame_binary and one that is not
	// UTF-8 with blame_not_utf8; a file git/svn does not track with
	// blame_untracked.
	Blame(ctx context.Context, path, rev string) ([]BlameLine, error)
}

// FileHistorian lists the commits that changed one file (Capabilities.FileHistory),
// newest first, paged by q.Skip/q.Limit. Git follows renames; each commit
// carries the file's Path (and OldPath when it renamed it) at that commit.
// q.Search and q.All are ignored.
type FileHistorian interface {
	FileLog(ctx context.Context, path string, q LogQuery) ([]Commit, error)
}

// UnpushedLister lists the commits HEAD has that its upstream lacks (Git). No upstream or a
// detached HEAD yields an empty list, not an error. The list is capped (newest first).
type UnpushedLister interface {
	UnpushedHashes(ctx context.Context) ([]string, error)
}

// RemoteHeadsLister asks the current branch's upstream remote (Git) for the branch's head
// without fetching. The map has "remote" (the hash on the remote) and "tracking" (the local
// tracking ref's hash); it is empty for a detached HEAD or a branch without an upstream.
// Never prompts for credentials; an unreachable remote is an error.
type RemoteHeadsLister interface {
	RemoteHeads(ctx context.Context) (map[string]string, error)
}

// Updater updates the working copy to a revision (SVN; Capabilities.UpdateToRev).
type Updater interface {
	// Update runs `svn update`; rev "" or "HEAD" = newest, else a revision
	// number ("1234" or "r1234"). Text conflicts are postponed: they show up as
	// conflicted in Status. Invalid revisions fail with svn_invalid_revision.
	Update(ctx context.Context, rev string, progress func(string)) error
}

// FileOps are the versioned file operations of the file list's context menu
// (Capabilities.FileOps). Paths are repo-relative, slash-separated.
type FileOps interface {
	// Add puts untracked paths under version control (Git: stages them; SVN:
	// schedules them, with parents, for the next commit).
	Add(ctx context.Context, paths []string) error
	// Remove deletes tracked paths from version control and from disk, or only
	// from version control when keepLocal is set (local modifications are
	// discarded without keeping them: the UI asks for confirmation first).
	Remove(ctx context.Context, paths []string, keepLocal bool) error
	// Move renames/moves a file or folder, keeping its history (untracked
	// paths are plainly renamed on disk). The target is validated by CheckMove.
	Move(ctx context.Context, from, to string) error
}

// Ignorer adds paths to the repository's ignore list (Capabilities.Ignore).
// Git appends one anchored, escaped line per path to the root .gitignore.
type Ignorer interface {
	Ignore(ctx context.Context, paths []string) error
}

// SVNLayout describes where an SVN working copy sits in the repository. The
// URLs of trunk/branches/tags are derived from the standard layout and are
// empty when the working copy is not in one (Standard false).
type SVNLayout struct {
	RepoRoot    string `json:"repoRoot"`
	URL         string `json:"url"`         // the working copy root's URL
	RelativeURL string `json:"relativeUrl"` // e.g. "^/trunk"
	Revision    int64  `json:"revision"`
	Standard    bool   `json:"standard"`
	// Kind is "trunk", "branch", "tag" or "" (not standard); Name the branch/tag name.
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	TrunkURL    string `json:"trunkUrl"`
	BranchesURL string `json:"branchesUrl"`
	TagsURL     string `json:"tagsUrl"`
}

// SVNBrancher copies and switches (Capabilities.SVNBranch).
type SVNBrancher interface {
	Layout(ctx context.Context) (SVNLayout, error)
	// SVNBranchTag runs a server-side `svn copy srcURL dstURL -m message`
	// (srcURL may carry an "@rev" peg). A non-empty message is required and
	// an existing destination is refused with svn_dest_exists.
	SVNBranchTag(ctx context.Context, srcURL, dstURL, message string) error
	// Switch runs `svn switch`; rev "" = HEAD. Conflicts are postponed.
	Switch(ctx context.Context, url, rev string, progress func(string)) error
}

// MergeEntry is one line of `svn merge` output: Action (U, A, D, C, G, E, R,
// M, ...), Props (the property column) and the path as svn printed it.
type MergeEntry struct {
	Action string `json:"action"`
	Props  string `json:"props"`
	Path   string `json:"path"`
}

// SVNMerger merges into the working copy (Capabilities.SVNMerge). With dryRun
// nothing in the working copy changes and the entries are the preview.
// Conflicts are postponed: they appear in Status.
type SVNMerger interface {
	// MergeRange merges revs: "100:120" (a range) or "-c 105,107" (changes).
	MergeRange(ctx context.Context, srcURL, revs string, dryRun bool, progress func(string)) ([]MergeEntry, error)
	// MergeAuto merges everything not yet merged from srcURL (svn >= 1.8
	// automatic merge; it also covers the old "reintegrate").
	MergeAuto(ctx context.Context, srcURL string, dryRun bool, progress func(string)) ([]MergeEntry, error)
}

// Locker locks and unlocks files (Capabilities.Locks).
type Locker interface {
	// Lock takes the lock; steal breaks another user's lock.
	Lock(ctx context.Context, paths []string, message string, steal bool) error
	// Unlock releases; force breaks a lock held by someone else.
	Unlock(ctx context.Context, paths []string, force bool) error
}

// Changelister groups files into named changelists (Capabilities.Changelists).
type Changelister interface {
	ChangelistAdd(ctx context.Context, name string, paths []string) error
	ChangelistRemove(ctx context.Context, paths []string) error
}

// PropertyEditor reads and writes versioned properties (Capabilities.Properties).
// path "" or "." is the working copy root.
type PropertyEditor interface {
	Properties(ctx context.Context, path string) (map[string]string, error)
	// PropertiesEx is Properties plus the names whose value is not valid UTF-8
	// text (their returned value is lossy: the UI shows them read-only).
	PropertiesEx(ctx context.Context, path string) (map[string]string, []string, error)
	SetProperty(ctx context.Context, path, name, value string) error
	DeleteProperty(ctx context.Context, path, name string) error
}

// Submodule is one entry of `git submodule status --recursive`. State is
// "ok", "uninitialized" (not cloned/registered yet), "modified" (checked out
// at a commit other than the one the superproject records) or "conflict".
// AbsPath is the folder on disk (for "open as tab").
type Submodule struct {
	Path     string `json:"path"`
	AbsPath  string `json:"absPath"`
	Hash     string `json:"hash"`
	State    string `json:"state"`
	Describe string `json:"describe"`
}

// SubmoduleManager lists and updates submodules (Capabilities.Submodules; Git).
type SubmoduleManager interface {
	Submodules(ctx context.Context) ([]Submodule, error)
	// SubmoduleUpdate runs `git submodule update --recursive` for paths ("" /
	// empty = all), with --init when init is set. Paths must be listed
	// submodules (submodule_unknown otherwise). Only network transports of the
	// clone allowlist minus file:// are permitted (see git.submoduleAllowFile).
	SubmoduleUpdate(ctx context.Context, paths []string, init bool, progress func(string)) error
}

// Worktree is one linked (or the main) working tree of a repository.
type Worktree struct {
	Path     string `json:"path"`
	Head     string `json:"head"`
	Branch   string `json:"branch"` // short name; "" when detached or bare
	Main     bool   `json:"main"`   // the first entry: the repository's own working tree
	Detached bool   `json:"detached"`
	Bare     bool   `json:"bare"`
	Locked   bool   `json:"locked"`
	Prunable bool   `json:"prunable"`
}

// WorktreeManager lists, adds and removes linked worktrees (Capabilities.Worktrees; Git).
type WorktreeManager interface {
	Worktrees(ctx context.Context) ([]Worktree, error)
	// WorktreeAdd creates a worktree at path (must not exist or be an empty
	// directory) checking out branch; with newBranch the branch is created at HEAD.
	WorktreeAdd(ctx context.Context, path, branch string, newBranch bool) error
	// WorktreeRemove removes a linked worktree. The main worktree and the one
	// the repository itself is open in are refused; a dirty one needs force
	// (worktree_dirty otherwise).
	WorktreeRemove(ctx context.Context, path string, force bool) error
}

// LFSInfo describes Git LFS use. Installed is false (and everything else
// empty) when `git lfs version` fails: the UI then hides LFS entirely.
type LFSInfo struct {
	Installed bool     `json:"installed"`
	Tracked   []string `json:"tracked"`
	Files     int      `json:"files"`
}

// LFSManager (Capabilities.LFS; Git).
type LFSManager interface {
	LFSInfo(ctx context.Context) (LFSInfo, error)
	// LFSTrack runs `git lfs track|untrack pattern`; .gitattributes then
	// shows as a change.
	LFSTrack(ctx context.Context, pattern string, untrack bool) error
	// LFSPull downloads the LFS objects of the current checkout.
	LFSPull(ctx context.Context, progress func(string)) error
}

// Remote is a configured remote. The URLs are shown to the user, so any
// user:password@ part is removed from them. PushURL equals FetchURL unless a
// separate push URL is set.
type Remote struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetchUrl"`
	PushURL  string `json:"pushUrl"`
}

// RemoteManager manages configured remotes (Capabilities.Remotes; Git).
type RemoteManager interface {
	Remotes(ctx context.Context) ([]Remote, error)
	RemoteAdd(ctx context.Context, name, url string) error
	RemoteRemove(ctx context.Context, name string) error
	RemoteRename(ctx context.Context, oldName, newName string) error
	// RemoteSetURL changes the fetch URL, or the push URL when push is set.
	RemoteSetURL(ctx context.Context, name, url string, push bool) error
}

// RemoteEntry is one item of a repository folder listing (SVN `svn list`).
// URL is the entry's full, percent-escaped URL: pass it back to List/Cat as is
// (the backend appends the revision peg and takes care of "@" in names).
type RemoteEntry struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // "file" or "dir"
	Size   int64  `json:"size"` // files only (0 for folders)
	Rev    string `json:"rev"`  // revision of the last change
	Author string `json:"author"`
	Time   int64  `json:"time"` // unix seconds of the last change
	Lock   string `json:"lock"` // owner of the repository lock ("" = not locked)
	URL    string `json:"url"`
}

// GraphLane is one line of the revision graph: trunk, a branch or a tag.
// ID is its repository path ("/trunk", "/branches/b1", "/proj/tags/v1").
type GraphLane struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // "trunk", "branch" or "tag"
	Name string `json:"name"` // "trunk", "b1", "v1"
	Base string `json:"base"` // project folder ("" = repository root)
}

// GraphNode is one point of the revision graph. Kind: "create" (lane started
// without a copy), "copy" (branch/tag created from From@FromRev), "merge"
// (svn:mergeinfo gained Revs from lane From), "delete" (lane removed) or
// "head" (newest revision seen on the lane). Head marks the lane's newest
// revision on a node of another kind.
type GraphNode struct {
	Rev     int64  `json:"rev"`
	Lane    string `json:"lane"`
	Kind    string `json:"kind"`
	Author  string `json:"author"`
	Time    int64  `json:"time"`
	Message string `json:"message"` // first line of the log message
	// From / FromRev: the lane (or, outside any lane, the repository path) a copy or merge
	// came from, and the revision it was copied at. Revs: merged revisions ("3-4,7").
	From    string `json:"from"`
	FromRev int64  `json:"fromRev"`
	Revs    string `json:"revs"`
	Head    bool   `json:"head"`
}

// RevGraph is the graph built from the newest revisions of the repository.
// Truncated: older revisions exist that were not read (raise the limit).
type RevGraph struct {
	Lanes     []GraphLane `json:"lanes"`
	Nodes     []GraphNode `json:"nodes"`
	Truncated bool        `json:"truncated"`
	// MergesPartial: merge detection did not finish (time ran out), so some merges may be missing.
	MergesPartial bool `json:"mergesPartial"`
	// Scanned: how many revisions were read; Oldest: the oldest one among them.
	Scanned int   `json:"scanned"`
	Oldest  int64 `json:"oldest"`
}

// RepoBrowser browses the repository itself, without a working copy
// (Capabilities.RepoBrowser; SVN). rev is "" / "HEAD" or a revision number.
type RepoBrowser interface {
	// List lists the folder url at rev: folders first, then files, by name.
	List(ctx context.Context, url, rev string) ([]RemoteEntry, error)
	// Cat reads the file url at rev as a FileDiff with New = the content and
	// Old = "" (Binary / TooLarge / NotUTF8 / image fields as in a diff).
	// A folder fails with svn_not_file, a missing path with svn_path_not_found.
	Cat(ctx context.Context, url, rev string) (FileDiff, error)
	// RevisionGraph builds the branch/tag/merge graph from the newest `limit`
	// revisions of the whole repository (default 500, at most 5000).
	RevisionGraph(ctx context.Context, limit int) (RevGraph, error)
	// RevisionInfo reads revision rev of the repository itself (log entry and
	// all changed paths), independent of the working copy's history. url
	// ("^/trunk" or a full URL) is the path the caller is looking at: changed
	// paths at or below it are flagged InSelection. A revision that does not
	// exist fails with svn_revision_not_found.
	RevisionInfo(ctx context.Context, url, rev string) (RevisionInfo, error)
}

// RevisionInfo is one repository revision with its changed paths.
type RevisionInfo struct {
	Commit Commit         `json:"commit"`
	Paths  []RevisionPath `json:"paths"`
	// Selection is the repository path the request was about ("/branches/b1").
	Selection string `json:"selection"`
	// MorePaths: how many changed paths were left out (the list is capped).
	MorePaths int `json:"morePaths"`
}

// RevisionPath is one changed path of a revision. Action is A, M, D or R.
type RevisionPath struct {
	Action       string `json:"action"`
	Kind         string `json:"kind"` // "file", "dir" or ""
	Path         string `json:"path"` // repository path
	CopyFromPath string `json:"copyFromPath"`
	CopyFromRev  int64  `json:"copyFromRev"`
	InSelection  bool   `json:"inSelection"`
}

// RebaseItem is one commit of an interactive rebase todo list. Action is
// pick, reword, squash, fixup, drop or edit. Message is the full commit
// message: RebaseTodo fills it with the current one (reword starts from it);
// RunInteractiveRebase uses it for reword (required, non-blank) and for squash
// (optional: the final message of the combined commit; blank keeps git's
// concatenation of both messages). It is ignored for the other actions.
type RebaseItem struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Action  string `json:"action"`
	Message string `json:"message"`
}

// InteractiveRebaser is implemented by backends that can edit the commits
// base..HEAD (Git; Capabilities.InteractiveRebase). Like HistoryEditor, a stop
// on conflicts or at an `edit` item is not an error: the call returns nil and
// Status reports Operation, which Continue/Skip/Abort then drive.
type InteractiveRebaser interface {
	// RebaseTodo lists the commits base..HEAD, oldest first, all "pick". It
	// fails with rebase_detached (detached HEAD), rebase_has_merges (a merge
	// commit in the range), rebase_nothing (empty range) or
	// rebase_base_not_ancestor.
	RebaseTodo(ctx context.Context, base string) ([]RebaseItem, error)
	// RunInteractiveRebase rewrites base..HEAD to items (oldest first; must be
	// exactly the commits RebaseTodo lists, else rebase_changed). Beyond
	// RebaseTodo's errors: rebase_dirty with uncommitted changes (nothing is
	// autostashed), rebase_bad_action, rebase_squash_first (squash/fixup with
	// no earlier kept commit) and rebase_empty_message.
	RunInteractiveRebase(ctx context.Context, base string, items []RebaseItem) error
}

// Local states of an ExplorerEntry.
const (
	LocalUnchanged  = "unchanged"
	LocalModified   = "modified"
	LocalAdded      = "added"
	LocalDeleted    = "deleted" // scheduled for deletion (git: staged delete; svn delete)
	LocalMissing    = "missing" // tracked but gone from disk, not scheduled
	LocalRenamed    = "renamed" // the new path of a rename/move
	LocalUntracked  = "untracked"
	LocalIgnored    = "ignored"
	LocalConflicted = "conflicted"
	LocalReplaced   = "replaced" // SVN: deleted and re-added in one commit
)

// ExplorerEntry is one file or folder of the project explorer. Path is
// relative to the root and '/'-separated; Size comes from os.Lstat (0 for
// folders and missing files). LastRev/Author/LockOwner are SVN only (Git
// fills the last commit lazily through ExplorerHistorian).
type ExplorerEntry struct {
	Path      string `json:"path"`
	Dir       bool   `json:"dir"`
	Local     string `json:"local"`
	LastRev   string `json:"lastRev"`
	Author    string `json:"author"`
	LockOwner string `json:"lockOwner"`
	Size      int64  `json:"size"`
}

// ExplorerSnapshot is the flat list of every entry of a working tree, sorted
// by Path (a folder always precedes its contents). Truncated: there were more
// than ExplorerMaxEntries entries and the rest were dropped.
type ExplorerSnapshot struct {
	Entries   []ExplorerEntry `json:"entries"`
	Truncated bool            `json:"truncated"`
}

// ExplorerRemote is a path the next update/pull would change. State is
// "modified", "added" or "deleted"; Rev is the revision (SVN) or upstream
// commit (Git, short hash) it would come from.
type ExplorerRemote struct {
	Path  string `json:"path"`
	State string `json:"state"`
	Rev   string `json:"rev"`
}

// ExplorerMaxEntries caps an ExplorerSnapshot (a variable so tests can lower it).
var ExplorerMaxEntries = 200000

// ExplorerLastCommitsMax is the most paths one ExplorerLastCommits call takes.
const ExplorerLastCommitsMax = 500

// Explorer backs the project explorer panels (Capabilities.Explorer). Both
// calls are read-only.
type Explorer interface {
	// ExplorerTree lists every tracked, untracked and ignored entry (ignored
	// folders as one entry, not expanded) with its local state.
	ExplorerTree(ctx context.Context) (ExplorerSnapshot, error)
	// ExplorerRemote lists the paths changed on the server/upstream. Git uses
	// the last fetch (no network); SVN asks the server (`status -u`).
	ExplorerRemote(ctx context.Context) ([]ExplorerRemote, error)
}

// ExplorerHistorian returns the newest commit touching each path (folders:
// anything inside). Paths with no commit are absent from the map. More than
// ExplorerLastCommitsMax paths fail with over_limit. Git only
// (Capabilities.ExplorerLastCommits); SVN entries already carry LastRev.
type ExplorerHistorian interface {
	ExplorerLastCommits(ctx context.Context, paths []string) (map[string]Commit, error)
}
