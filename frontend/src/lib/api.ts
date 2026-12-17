// Typed access to the Go backend (Wails bindings) and backend events.
import * as App from '../../wailsjs/go/app/App'
import type { app, github, settings, vcs } from '../../wailsjs/go/models'
import { EventsOn, BrowserOpenURL } from '../../wailsjs/runtime/runtime'

export type RepoInfo = app.RepoInfo
export type GitInfo = app.GitInfo
export type RecentRepo = settings.RecentRepo
export type Settings = settings.Settings
export type Status = vcs.Status
export type FileChange = vcs.FileChange
export type Commit = vcs.Commit
export type Branch = vcs.Branch
export type Stash = vcs.Stash
export type Submodule = vcs.Submodule
export type Worktree = vcs.Worktree
export type LFSInfo = vcs.LFSInfo
export type Remote = vcs.Remote
export type DiffRequest = vcs.DiffRequest
export type FileDiff = vcs.FileDiff
export type GitHubRepo = github.Repo
export type GitHubAccount = github.Account
export type GitHubState = app.GitHubState
export type GitHubRepoList = app.GitHubRepoList
export type SVNLayout = vcs.SVNLayout
export type MergeEntry = vcs.MergeEntry
export type FileLock = vcs.FileLock
export type ConflictSides = vcs.ConflictSides
export type BlameLine = vcs.BlameLine
export type RemoteEntry = vcs.RemoteEntry
export type ConsoleLine = app.ConsoleLine
export type RevGraph = vcs.RevGraph
export type RevisionInfo = vcs.RevisionInfo
export type ExplorerEntry = vcs.ExplorerEntry
export type ExplorerRemote = vcs.ExplorerRemote
export type ExplorerSnapshot = vcs.ExplorerSnapshot
export type ConflictSide = 'ours' | 'theirs'
export type ChangeKind =
  | 'modified' | 'added' | 'deleted' | 'renamed' | 'copied' | 'typechange' | 'untracked' | 'conflicted'

export type OpKind = 'fetch' | 'pull' | 'push' | 'update' | 'switch' | 'merge' | 'submodule' | 'lfs'
export type ResetMode = 'soft' | 'mixed' | 'hard'
export interface OpProgress { opId: string; repoId: string; line: string }
/** `repo` is set when a repo-less op (clone, kind "clone", repoId "") opened a repository. */
export interface OpDone { opId: string; repoId: string; kind: OpKind | 'clone'; error: string; repo?: RepoInfo | null }
/** `refs` is true when HEAD/refs/history may have changed (history and branches reload). */
export interface RepoChanged { repoId: string; refs: boolean }
/** The repo's file watcher failed to start or stopped: auto-refresh is unavailable. */
export interface WatchError { repoId: string; error: string }
/** Saving settings failed in the background (opening/closing a tab). */
export interface SettingsError { error: string }

export interface EventPayloads {
  'op:progress': OpProgress
  'op:done': OpDone
  'repo:changed': RepoChanged
  'watch:error': WatchError
  'settings:error': SettingsError
  /** The backend changed the project list (an open added a project); reload it with Projects(). */
  'projects:changed': null
  /** Console lines since the last event (batched ≤ every 50 ms; may carry thousands). */
  'console:lines': ConsoleLine[]
}
export type EventName = keyof EventPayloads

