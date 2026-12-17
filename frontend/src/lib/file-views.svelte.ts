// Per-file views: "File history" (commits of one file + its diff) and "Blame" (author per line).
// Both are views of the history panel, kept alive like the others; this module holds which file each
// shows, the view to return to, and the one-shot request to select a commit in History.
import type { FileChange, RepoInfo } from './api'
import { ui, type View } from './state.svelte'
import { repoCaps } from './vcs-ui'
import { lastHistoryMode } from './dock/keep.svelte'

export interface FileTarget {
  path: string
  /** Revision to blame at ("" = the working copy). */
  rev: string
}

/** Where a file list sits: the view hosting it, the revision its rows belong to, and whether Blame makes sense. */
export interface FileCtx {
  view: View
  /** Commit the rows are the files of ("" = working copy rows). Blame opens at this revision. */
  rev?: string
  /** false hides Blame (stash rows: a stash ref shifts, there is no stable revision to blame at). */
  blame?: boolean
}

export interface FocusedFile {
  owner: string
  path: string
  kind: string
  rev: string
  blame: boolean
}

export const fileViews = $state<{
  history: Record<string, FileTarget | undefined>
  blame: Record<string, FileTarget | undefined>
  /** View shown before the per-file view was opened (where "Back" returns to). */
  back: Record<string, View | undefined>
  /** Commit History should select next (set by the blame gutter; consumed by History). */
  jump: Record<string, string | undefined>
  /** File selected in a file list per view that hosts one, for the file.history / file.blame commands. */
  focus: Record<string, Partial<Record<View, FocusedFile>> | undefined>
}>({ history: {}, blame: {}, back: {}, jump: {}, focus: {} })

/**
 * One-shot request for Local Changes (consumed by it): select `path` (in the staged list when
 * `staged`), and with `discard` start its discard flow (revalidation + confirmation) for those
 * unstaged paths. Set by the project explorer (double-click, "Discard…").
 */
export const changesJump = $state<Record<string, { path: string; staged: boolean; discard?: string[] } | undefined>>({})

/** Shows Local Changes with the file selected (and optionally asks to discard `discard`). */
export function showInChanges(repoId: string, path: string, staged: boolean, discard?: string[]) {
  changesJump[repoId] = { path, staged, discard }
  ui.view[repoId] = 'changes'
}

const isFileView = (v: View | undefined) => v === 'fileHistory' || v === 'blame'

function remember(repoId: string) {
  const cur = ui.view[repoId] ?? 'changes'
  if (!isFileView(cur)) fileViews.back[repoId] = cur
}

/** Blame needs the file's text: not for a deleted or untracked file. */
export const canBlameKind = (kind: string) => kind !== 'deleted' && kind !== 'untracked'

export function canFileViews(repo: RepoInfo | undefined | null) {
  const c = repoCaps(repo)
  return { history: c.fileHistory, blame: c.blame }
}

export function openFileHistory(repo: RepoInfo, path: string) {
  if (!path || !repoCaps(repo).fileHistory) return
  remember(repo.id)
  fileViews.history[repo.id] = { path, rev: '' }
  ui.view[repo.id] = 'fileHistory'
}

export function openBlame(repo: RepoInfo, path: string, rev = '') {
  if (!path || !repoCaps(repo).blame) return
  remember(repo.id)
  fileViews.blame[repo.id] = { path, rev }
  ui.view[repo.id] = 'blame'
}

/** Leave a per-file view for the view it was opened from. */
export function closeFileView(repoId: string) {
  if (!isFileView(ui.view[repoId])) return
  const b = fileViews.back[repoId]
  // The history panel stays on screen next to the diff: closing the file view returns it to the commit list.
  lastHistoryMode[repoId] = 'history'
  ui.view[repoId] = b && !isFileView(b) ? b : 'changes'
}

/** Show History with `hash` selected. */
export function jumpToCommit(repoId: string, hash: string) {
  fileViews.jump[repoId] = hash
  ui.view[repoId] = 'history'
}

/** Context-menu entries for the file(s) of a file row (only for exactly one file). */
export function fileViewMenu(repo: RepoInfo, fs: FileChange[], labels: { history: string; blame: string }, ctx: FileCtx = { view: 'changes' }) {
  if (fs.length !== 1) return []
  const f = fs[0]
  const caps = repoCaps(repo)
  const items: { label: string; run: () => void }[] = []
  if (caps.fileHistory) items.push({ label: labels.history, run: () => openFileHistory(repo, f.path) })
  if (caps.blame && ctx.blame !== false && canBlameKind(f.kind)) items.push({ label: labels.blame, run: () => openBlame(repo, f.path, ctx.rev ?? '') })
  return items
}

/** The selected file of the list in the view being shown (commands act on it, not on another view's list). */
export function activeFocus(repoId: string): FocusedFile | undefined {
  return fileViews.focus[repoId]?.[ui.view[repoId] ?? 'changes']
}

export function setFocus(repoId: string, view: View, f: FocusedFile | null, owner: string) {
  // Assign as a statement, then read back: `const m = (proxy[k] ??= {})` would keep the raw object,
  // not the $state proxy (Svelte's assignment_value_stale warning).
  fileViews.focus[repoId] ??= {}
  const m = fileViews.focus[repoId]!
  if (f) m[view] = f
  else if (m[view]?.owner === owner) delete m[view]
}

export function forgetFileViews(repoId: string) {
  delete fileViews.history[repoId]
  delete fileViews.blame[repoId]
  delete fileViews.back[repoId]
  delete fileViews.jump[repoId]
  delete fileViews.focus[repoId]
  delete changesJump[repoId]
}
