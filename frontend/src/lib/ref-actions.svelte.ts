// Branch / tag actions of the sidebar context menus, the toolbar and the command registry.
// Each runs under the repo's mutation reservation (so it can't overlap stage/commit/...),
// reports failures as toasts and leaves the refresh to the backend's repo:changed event.
import { api, errText, type Branch, type RepoInfo } from './api'
import { confirm } from './dialogs.svelte'
import { errorCode, t, translateError } from './i18n/index.svelte'
import { localNameOf } from './ref-names'
import { refuseDuringOperation, repoOperation, runMutation } from './state.svelte'
import { currentBranchLabel, openMerge, rebaseOnto } from './history-edit.svelte'
import { toast } from './toast.svelte'
import { repoCaps } from './vcs-ui'

export type RefDialogMode = 'branch' | 'tag' | 'rename' | 'upstream'
export interface RefDialogRequest {
  repoId: string
  mode: RefDialogMode
  /** Start point (branch/tag) or the branch being renamed / given an upstream. */
  target: string
  /** For 'upstream': remote-tracking names to suggest. */
  suggestions?: string[]
}

/** Dialog request rendered by <BranchDialog/> (mounted once in App.svelte). */
export const refDialog = $state<{ current: RefDialogRequest | null }>({ current: null })

export function openRefDialog(req: RefDialogRequest) {
  refDialog.current = req
}

async function run(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg?: string): Promise<boolean> {
  let ok = false
  try {
    const ran = await runMutation(repo.id, 'refs', async () => {
      await fn()
      ok = true
    })
    if (ran && ok && okMsg) toast('success', okMsg)
  } catch (e) {
    toast('error', failTitle, translateError(errText(e)))
  }
  return ok
}

/** Checks out `name`; 'dirty' when local changes block it and stash can help (nothing is toasted then). */
async function tryCheckout(repo: RepoInfo, name: string): Promise<'ok' | 'dirty' | 'failed'> {
  let ok = false
  try {
    await runMutation(repo.id, 'refs', async () => {
      await api.checkoutBranch(repo.id, name)
      ok = true
    })
  } catch (e) {
    if (errorCode(errText(e)) === 'checkout_would_overwrite' && repoCaps(repo).stash) return 'dirty'
    toast('error', t('refs.err.checkout', { name }), translateError(errText(e)))
  }
  return ok ? 'ok' : 'failed'
}

export async function checkoutBranch(repo: RepoInfo, b: Branch): Promise<boolean> {
  if (b.tag || b.current) return false
  if (refuseDuringOperation(repo.id)) return false
  const r = await tryCheckout(repo, b.name)
  if (r !== 'dirty') return r === 'ok'
  // SmartGit-style: offer to put the changes aside, switch, and bring them back.
  const go = await confirm({
    title: t('refs.autoStash.title'),
    message: t('refs.autoStash.message', { name: b.name }),
    okLabel: t('refs.autoStash.ok'),
  })
  return go ? autoStashCheckout(repo, b.name) : false
}

/**
 * Stash (with untracked files), check out, pop — one reservation, so nothing runs in between. A
 * failed checkout puts the changes back; a pop that conflicts keeps the stash and says so.
 */
async function autoStashCheckout(repo: RepoInfo, name: string): Promise<boolean> {
  let switched = false
  let kept = ''
  try {
    await runMutation(repo.id, 'refs', async () => {
      await api.stashSave(repo.id, `SourceHub: auto-stash before switching to ${name}`, true, false)
      const top = (await api.stashList(repo.id))[0]
      try {
        await api.checkoutBranch(repo.id, name)
      } catch (e) {
        if (top) await api.stashApply(repo.id, top.ref, top.hash, true).catch(() => {})
        throw e
      }
      switched = true
      if (!top) return
      try {
        await api.stashApply(repo.id, top.ref, top.hash, true)
      } catch (e) {
        kept = translateError(errText(e))
      }
    })
  } catch (e) {
    toast('error', t('refs.err.checkout', { name }), translateError(errText(e)))
    return false
  }
  if (!switched) return false
  if (kept) toast('info', t('refs.autoStash.kept', { name }), kept, 12000)
  else toast('success', t('refs.autoStash.done', { name }))
  return true
}

