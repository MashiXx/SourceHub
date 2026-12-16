// Merge / rebase / cherry-pick / revert / reset and the Continue / Skip / Abort of a stopped
// operation (Git). Every action runs under the repo's mutation reservation (kind 'history'),
// is refused while another operation is stopped, reports failures as toasts and, when git
// stopped on conflicts, says so (the banner then drives the rest).
import { copyText } from './clipboard'
import { api, errText, type Commit, type RepoInfo, type ResetMode } from './api'
import { confirm } from './dialogs.svelte'
import { errorCode, errorParams, t, tn, translateError } from './i18n/index.svelte'
import { conflictCount, operationOf, type OperationKind } from './operation'
import { refuseDuringOperation, repoOperation, runMutation, ui } from './state.svelte'
import { toast } from './toast.svelte'
import { repoCaps } from './vcs-ui'
import { openRefDialog } from './ref-actions.svelte'
import { openUpdateDialog } from './file-ops.svelte'
import type { ContextMenuItem } from './components/ContextMenu.svelte'

export type HistoryDialogRequest =
  | { repoId: string; mode: 'merge'; ref: string }
  | { repoId: string; mode: 'reset'; hash: string; shortHash: string; subject: string }

/** Dialog request rendered by <HistoryDialog/> (mounted once in App.svelte). */
export const historyDialog = $state<{ current: HistoryDialogRequest | null }>({ current: null })

/** The commit selected in each repo's History view (target of the "Interactive rebase" command). */
export const historySelection = $state<Record<string, Commit | null>>({})

/** Interactive-rebase dialog request: the commits after `base` as the backend listed them. */
export interface RebaseDialogRequest {
  repoId: string
  base: string
  baseShort: string
  items: { hash: string; subject: string; action: string; message: string }[]
}
export const rebaseDialog = $state<{ current: RebaseDialogRequest | null }>({ current: null })

/** Localised operation name ("merge", "rebase", …). */
export function opLabel(op: OperationKind): string {
  return t(`op.name.${op}`)
}

/** The current branch name, or "HEAD (detached)". */
export function currentBranchLabel(repoId: string): string {
  const s = ui.status[repoId]
  return s && !s.detached && s.branch ? s.branch : t('op.detachedHead')
}

/** History editing is possible: Git, nothing stopped (else a notice), no remote op running. */
function ready(repo: RepoInfo): boolean {
  if (!repoCaps(repo).historyEdit) return false
  return !refuseDuringOperation(repo.id)
}

/**
 * Run fn under the repo's reservation. Returns true when it ran and succeeded. After success
 * the status is fresh (runMutation awaits the refresh): a stop on conflicts is reported.
 */
async function run(repo: RepoInfo, fn: () => Promise<unknown>, failTitle: string, okMsg: string): Promise<boolean> {
  let ok = false
  try {
    const ran = await runMutation(repo.id, 'history', async () => {
      await fn()
      ok = true
    })
    if (!ran || !ok) return false
  } catch (e) {
    const msg = errText(e)
    // A squash merge has no operation for the banner: stopping on conflicts comes back as an
    // error, but it is a stop like any other (resolve, then commit).
    if (errorCode(msg) === 'squash_conflicts') {
      const n = Number(errorParams(msg).count) || 0
      toast('info', t('op.squashStopped'), tn('op.squashConflicts', n))
      return true
    }
    toast('error', failTitle, translateError(msg))
    return false
  }
  const st = ui.status[repo.id]
  const op = operationOf(st)
  if (op) {
    const n = conflictCount(st)
    if (n > 0) toast('info', t('op.stopped', { op: opLabel(op) }), tn('op.stoppedConflicts', n))
    else toast('info', t('op.stopped', { op: opLabel(op) }), t('op.stoppedNoConflicts'))
  } else toast('success', okMsg)
  return true
}

export function openMerge(repo: RepoInfo, ref: string) {
  if (!ready(repo)) return
  historyDialog.current = { repoId: repo.id, mode: 'merge', ref }
}

export function merge(repo: RepoInfo, ref: string, o: { noFF?: boolean; squash?: boolean }): Promise<boolean> {
  const into = currentBranchLabel(repo.id)
  return run(repo, () => api.merge(repo.id, ref, o), t('op.err.merge', { ref }), t(o.squash ? 'op.squashed' : 'op.merged', { ref, branch: into }))
}

export async function rebaseOnto(repo: RepoInfo, onto: string): Promise<boolean> {
  if (!ready(repo)) return false
  const branch = currentBranchLabel(repo.id)
  const ok = await confirm({
    title: t('op.rebaseTitle'),
    message: t('op.rebaseMessage', { branch, onto }),
    detail: t('op.rebaseDetail', { onto }),
    okLabel: t('op.rebaseOk'),
  })
  if (!ok) return false
  return run(repo, () => api.rebase(repo.id, onto), t('op.err.rebase', { onto }), t('op.rebased', { branch, onto }))
}

/**
 * "Interactive rebase from here": rewrite the commits from c up to HEAD (c itself included, so the
 * base is its parent). A root commit has no parent to rebase onto, so it is not offered.
 */
export async function openInteractiveRebase(repo: RepoInfo, c: Commit): Promise<void> {
  if (!repoCaps(repo).interactiveRebase || !ready(repo) || !c.parents.length) return
  try {
    const items = await api.rebaseTodo(repo.id, c.parents[0])
    rebaseDialog.current = { repoId: repo.id, base: c.parents[0], baseShort: c.parents[0].slice(0, 7), items: items ?? [] }
  } catch (e) {
    toast('error', t('rebase.loadFailed'), translateError(errText(e)))
  }
}

