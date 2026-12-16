// Stash list per repo, the selected stash and the stash actions (sidebar context menu,
// toolbar/menu commands, stash view). Mutations run under the repo's reservation (kind
// 'stash') and name the stash by hash too, so a list that went stale (stash@{1} became
// stash@{0}) can never act on a different stash: the backend refuses with stash_changed.
import { api, errText, type RepoInfo, type Stash } from './api'
import { confirm } from './dialogs.svelte'
import { errorCode, t, translateError } from './i18n/index.svelte'
import { refuseDuringOperation, runMutation, ui } from './state.svelte'
import { toast } from './toast.svelte'

export const stashState = $state<{
  list: Record<string, Stash[]>
  /** Selected stash (hash) per repo. */
  selected: Record<string, string | null>
  dialog: { repoId: string } | null
}>({ list: {}, selected: {}, dialog: null })

export function openStashDialog(repoId: string) {
  if (refuseDuringOperation(repoId)) return
  stashState.dialog = { repoId }
}

/** Display name of a stash: its message, else its ref. */
export function stashTitle(s: Stash): string {
  return s.message.trim() || s.ref
}

/** The list the UI acted on was stale (stash_changed): the backend emits no event on failure, so reload it. */
function reloadIfStale(repoId: string, msg: string) {
  if (errorCode(msg) === 'stash_changed') ui.refsVersion[repoId] = (ui.refsVersion[repoId] ?? 0) + 1
}

export function selectedStash(repoId: string): Stash | null {
  const h = stashState.selected[repoId]
  return (h && stashState.list[repoId]?.find((s) => s.hash === h)) || null
}

/** Show a stash's files and diff in the main area. */
export function showStash(repoId: string, s: Stash) {
  stashState.selected[repoId] = s.hash
  ui.view[repoId] = 'stash'
}

/** The stash was popped or dropped: leave its detail view. */
function leave(repoId: string, s: Stash) {
  if (stashState.selected[repoId] !== s.hash) return
  stashState.selected[repoId] = null
  if (ui.view[repoId] === 'stash') ui.view[repoId] = 'changes'
}

export function forgetStashes(repoId: string) {
  delete stashState.list[repoId]
  delete stashState.selected[repoId]
}

async function mutate(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg?: string): Promise<boolean> {
  let ok = false
  try {
    const ran = await runMutation(repo.id, 'stash', async () => {
      await fn()
      ok = true
    })
    if (ran && ok && okMsg) toast('success', okMsg)
  } catch (e) {
    const msg = errText(e)
    reloadIfStale(repo.id, msg)
    toast('error', failTitle, translateError(msg))
  }
  return ok
}

export function saveStash(repo: RepoInfo, message: string, untracked: boolean, keepIndex: boolean) {
  return api.stashSave(repo.id, message, untracked, keepIndex)
}

export async function applyStash(repo: RepoInfo, s: Stash, pop: boolean): Promise<boolean> {
  const name = stashTitle(s)
  if (refuseDuringOperation(repo.id)) return false
  try {
    let ok = false
    const ran = await runMutation(repo.id, 'stash', async () => {
      await api.stashApply(repo.id, s.ref, s.hash, pop)
      ok = true
    })
    if (ran && ok) {
      toast('success', t(pop ? 'stash.popped' : 'stash.applied', { name }))
      if (pop) leave(repo.id, s)
    }
    return ok
  } catch (e) {
    const msg = errText(e)
    reloadIfStale(repo.id, msg)
    if (errorCode(msg) === 'stash_conflict') toast('error', t('stash.err.apply', { name }), t('stash.conflictKept', { name }))
    else toast('error', t('stash.err.apply', { name }), translateError(msg))
    return false
  }
}

export async function dropStash(repo: RepoInfo, s: Stash): Promise<boolean> {
  const name = stashTitle(s)
  const ok = await confirm({
    title: t('stash.dropTitle'),
    message: t('stash.dropMessage', { name }),
    okLabel: t('stash.drop').replace('…', ''),
    danger: true,
  })
  if (!ok) return false
  const done = await mutate(repo, () => api.stashDrop(repo.id, s.ref, s.hash), t('stash.err.drop', { name }), t('stash.dropped', { name }))
  if (done) leave(repo.id, s)
  return done
}

export interface StashMenuItem {
  label: string
  run: () => void
  danger?: boolean
  separator?: boolean
}

export function stashMenuItems(repo: RepoInfo, s: Stash): StashMenuItem[] {
  return [
    { label: t('stash.apply'), run: () => void applyStash(repo, s, false) },
    { label: t('stash.pop'), run: () => void applyStash(repo, s, true) },
    { label: t('stash.drop'), run: () => void dropStash(repo, s), danger: true, separator: true },
  ]
}
