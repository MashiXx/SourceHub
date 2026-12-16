// SVN phase 3 actions: branch/tag copy, switch, merge, locks, changelists and properties.
// Dialogs are requested through `svnDialog` (rendered by <SvnDialog/> and <PropsDialog/>, mounted once
// in App.svelte). Local changes (lock, changelist, properties) run under the repo's mutation
// reservation; switch and merge are background ops (progress, cancel) started with startOp.
import { api, errText, type Branch, type FileChange, type RepoInfo, type SVNLayout } from './api'
import type { ContextMenuItem } from './components/ContextMenu.svelte'
import { choose } from './dialogs.svelte'
import { t, tn, translateError } from './i18n/index.svelte'
import { isCurrent, refuseDuringOperation, runMutation, startOp, tabGeneration, ui } from './state.svelte'
import { toast } from './toast.svelte'
import { repoCaps } from './vcs-ui'

export type SvnDialogMode = 'branch' | 'tag' | 'switch' | 'merge' | 'lock' | 'changelist' | 'props'

export interface SvnDialogRequest {
  repoId: string
  mode: SvnDialogMode
  /** branch / tag: copy from this repository URL instead of the working copy's (the repository browser); rev is the revision of that URL ("" = newest). */
  source?: string
  rev?: string
  /** switch / merge: the URL to start with; props: the repo-relative path ("" = the working copy root). */
  target?: string
  /** lock / changelist: the files the dialog acts on. */
  paths?: string[]
}

/** Dialog request rendered by <SvnDialog/> / <PropsDialog/> (mounted once in App.svelte). */
export const svnDialog = $state<{ current: SvnDialogRequest | null }>({ current: null })

/** Where each SVN working copy sits in the repository (null: not loaded yet / not SVN). */
export const svnLayouts = $state<Record<string, SVNLayout | null>>({})

export function openSvnDialog(req: SvnDialogRequest) {
  svnDialog.current = req
}

/** Loads (and remembers) the layout; null when it can't be read. */
export async function loadLayout(id: string): Promise<SVNLayout | null> {
  try {
    const l = await api.svnLayout(id)
    svnLayouts[id] = l
    return l
  } catch {
    svnLayouts[id] = null
    return null
  }
}

/** URL of a sidebar branch/tag/trunk entry in the standard layout; '' when unknown. */
export function branchUrl(layout: SVNLayout | null | undefined, b: Branch): string {
  if (!layout?.standard) return ''
  if (b.name === 'trunk' && !b.tag) return layout.trunkUrl
  const base = b.tag ? layout.tagsUrl : layout.branchesUrl
  return `${base}/${b.name.split('/').map(encodeURIComponent).join('/')}`
}

async function run(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg?: string): Promise<boolean> {
  const id = repo.id
  const gen = tabGeneration(id)
  let ok = false
  try {
    await runMutation(id, 'fileops', async () => {
      await fn()
      ok = true
    })
  } catch (e) {
    if (isCurrent(id, gen)) toast('error', failTitle, translateError(errText(e)))
  }
  if (ok && okMsg && isCurrent(id, gen)) toast('success', okMsg)
  return ok
}

/** The status' lock entry of a path (null when it isn't locked). */
export function lockOf(repoId: string, path: string) {
  return ui.status[repoId]?.locks?.find((l) => l.path === path) ?? null
}

export async function lockFiles(repo: RepoInfo, paths: string[], message: string, steal: boolean): Promise<boolean> {
  return run(repo, () => api.lockFiles(repo.id, paths, message, steal), t('svn.lock.failed'), tn('svn.lock.done', paths.length))
}

/**
 * Releases locks. A lock held by someone else (or not by this working copy) can only be broken, which
 * needs an explicit confirmation naming the files and owners.
 */
export async function unlockFiles(repo: RepoInfo, paths: string[]): Promise<boolean> {
  const foreign = paths.map((p) => lockOf(repo.id, p)).filter((l) => l && !l.mine)
  let force = false
  if (foreign.length) {
    const choice = await choose(
      t('svn.unlock.forceTitle'),
      tn('svn.unlock.forceMessage', foreign.length),
      [
        { label: t('common.cancel'), value: 'cancel' },
        { label: t('svn.unlock.forceOk'), value: 'force', danger: true },
      ],
      { items: foreign.map((l) => `${l!.path} — ${l!.owner}`), warning: t('svn.unlock.forceWarning') },
    )
    if (choice !== 'force') return false
    force = true
  }
  return run(repo, () => api.unlockFiles(repo.id, paths, force), t('svn.unlock.failed'), tn('svn.unlock.done', paths.length))
}

