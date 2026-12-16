// Git extras of the sidebar: submodules, worktrees, remotes and Git LFS. Lists are loaded with the
// refs (sidebar effect) and kept per repo; every mutation runs under the repo's reservation
// (runMutation) and a dialog request goes through `extrasDialog` (rendered by <GitExtrasDialog/>).
// Submodule update and LFS pull are background ops (startOp: progress, cancel, done toast).
import { api, errText, type LFSInfo, type Remote, type RepoInfo, type Submodule, type Worktree } from './api'
import type { ContextMenuItem } from './components/ContextMenu.svelte'
import { choose, confirm } from './dialogs.svelte'
import { t, translateError } from './i18n/index.svelte'
import { isCurrent, openPath, refuseDuringOperation, repoOperation, runMutation, startOp, tabGeneration, ui } from './state.svelte'
import { toast } from './toast.svelte'
import { platform, type OS } from './platform'
import { repoCaps } from './vcs-ui'

export type ExtrasDialogMode = 'remoteAdd' | 'remoteEdit' | 'remoteRename' | 'worktreeAdd' | 'lfsTrack'
export interface ExtrasDialogRequest {
  repoId: string
  mode: ExtrasDialogMode
  /** remoteEdit / remoteRename: the remote's name. */
  target?: string
}

export const extras = $state<{
  submodules: Record<string, Submodule[]>
  worktrees: Record<string, Worktree[]>
  remotes: Record<string, Remote[]>
  /** null: git-lfs missing / not loaded (the UI shows nothing about LFS). */
  lfs: Record<string, LFSInfo | null>
  /** Which lists were loaded at least once (the sidebar shows no empty-state before). */
  loaded: Record<string, boolean>
  dialog: ExtrasDialogRequest | null
}>({ submodules: {}, worktrees: {}, remotes: {}, lfs: {}, loaded: {}, dialog: null })

export function openExtrasDialog(req: ExtrasDialogRequest) {
  extras.dialog = req
}

const seqs = new Map<string, number>()

/** Loads all four lists; a list that fails keeps its previous value (these sections are optional). */
export async function reloadExtras(repo: RepoInfo): Promise<void> {
  const id = repo.id
  const caps = repoCaps(repo)
  const my = (seqs.get(id) ?? 0) + 1
  seqs.set(id, my)
  const gen = tabGeneration(id)
  const ok = () => seqs.get(id) === my && isCurrent(id, gen)
  // Statement assignments (not `ok() && (x[id] = v)`): an assignment used as a value on a $state
  // proxy triggers Svelte's assignment_value_stale warning.
  const jobs: Promise<unknown>[] = []
  if (caps.submodules) jobs.push(api.submodules(id).then((l) => { if (ok()) extras.submodules[id] = l ?? [] }).catch(() => {}))
  if (caps.worktrees) jobs.push(api.worktrees(id).then((l) => { if (ok()) extras.worktrees[id] = l ?? [] }).catch(() => {}))
  if (caps.remotes) jobs.push(api.remotes(id).then((l) => { if (ok()) extras.remotes[id] = l ?? [] }).catch(() => {}))
  if (caps.lfs) jobs.push(
      api
        .lfsInfo(id)
        .then((i) => { if (ok()) extras.lfs[id] = i?.installed ? i : null })
        .catch(() => { if (ok()) extras.lfs[id] = null }),
    )
  await Promise.all(jobs)
  if (ok()) extras.loaded[id] = true
}

export function forgetExtras(repoId: string) {
  delete extras.submodules[repoId]
  delete extras.worktrees[repoId]
  delete extras.remotes[repoId]
  delete extras.lfs[repoId]
  delete extras.loaded[repoId]
  seqs.delete(repoId)
}

// ---------------------------------------------------------------- paths

/**
 * Slash-normalised form of a path for comparing folders. Case is folded only on Windows (always
 * case-insensitive there); on other systems the volume may be case-sensitive, so two folders that
 * differ only in case stay distinct (the backend decides identity with the same rule, fsx.PathKey).
 */
export function normPath(p: string, os: OS = platform.os): string {
  const s = p.replace(/\\/g, '/').replace(/\/+$/, '')
  return os === 'windows' ? s.toLowerCase() : s
}

export function baseName(p: string): string {
  const s = p.replace(/\\/g, '/').replace(/\/+$/, '')
  return s.slice(s.lastIndexOf('/') + 1) || s
}

/** The tab (if any) that shows the folder `path`. */
export function tabAtPath(path: string): RepoInfo | undefined {
  const n = normPath(path)
  return ui.tabs.find((tab) => normPath(tab.root) === n)
}