/** Run the edited list. A stop on conflicts or at an `edit` row is reported by run(); the banner takes over. */
export function startInteractiveRebase(repo: RepoInfo, base: string, items: RebaseDialogRequest['items']): Promise<boolean> {
  return run(repo, () => api.interactiveRebase(repo.id, base, items), t('rebase.failed'), tn('rebase.done', items.length))
}

export function cherryPick(repo: RepoInfo, c: Commit): Promise<boolean> {
  if (!ready(repo)) return Promise.resolve(false)
  return run(repo, () => api.cherryPick(repo.id, [c.hash]), t('op.err.cherryPick', { hash: c.shortHash }), t('op.cherryPicked', { hash: c.shortHash }))
}

export async function revertCommit(repo: RepoInfo, c: Commit): Promise<boolean> {
  if (!ready(repo)) return false
  const ok = await confirm({
    title: t('op.revertTitle'),
    message: t('op.revertMessage', { hash: c.shortHash, subject: c.subject }),
    okLabel: t('op.revertOk'),
  })
  if (!ok) return false
  return run(repo, () => api.revert(repo.id, [c.hash]), t('op.err.revert', { hash: c.shortHash }), t('op.reverted', { hash: c.shortHash }))
}

export function openReset(repo: RepoInfo, c: Commit) {
  if (!ready(repo)) return
  historyDialog.current = { repoId: repo.id, mode: 'reset', hash: c.hash, shortHash: c.shortHash, subject: c.subject }
}

/** Reset; `hard` asks a danger confirmation naming the branch and the target first. */
export async function reset(repo: RepoInfo, hash: string, shortHash: string, mode: ResetMode): Promise<boolean> {
  const branch = currentBranchLabel(repo.id)
  if (mode === 'hard') {
    const ok = await confirm({
      title: t('op.resetHardTitle'),
      message: t('op.resetHardMessage', { branch, hash: shortHash }),
      warning: t('op.resetHardWarning'),
      okLabel: t('op.resetHardOk'),
      danger: true,
    })
    if (!ok) return false
  }
  return run(repo, () => api.reset(repo.id, hash, mode), t('op.err.reset', { branch }), t('op.resetDone', { branch, hash: shortHash, mode }))
}

// ---------------------------------------------------------------- stopped operation

export async function continueOp(repo: RepoInfo): Promise<boolean> {
  const op = repoOperation(repo.id)
  if (!op) return false
  return run(repo, () => api.continueOp(repo.id), t('op.err.continue', { op: opLabel(op) }), t('op.finished', { op: opLabel(op) }))
}

export async function skipOp(repo: RepoInfo): Promise<boolean> {
  const op = repoOperation(repo.id)
  if (!op || op === 'merge') return false
  const ok = await confirm({
    title: t('op.skipTitle'),
    message: t('op.skipMessage', { op: opLabel(op) }),
    okLabel: t('op.skip'),
    danger: true,
  })
  if (!ok) return false
  return run(repo, () => api.skipOp(repo.id), t('op.err.skip', { op: opLabel(op) }), t('op.finished', { op: opLabel(op) }))
}

export async function abortOp(repo: RepoInfo): Promise<boolean> {
  const op = repoOperation(repo.id)
  if (!op) return false
  const ok = await confirm({
    title: t('op.abortTitle', { op: opLabel(op) }),
    message: t('op.abortMessage', { op: opLabel(op) }),
    warning: t('op.abortWarning'),
    okLabel: t('op.abort'),
    danger: true,
  })
  if (!ok) return false
  return run(repo, () => api.abortOp(repo.id), t('op.err.abort', { op: opLabel(op) }), t('op.aborted', { op: opLabel(op) }))
}

// ---------------------------------------------------------------- menus

async function copyHash(hash: string) {
  try {
    await copyText(hash)
    toast('success', t('op.hashCopied'), hash)
  } catch (e) {
    toast('error', t('op.err.copy'), errText(e))
  }
}

/** Context-menu entries for a history commit row. */
export function commitMenuItems(repo: RepoInfo, c: Commit): ContextMenuItem[] {
  const caps = repoCaps(repo)
  const items: ContextMenuItem[] = []
  if (caps.historyEdit) {
    const blocked = !!repoOperation(repo.id)
    const branch = currentBranchLabel(repo.id)
    items.push(
      { label: t('op.menu.cherryPick'), run: () => void cherryPick(repo, c), disabled: blocked },
      { label: t('op.menu.revert'), run: () => void revertCommit(repo, c), disabled: blocked },
      { label: t('op.menu.reset', { branch }), run: () => openReset(repo, c), disabled: blocked, danger: true },
    )
    if (caps.interactiveRebase) items.push({ label: t('rebase.menu'), run: () => void openInteractiveRebase(repo, c), disabled: blocked || !c.parents.length })
  }
  if (caps.branchOps) items.push({ label: t('refs.newBranchHere'), run: () => openRefDialog({ repoId: repo.id, mode: 'branch', target: c.hash }), separator: items.length > 0 })
  if (caps.tags) items.push({ label: t('op.menu.tagHere'), run: () => openRefDialog({ repoId: repo.id, mode: 'tag', target: c.hash }) })
  if (caps.updateToRev) items.push({ label: t('fileops.menu.updateHere', { rev: c.shortHash }), run: () => openUpdateDialog(repo, c.hash), separator: items.length > 0 })
  items.push({ label: t('op.menu.copyHash'), run: () => void copyHash(c.hash), separator: true })
  return items
}