/** Takes the lock from its owner after an explicit confirmation. */
export async function stealLocks(repo: RepoInfo, paths: string[]): Promise<boolean> {
  const owned = paths.map((p) => lockOf(repo.id, p)).filter((l) => l && !l.mine)
  const choice = await choose(
    t('svn.lock.stealTitle'),
    tn('svn.lock.stealMessage', owned.length || paths.length),
    [
      { label: t('common.cancel'), value: 'cancel' },
      { label: t('svn.lock.stealOk'), value: 'steal', danger: true },
    ],
    { items: owned.map((l) => `${l!.path} — ${l!.owner}`), warning: t('svn.lock.stealWarning') },
  )
  if (choice !== 'steal') return false
  return run(repo, () => api.lockFiles(repo.id, paths, '', true), t('svn.lock.failed'), tn('svn.lock.done', paths.length))
}

export function removeFromChangelist(repo: RepoInfo, paths: string[]): Promise<boolean> {
  return run(repo, () => api.changelistRemove(repo.id, paths), t('svn.changelist.failed'), tn('svn.changelist.removed', paths.length))
}

/** Switch to url; the op shows progress and its result (conflicts are postponed). */
export async function startSwitchTo(repo: RepoInfo, url: string, rev = ''): Promise<boolean> {
  if (refuseDuringOperation(repo.id)) return false
  return startOp(repo.id, 'switch', { url, rev })
}

/** Items of the sidebar menu of an SVN branch / tag / trunk entry. */
export function svnRefItems(repo: RepoInfo, b: Branch, layout: SVNLayout | null | undefined): ContextMenuItem[] {
  const caps = repoCaps(repo)
  const url = branchUrl(layout, b)
  const items: ContextMenuItem[] = []
  if (caps.svnBranch && url && !b.current) items.push({ label: t('svn.menu.switchTo', { name: b.name }), run: () => void startSwitchTo(repo, url) })
  if (caps.svnMerge && url && !b.current) items.push({ label: t('svn.menu.mergeFrom', { name: b.name }), run: () => openSvnDialog({ repoId: repo.id, mode: 'merge', target: url }) })
  return items
}

/**
 * Context-menu entries of the selected file rows: lock/unlock, changelists, properties. Only for
 * versioned files (an untracked file has nothing to lock or set).
 */
export function svnFileItems(repo: RepoInfo, fs: FileChange[]): ContextMenuItem[] {
  const caps = repoCaps(repo)
  const tracked = fs.filter((f) => f.kind !== 'untracked' && f.kind !== 'deleted' && f.kind !== 'conflicted')
  if (!tracked.length) return []
  const paths = tracked.map((f) => f.path)
  const items: ContextMenuItem[] = []
  if (caps.locks) {
    const locks = paths.map((p) => lockOf(repo.id, p))
    const anyFree = locks.some((l) => !l)
    const anyOthers = locks.some((l) => l && !l.mine)
    if (anyFree) items.push({ label: t('svn.menu.lock'), run: () => openSvnDialog({ repoId: repo.id, mode: 'lock', paths: paths.filter((_, i) => !locks[i]) }) })
    if (anyOthers) items.push({ label: t('svn.menu.steal'), run: () => void stealLocks(repo, paths.filter((_, i) => locks[i] && !locks[i]!.mine)) })
    if (locks.some(Boolean)) items.push({ label: t('svn.menu.unlock'), run: () => void unlockFiles(repo, paths.filter((_, i) => locks[i])) })
  }
  if (caps.changelists) {
    items.push({ label: t('svn.menu.changelist'), run: () => openSvnDialog({ repoId: repo.id, mode: 'changelist', paths }) })
    if (tracked.some((f) => f.changelist)) items.push({ label: t('svn.menu.changelistRemove'), run: () => void removeFromChangelist(repo, tracked.filter((f) => f.changelist).map((f) => f.path)) })
  }
  if (caps.properties && tracked.length === 1) items.push({ label: t('svn.menu.properties'), run: () => openSvnDialog({ repoId: repo.id, mode: 'props', target: tracked[0].path }) })
  return items
}