/** Worktree the repo itself is open in. */
export function isOwnWorktree(repo: RepoInfo, w: Worktree): boolean {
  return normPath(w.path) === normPath(repo.root)
}

export const SUBMODULE_STATES = ['ok', 'uninitialized', 'modified', 'conflict'] as const

// ---------------------------------------------------------------- shared runner

async function run(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg?: string, kind: 'refs' | 'fileops' = 'refs'): Promise<boolean> {
  const id = repo.id
  const gen = tabGeneration(id)
  let ok = false
  try {
    await runMutation(id, kind, async () => {
      await fn()
      ok = true
    })
  } catch (e) {
    if (isCurrent(id, gen)) toast('error', failTitle, translateError(errText(e)))
  }
  if (ok && okMsg && isCurrent(id, gen)) toast('success', okMsg)
  return ok
}

// ---------------------------------------------------------------- submodules

/** Opens an initialised submodule as a new tab (an uninitialised folder is empty: refused). */
export async function openSubmodule(s: Submodule): Promise<void> {
  if (s.state === 'uninitialized') {
    toast('info', t('gx.sub.notInitialized', { path: s.path }))
    return
  }
  await openPath(s.absPath)
}

/** Update submodules (none = all). `init` also registers and clones uninitialised ones. */
export async function updateSubmodules(repo: RepoInfo, paths: string[], init: boolean): Promise<boolean> {
  if (refuseDuringOperation(repo.id)) return false
  return startOp(repo.id, 'submodule', { paths, init })
}

/** Same gating as the commands: no running local mutation (and, for `op`, no running long op / stopped merge). */
const mutationBusy = (id: string) => !!ui.mutation[id]
const opBlocked = (id: string) => mutationBusy(id) || !!ui.ops[id] || !!repoOperation(id)

export function submoduleMenuItems(repo: RepoInfo, s: Submodule): ContextMenuItem[] {
  const uninit = s.state === 'uninitialized'
  return [
    { label: t('gx.sub.open'), run: () => void openSubmodule(s), disabled: uninit },
    uninit
      ? { label: t('gx.sub.init'), run: () => void updateSubmodules(repo, [s.path], true), separator: true, disabled: opBlocked(repo.id) }
      : { label: t('gx.sub.update'), run: () => void updateSubmodules(repo, [s.path], false), separator: true, disabled: opBlocked(repo.id) },
  ]
}

// ---------------------------------------------------------------- worktrees

export async function openWorktree(w: Worktree): Promise<void> {
  await openPath(w.path)
}

/**
 * Removes a linked worktree. The main worktree, the one this tab is open in and one open in another
 * tab are refused (close that tab first: its watcher and unsaved state would otherwise vanish
 * silently). A worktree with changes can only be removed by a second, explicit "force" confirmation.
 */
export async function removeWorktree(repo: RepoInfo, w: Worktree): Promise<boolean> {
  if (w.main || isOwnWorktree(repo, w)) {
    toast('error', t('gx.wt.removeFailed', { path: w.path }), translateError(JSON.stringify({ code: w.main ? 'worktree_main' : 'worktree_current', params: { path: w.path } })))
    return false
  }
  if (tabAtPath(w.path)) {
    toast('error', t('gx.wt.removeFailed', { path: w.path }), translateError(JSON.stringify({ code: 'worktree_open', params: { path: w.path } })))
    return false
  }
  const ok = await confirm({
    title: t('gx.wt.removeTitle'),
    message: t('gx.wt.removeMessage', { path: w.path }),
    okLabel: t('gx.wt.remove').replace('…', ''),
    danger: true,
  })
  if (!ok) return false
  const id = repo.id
  const gen = tabGeneration(id)
  let done = false
  try {
    await runMutation(id, 'refs', async () => {
      await api.worktreeRemove(id, w.path, false)
      done = true
    })
  } catch (e) {
    const msg = errText(e)
    if (!isCurrent(id, gen)) return false
    if (msg.includes('worktree_dirty')) return forceRemoveWorktree(repo, w)
    toast('error', t('gx.wt.removeFailed', { path: w.path }), translateError(msg))
    return false
  }
  if (done && isCurrent(id, gen)) toast('success', t('gx.wt.removed', { path: w.path }))
  return done
}

/** The worktree has local changes: removing it discards them, so ask once more, naming the path. */
async function forceRemoveWorktree(repo: RepoInfo, w: Worktree): Promise<boolean> {
  const choice = await choose(
    t('gx.wt.forceTitle'),
    t('gx.wt.forceMessage', { path: w.path }),
    [
      { label: t('common.cancel'), value: 'cancel' },
      { label: t('gx.wt.forceOk'), value: 'force', danger: true },
    ],
    { warning: t('gx.wt.forceWarning') },
  )
  if (choice !== 'force') return false
  return run(repo, () => api.worktreeRemove(repo.id, w.path, true), t('gx.wt.removeFailed', { path: w.path }), t('gx.wt.removed', { path: w.path }))
}