export async function deleteBranch(repo: RepoInfo, b: Branch): Promise<void> {
  const ok = await confirm({
    title: t('refs.deleteBranchTitle'),
    message: t('refs.deleteBranchMessage', { name: b.name }),
    okLabel: t('refs.delete'),
    danger: true,
  })
  if (!ok) return
  try {
    await runMutation(repo.id, 'refs', () => api.deleteBranch(repo.id, b.name, false))
  } catch (e) {
    if (errorCode(errText(e)) !== 'branch_not_merged') {
      toast('error', t('refs.err.delete', { name: b.name }), translateError(errText(e)))
      return
    }
    const force = await confirm({
      title: t('refs.forceDeleteTitle'),
      message: t('refs.forceDeleteMessage', { name: b.name }),
      okLabel: t('refs.forceDelete'),
      danger: true,
    })
    if (force) await run(repo, () => api.deleteBranch(repo.id, b.name, true), t('refs.err.delete', { name: b.name }))
  }
}

export async function deleteTag(repo: RepoInfo, b: Branch): Promise<void> {
  const ok = await confirm({
    title: t('refs.deleteTagTitle'),
    message: t('refs.deleteTagMessage', { name: b.name }),
    okLabel: t('refs.delete'),
    danger: true,
  })
  if (ok) await run(repo, () => api.deleteTag(repo.id, b.name), t('refs.err.deleteTag', { name: b.name }))
}

export async function pushTag(repo: RepoInfo, b: Branch, del: boolean): Promise<void> {
  if (del) {
    const ok = await confirm({
      title: t('refs.deleteRemoteTagTitle'),
      message: t('refs.deleteRemoteTagMessage', { name: b.name }),
      okLabel: t('refs.delete'),
      danger: true,
    })
    if (!ok) return
  }
  await run(
    repo,
    () => api.pushTag(repo.id, '', b.name, del),
    t(del ? 'refs.err.deleteRemoteTag' : 'refs.err.pushTag', { name: b.name }),
    t(del ? 'refs.deletedRemoteTag' : 'refs.pushedTag', { name: b.name }),
  )
}

export interface RefMenuItem {
  label: string
  run: () => void
  danger?: boolean
  disabled?: boolean
  separator?: boolean
}

/** Context-menu entries for a sidebar ref (local branch, remote-tracking branch or tag). */
export function refMenuItems(repo: RepoInfo, b: Branch, all: Branch[]): RefMenuItem[] {
  const allRemote = all.filter((x) => x.remote).map((x) => x.name)
  const caps = repoCaps(repo)
  if (b.tag) {
    if (!caps.tags) return []
    return [
      { label: t('refs.newBranchHere'), run: () => openRefDialog({ repoId: repo.id, mode: 'branch', target: b.name }) },
      { label: t('refs.pushTag'), run: () => void pushTag(repo, b, false) },
      { label: t('refs.deleteRemoteTag'), run: () => void pushTag(repo, b, true), danger: true, separator: true },
      { label: t('refs.deleteTag'), run: () => void deleteTag(repo, b), danger: true },
    ]
  }
  if (!caps.branchOps) return []
  /** Merge into / rebase the current branch onto this one (Git; refused while an operation is stopped). */
  const historyItems = (): RefMenuItem[] => {
    if (!caps.historyEdit || b.current) return []
    const blocked = !!repoOperation(repo.id)
    const current = currentBranchLabel(repo.id)
    return [
      { label: t('op.menu.mergeInto', { name: b.name, current }), run: () => openMerge(repo, b.name), disabled: blocked, separator: true },
      { label: t('op.menu.rebaseOnto', { name: b.name, current }), run: () => void rebaseOnto(repo, b.name), disabled: blocked },
    ]
  }
  if (b.remote) {
    return [
      {
        // A local namesake exists (common after a fetch): the backend switches to it as is.
        label: all.some((x) => !x.remote && !x.tag && x.name === localNameOf(b.name))
          ? t('refs.checkoutLocal', { name: localNameOf(b.name) })
          : t('refs.checkoutRemote', { name: localNameOf(b.name) }),
        run: () => void checkoutBranch(repo, b),
        disabled: !!repoOperation(repo.id),
      },
      { label: t('refs.newBranchHere'), run: () => openRefDialog({ repoId: repo.id, mode: 'branch', target: b.name }) },
      ...historyItems(),
    ]
  }
  return [
    { label: t('refs.checkout'), run: () => void checkoutBranch(repo, b), disabled: b.current || !!repoOperation(repo.id) },
    { label: t('refs.newBranchHere'), run: () => openRefDialog({ repoId: repo.id, mode: 'branch', target: b.name }) },
    ...historyItems(),
    { label: t('refs.rename'), run: () => openRefDialog({ repoId: repo.id, mode: 'rename', target: b.name }), separator: true },
    { label: t('refs.setUpstream'), run: () => openRefDialog({ repoId: repo.id, mode: 'upstream', target: b.name, suggestions: allRemote }) },
    { label: t('refs.deleteBranch'), run: () => void deleteBranch(repo, b), danger: true, disabled: b.current, separator: true },
  ]
}