export const api = {
  gitInfo: () => App.GitInfo(),
  pickFolder: () => App.PickFolder(),
  openRepo: (path: string) => App.OpenRepo(path),
  openRepoAs: (path: string, kind: 'git' | 'svn') => App.OpenRepoAs(path, kind),
  closeRepo: (id: string) => App.CloseRepo(id),
  /** Stored watcher failure of an open repo (structured JSON) or "" while auto-refresh works. */
  watchStatus: (id: string) => App.WatchStatus(id),
  restoreTabs: () => App.RestoreTabs(),
  /** Once per run: a corrupt settings file was moved to a backup, or the file was unreadable. */
  settingsNotice: () => App.SettingsNotice(),
  recentRepos: () => App.RecentRepos(),
  getSettings: () => App.GetSettings(),
  setTheme: (t: 'system' | 'dark' | 'light') => App.SetTheme(t),
  setLanguage: (lang: 'vi' | 'en') => App.SetLanguage(lang),
  openInExplorer: (id: string) => App.OpenInExplorer(id),
  openInTerminal: (id: string) => App.OpenInTerminal(id),
  /** Project list, its groups and the navigation mode ("tabs" | "list"). */
  projects: () => App.Projects(),
  setProjectNav: (nav: 'tabs' | 'list') => App.SetProjectNav(nav),
  saveProjects: (projects: { path: string; name: string; kind: string; group: string; order: number }[], groups: { id: string; name: string; order: number; collapsed: boolean }[]) =>
    App.SaveProjects(projects as any, groups as any),
  /** Points a (missing) project at another folder; returns the new list. */
  relocateProject: (oldPath: string, newPath: string) => App.RelocateProject(oldPath, newPath),
  revealProject: (path: string) => App.RevealProject(path),
  status: (id: string) => App.Status(id),
  stage: (id: string, paths: string[]) => App.Stage(id, paths),
  unstage: (id: string, paths: string[]) => App.Unstage(id, paths),
  discard: (id: string, changes: FileChange[]) => App.Discard(id, changes as any),
  /** Per-path identity (size/mtime/content hash) for the discard confirmation. */
  fingerprints: (id: string, paths: string[], token = '') => App.FingerprintsCancelable(id, paths, token) as Promise<Record<string, string>>,
  fingerprintsCancel: (token: string) => App.FingerprintsCancel(token),
  /**
   * Discard only if the repo instance (generation) is unchanged and no file changed since
   * `fingerprints` were taken (else stale_repo / changed_since_confirm; nothing discarded).
   */
  discardChecked: (id: string, generation: number, changes: FileChange[], fingerprints: Record<string, string>) =>
    App.DiscardChecked(id, generation, changes as any, fingerprints),
  /**
   * Hunk/line staging (Git): write `content` as the file's index content (stage or unstage
   * lines) unless the index no longer holds `expectedIndex` (content_changed; nothing written).
   */
  stageLines: (id: string, path: string, expectedIndex: string, content: string) => App.StageLines(id, path, expectedIndex, content),
  /** Discard lines (Git): write `content` as the working file unless it no longer holds `expectedWorking` (content_changed). */
  discardLines: (id: string, path: string, expectedWorking: string, content: string) => App.DiscardLines(id, path, expectedWorking, content),
  commit: (id: string, message: string, amend: boolean) => App.Commit(id, message, amend),
  headMessage: (id: string) => App.HeadMessage(id),
  /** `all`: every branch/tag/remote (Git graph); `search`/`searchKind`: filter (kind "message" | "author" | "hash" | "all"). */
  log: (id: string, skip: number, limit: number, q: { all?: boolean; search?: string; searchKind?: string } = {}) =>
    App.Log(id, { skip, limit, all: !!q.all, search: q.search ?? '', searchKind: q.searchKind ?? '' } as any),
  /** Git: hashes of the commits HEAD has and its upstream lacks (empty for SVN, no upstream, detached HEAD). */
  unpushedCommits: (id: string) => App.UnpushedCommits(id),
  /** Git, background: {remote, tracking} hashes of the upstream branch (ls-remote, no fetch); empty for SVN/no upstream/detached. Fails quietly when offline. */
  remoteHeads: (id: string) => App.RemoteHeads(id) as Promise<{ remote?: string; tracking?: string }>,
  commitFiles: (id: string, hash: string) => App.CommitFiles(id, hash),
  fileDiff: (id: string, req: { path: string; oldPath?: string; staged?: boolean; commit?: string; knownImageKey?: string }) =>
    App.FileDiff(id, { path: req.path, oldPath: req.oldPath ?? '', staged: !!req.staged, commit: req.commit ?? '', knownImageKey: req.knownImageKey ?? '' } as any),
  branches: (id: string) => App.Branches(id),
  // Branch & tag management (Git)
  createBranch: (id: string, name: string, start: string, checkout: boolean) => App.CreateBranch(id, name, start, checkout),
  checkoutBranch: (id: string, name: string) => App.CheckoutBranch(id, name),
  renameBranch: (id: string, oldName: string, newName: string) => App.RenameBranch(id, oldName, newName),
  deleteBranch: (id: string, name: string, force: boolean) => App.DeleteBranch(id, name, force),
  setUpstream: (id: string, branch: string, upstream: string) => App.SetUpstream(id, branch, upstream),
  createTag: (id: string, name: string, target: string, message: string) => App.CreateTag(id, name, target, message),
  deleteTag: (id: string, name: string) => App.DeleteTag(id, name),
  pushTag: (id: string, remote: string, name: string, del: boolean) => App.PushTag(id, remote, name, del),
  // Stash (Git). apply/drop name the entry by hash too: refused (stash_changed) when stash@{n} moved.
  stashList: (id: string) => App.StashList(id),
  stashSave: (id: string, message: string, includeUntracked: boolean, keepIndex: boolean) => App.StashSave(id, message, includeUntracked, keepIndex),
  stashApply: (id: string, ref: string, hash: string, pop: boolean) => App.StashApply(id, ref, hash, pop),
  stashDrop: (id: string, ref: string, hash: string) => App.StashDrop(id, ref, hash),
  stashFiles: (id: string, ref: string) => App.StashFiles(id, ref),
  // Merge / rebase / cherry-pick / revert / reset (Git). Stopping on conflicts resolves (not an
  // error): the next status reports `operation` and the conflicted files.
  merge: (id: string, ref: string, o: { noFF?: boolean; squash?: boolean } = {}) => App.Merge(id, ref, { noFF: !!o.noFF, squash: !!o.squash } as any),
  rebase: (id: string, onto: string) => App.Rebase(id, onto),
  /** Interactive rebase (caps.interactiveRebase): the commits base..HEAD (oldest first), then run an edited list. */
  rebaseTodo: (id: string, base: string) => App.RebaseTodo(id, base),
  interactiveRebase: (id: string, base: string, items: { hash: string; subject: string; action: string; message: string }[]) => App.InteractiveRebase(id, base, items as any),
  cherryPick: (id: string, hashes: string[]) => App.CherryPick(id, hashes),
  revert: (id: string, hashes: string[]) => App.Revert(id, hashes),
  reset: (id: string, target: string, mode: ResetMode) => App.Reset(id, target, mode),
  continueOp: (id: string) => App.ContinueOp(id),
  skipOp: (id: string) => App.SkipOp(id),
  abortOp: (id: string) => App.AbortOp(id),
  // Three-way merge editor (Git + SVN; caps.conflicts3).
  conflictSides: (id: string, path: string) => App.ConflictSides(id, path),
  /** Blame (caps.blame): path at rev, "" = the working copy. */
  blame: (id: string, path: string, rev = '') => App.Blame(id, path, rev),
  /** File history (caps.fileHistory): commits that changed path (renames followed); each has path/oldPath at that commit. */
  fileLog: (id: string, path: string, skip: number, limit: number) => App.FileLog(id, path, { skip, limit, all: false, search: '', searchKind: '' } as any),
  /** Write the merged text and mark the file resolved, unless the working file no longer holds `expectedWorking` (content_changed). */
  resolveConflict: (id: string, path: string, expectedWorking: string, content: string) => App.ResolveConflict(id, path, expectedWorking, content),
  /** Take one side's whole file (also binary; a side that deleted the file deletes it); `expectedHash` = sides.workingHash. */
  resolveConflictSide: (id: string, path: string, side: ConflictSide, expectedHash: string) => App.ResolveConflictSide(id, path, side, expectedHash),
  startFetch: (id: string) => App.StartFetch(id),
  startPull: (id: string, rebase: boolean) => App.StartPull(id, rebase),
  startPush: (id: string, forceWithLease: boolean) => App.StartPush(id, forceWithLease),
  /** SVN `svn update` to rev ("" = HEAD) as a background op (caps.updateToRev). */
  startUpdate: (id: string, rev: string) => App.StartUpdate(id, rev),
  // File operations of the file list's context menu (caps.fileOps; ignore: caps.ignore, Git .gitignore).
  addFiles: (id: string, paths: string[]) => App.AddFiles(id, paths),
  removeFiles: (id: string, paths: string[], keepLocal: boolean) => App.RemoveFiles(id, paths, keepLocal),
  /** Rename/move; the backend validates the target (empty, outside the repo, already exists, …). */
  moveFile: (id: string, from: string, to: string) => App.MoveFile(id, from, to),
  ignoreFiles: (id: string, paths: string[]) => App.IgnoreFiles(id, paths),
  // SVN phase 3: branch/tag copy, switch, merge, locks, changelists, properties (caps.svnBranch / svnMerge / locks / changelists / properties).
  svnLayout: (id: string) => App.SVNLayout(id),
  svnBranchTag: (id: string, src: string, dst: string, message: string) => App.SVNBranchTag(id, src, dst, message),
  startSwitch: (id: string, url: string, rev: string) => App.StartSwitch(id, url, rev),
  /** Dry run: what a merge would do (mode "range" with revs, or "auto"); changes nothing. */
  svnMergePreview: (id: string, src: string, mode: 'range' | 'auto', revs: string) => App.SVNMergePreview(id, src, mode, revs),
  startSvnMerge: (id: string, src: string, mode: 'range' | 'auto', revs: string) => App.StartSVNMerge(id, src, mode, revs),
  lockFiles: (id: string, paths: string[], message: string, steal: boolean) => App.LockFiles(id, paths, message, steal),
  unlockFiles: (id: string, paths: string[], force: boolean) => App.UnlockFiles(id, paths, force),
  changelistAdd: (id: string, name: string, paths: string[]) => App.ChangelistAdd(id, name, paths),
  changelistRemove: (id: string, paths: string[]) => App.ChangelistRemove(id, paths),
  properties: (id: string, path: string) => App.Properties(id, path) as Promise<{ values: Record<string, string>; readOnly: string[] }>,
  setProperty: (id: string, path: string, name: string, value: string) => App.SetProperty(id, path, name, value),
  deleteProperty: (id: string, path: string, name: string) => App.DeleteProperty(id, path, name),
  // Git extras (caps.submodules / worktrees / lfs / remotes). Submodule update and LFS pull are background ops.
  submodules: (id: string) => App.Submodules(id),
  /** Update (and with `init` clone) the given submodule paths; [] = all. Background op: progress/cancel/done like fetch. */
  startSubmoduleUpdate: (id: string, paths: string[], init: boolean) => App.StartSubmoduleUpdate(id, paths, init),
  worktrees: (id: string) => App.Worktrees(id),
  worktreeAdd: (id: string, path: string, branch: string, newBranch: boolean) => App.WorktreeAdd(id, path, branch, newBranch),
  /** `force` discards local changes of the worktree: only after an explicit confirmation naming it. */
  worktreeRemove: (id: string, path: string, force: boolean) => App.WorktreeRemove(id, path, force),
  /** `installed` is false when git-lfs is missing: the UI hides everything LFS then. */
  lfsInfo: (id: string) => App.LFSInfo(id),
  lfsTrack: (id: string, pattern: string, untrack: boolean) => App.LFSTrack(id, pattern, untrack),
  startLFSPull: (id: string) => App.StartLFSPull(id),
  /** URLs come back with credentials removed. */
  remotes: (id: string) => App.Remotes(id),
  remoteAdd: (id: string, name: string, url: string) => App.RemoteAdd(id, name, url),
  remoteRemove: (id: string, name: string) => App.RemoteRemove(id, name),
  remoteRename: (id: string, oldName: string, newName: string) => App.RemoteRename(id, oldName, newName),
  remoteSetURL: (id: string, name: string, url: string, push: boolean) => App.RemoteSetURL(id, name, url, push),
  cancelOp: (opId: string) => App.CancelOp(opId),
  // SVN repository browser and revision graph (caps.repoBrowser). `token` lets svnBrowseCancel stop the read ("" = not cancellable).
  svnList: (id: string, url: string, rev: string, token = '') => App.SVNList(id, url, rev, token),
  /** The file at url@rev as a diff with New = its content (binary / tooLarge / image fields as in a diff). */
  svnCat: (id: string, url: string, rev: string, token = '') => App.SVNCat(id, url, rev, token),
  svnRevisionGraph: (id: string, limit: number, token = '') => App.SVNRevisionGraph(id, limit, token),
  /** One repository revision (log entry + changed paths) for the path `url`; works outside the working copy's history. */
  svnRevisionInfo: (id: string, url: string, rev: string, token = '') => App.SVNRevisionInfo(id, url, rev, token),
  svnBrowseCancel: (token: string) => App.SVNBrowseCancel(token),
  // Project explorer (caps.explorer; last commits: caps.explorerLastCommits, Git, ≤ 500 paths, only paths in HEAD).
  explorerTree: (id: string) => App.ExplorerTree(id),
  /** Paths the next update/pull changes (SVN asks the server). `token` lets explorerRemoteCancel stop it ("" = not cancellable); `user` shows its commands in the console as user commands. */
  explorerRemote: (id: string, token = '', user = false) => App.ExplorerRemoteCancelable(id, token, user),
  explorerRemoteCancel: (token: string) => App.ExplorerRemoteCancel(token),
  explorerLastCommits: (id: string, paths: string[]) => App.ExplorerLastCommits(id, paths) as Promise<Record<string, Commit>>,
  /** Per-repo explorer preferences (a JSON object, "" = none); at most 8 KB. */
  explorerPrefs: (id: string) => App.ExplorerPrefs(id),
  setExplorerPrefs: (id: string, json: string) => App.SetExplorerPrefs(id, json),
  // Dock layouts (layouts.json): raw JSON strings; see lib/dock/layouts.ts.
  layoutsLoad: () => App.LayoutsLoad(),
  layoutSaveCurrent: (json: string) => App.LayoutSaveCurrent(json),
  layoutSaveAs: (name: string, json: string, overwrite: boolean) => App.LayoutSaveAs(name, json, overwrite),
  layoutDelete: (name: string) => App.LayoutDelete(name),
  layoutRename: (oldName: string, newName: string) => App.LayoutRename(oldName, newName),
  /** Show a file/folder of the repo in the file manager. */
  revealPath: (id: string, path: string) => App.RevealPath(id, path),
  /** Open a file of the repo with its default app (programs and scripts are refused: open_refused). */
  openPath: (id: string, path: string) => App.OpenPath(id, path),
  // SVN
  svnInfo: () => App.SVNInfo(),
  resolve: (id: string, paths: string[]) => App.Resolve(id, paths),
  cleanup: (id: string) => App.Cleanup(id),
  /** Credentials are passed straight to the backend; never store or log them here. */
  setCredentials: (id: string, generation: number, user: string, pass: string) => App.SetCredentials(id, generation, user, pass),
  /** viaStdin false: the repo's svn (< 1.10) gets the password on its command line. */
  credentialInfo: (id: string) => App.CredentialInfo(id),
  /** Synchronous checkout (may take long); the backend opens the repo when done. */
  checkout: (url: string, dir: string, user: string, pass: string) => App.Checkout(url, dir, user, pass),
  cancelCheckout: () => App.CancelCheckout(),
  /** Background clone: returns the op id ("" = a clone is already running); progress/done arrive as op events with repoId "". */
  startClone: (url: string, dir: string, recursive: boolean) => App.StartClone(url, dir, recursive),
  cancelClone: () => App.CancelClone(),
  /** `git init` in `dir` (created if missing) and open it. */
  initRepo: (dir: string) => App.InitRepo(dir),
  // GitHub (clone list). The token never reaches the UI: only account info and repositories.
  githubStatus: () => App.GitHubStatus(),
  /** Interactive: may open Git Credential Manager's sign-in window (minutes); cancel with githubCancelConnect. */
  githubConnect: () => App.GitHubConnect(),
  githubCancelConnect: () => App.GitHubCancelConnect(),
  /** Silent re-login with the helper's cached credential (no window). */
  githubReconnect: () => App.GitHubReconnect(),
  githubPATConnect: (token: string) => App.GitHubPATConnect(token),
  /** Forget the account in the app only; git's stored credential is left alone. */
  githubDisconnect: () => App.GitHubDisconnect(),
  githubRepos: (refresh: boolean) => App.GitHubRepos(refresh),
  setGitHubSSH: (ssh: boolean) => App.SetGitHubSSH(ssh),
  openURL: (url: string) => BrowserOpenURL(url),
  // Console: the app-wide ring of command lines (redacted by the backend).
  consoleHistory: () => App.ConsoleHistory(),
  consoleClear: () => App.ConsoleClear(),
}

export function onEvent<N extends EventName>(name: N, cb: (p: EventPayloads[N]) => void): () => void {
  return EventsOn(name, (p: EventPayloads[N]) => cb(p))
}

/** Error text from a rejected Wails call (Go errors arrive as strings). */
export function errText(e: unknown): string {
  if (typeof e === 'string') return e
  if (e instanceof Error) return e.message
  return String(e)
}