export function worktreeMenuItems(repo: RepoInfo, w: Worktree): ContextMenuItem[] {
  const own = isOwnWorktree(repo, w)
  const items: ContextMenuItem[] = [{ label: t('gx.wt.open'), run: () => void openWorktree(w), disabled: own }]
  if (!w.main) items.push({ label: t('gx.wt.remove'), run: () => void removeWorktree(repo, w), danger: true, disabled: own || mutationBusy(repo.id), separator: true })
  return items
}

export function addWorktree(repo: RepoInfo, path: string, branch: string, newBranch: boolean) {
  return api.worktreeAdd(repo.id, path, branch, newBranch)
}

// ---------------------------------------------------------------- remotes

/** Tooltip of a remote: the fetch URL, and the push URL separately when it differs. */
export function remoteTitle(r: Remote): string {
  return r.pushUrl && r.pushUrl !== r.fetchUrl ? `${r.name}\n${t('gx.remote.fetchUrl')}: ${r.fetchUrl}\n${t('gx.remote.pushUrl')}: ${r.pushUrl}` : `${r.name}\n${r.fetchUrl}`
}

export function remoteByName(repoId: string, name: string): Remote | undefined {
  return extras.remotes[repoId]?.find((r) => r.name === name)
}

export async function removeRemote(repo: RepoInfo, name: string): Promise<boolean> {
  const r = remoteByName(repo.id, name)
  const urls = r ? (r.pushUrl && r.pushUrl !== r.fetchUrl ? [`${t('gx.remote.fetchUrl')}: ${r.fetchUrl}`, `${t('gx.remote.pushUrl')}: ${r.pushUrl}`] : [r.fetchUrl]) : []
  const ok = await confirm({
    title: t('gx.remote.removeTitle'),
    message: t('gx.remote.removeMessage', { name }),
    okLabel: t('gx.remote.remove').replace('…', ''),
    danger: true,
    items: urls,
    warning: t('gx.remote.removeWarning'),
  })
  if (!ok) return false
  return run(repo, () => api.remoteRemove(repo.id, name), t('gx.remote.removeFailed', { name }), t('gx.remote.removed', { name }))
}

export function remoteMenuItems(repo: RepoInfo, name: string): ContextMenuItem[] {
  return [
    { label: t('gx.remote.edit'), run: () => openExtrasDialog({ repoId: repo.id, mode: 'remoteEdit', target: name }), disabled: mutationBusy(repo.id) },
    { label: t('gx.remote.rename'), run: () => openExtrasDialog({ repoId: repo.id, mode: 'remoteRename', target: name }), disabled: mutationBusy(repo.id) },
    { label: t('gx.remote.remove'), run: () => void removeRemote(repo, name), danger: true, separator: true, disabled: mutationBusy(repo.id) },
  ]
}

export function saveRemoteAdd(repo: RepoInfo, name: string, url: string) {
  return api.remoteAdd(repo.id, name, url)
}
export function saveRemoteRename(repo: RepoInfo, oldName: string, newName: string) {
  return api.remoteRename(repo.id, oldName, newName)
}
export function saveRemoteUrl(repo: RepoInfo, name: string, url: string, push: boolean) {
  return api.remoteSetURL(repo.id, name, url, push)
}

// ---------------------------------------------------------------- LFS

export function lfsPull(repo: RepoInfo): Promise<boolean> {
  if (refuseDuringOperation(repo.id)) return Promise.resolve(false)
  return startOp(repo.id, 'lfs')
}

export function lfsUntrack(repo: RepoInfo, pattern: string): Promise<boolean> {
  return run(repo, async () => {
    await api.lfsTrack(repo.id, pattern, true)
    await reloadExtras(repo)
  }, t('gx.lfs.untrackFailed', { pattern }), t('gx.lfs.untracked', { pattern }), 'fileops')
}

/** LFS track/untrack changes only .gitattributes (no refs event), so reload the LFS list ourselves. */
export async function saveLfsTrack(repo: RepoInfo, pattern: string) {
  await api.lfsTrack(repo.id, pattern, false)
  await reloadExtras(repo)
}

export function lfsMenuItems(repo: RepoInfo, pattern: string): ContextMenuItem[] {
  return [{ label: t('gx.lfs.untrack'), run: () => void lfsUntrack(repo, pattern), disabled: mutationBusy(repo.id) }]
}

/** Whether the LFS commands make sense for the repo (git-lfs installed). */
export function lfsAvailable(repoId: string): boolean {
  return !!extras.lfs[repoId]
}
