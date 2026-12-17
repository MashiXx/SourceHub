import { errText, type RepoInfo } from './api'
import { withAutoStash, type AutoStashResult } from './auto-stash'
import { choose, confirm } from './dialogs.svelte'
import { errorCode, t, translateError } from './i18n/index.svelte'
import { isPullModeChosen, pullMode, setPullMode } from './pull-mode.svelte'
import { isCurrent, opAndWait, opName, refresh, refuseDuringOperation, tabGeneration, ui, type OpWait } from './state.svelte'
import { toast } from './toast.svelte'
import { hasPullModes, repoCaps } from './vcs-ui'

/**
 * The `rebase` flag for a pull. The first Pull of a Git repo asks Merge or Rebase once and
 * remembers the answer; null when the user dismissed the question (nothing should run).
 */
export async function pullRebaseFlag(repo: RepoInfo): Promise<boolean | null> {
  if (!hasPullModes(repo)) return false
  if (!isPullModeChosen()) {
    const v = await choose(t('ops.pullModeTitle'), t('ops.pullModeMessage'), [
      { label: t('common.cancel'), value: 'cancel' },
      { label: t('ops.pullMergeChoice'), value: 'merge' },
      { label: t('ops.pullRebaseChoice'), value: 'rebase', primary: true },
    ])
    if (v !== 'merge' && v !== 'rebase') return null
    setPullMode(v)
  }
  return pullMode.value === 'rebase'
}

/** Synchronize is offered for Git repos on a branch with an upstream. */
export function canSynchronize(repo: RepoInfo | undefined | null): boolean {
  if (!repo || !repoCaps(repo).rebase || !repoCaps(repo).push) return false
  const s = ui.status[repo.id]
  return !!s && !!s.upstream && !s.detached
}

/** What tells whether a pull brought commits: HEAD and the ahead/behind counts. */
const syncMark = (id: string) => {
  const s = ui.status[id]
  return s ? `${s.headShort}|${s.ahead}|${s.behind}` : ''
}

/**
 * Pull, then push when ahead. The pull always runs (a no-op when up to date): the behind count is
 * only as fresh as the last fetch, so the remote may have commits it does not show yet. Stops at the
 * first failure and says which step failed; commits already pulled stay. A pull blocked by local
 * changes offers the auto-stash. Stops quietly when a step was refused or canceled, or the tab closed.
 */
export async function synchronize(repo: RepoInfo): Promise<void> {
  if (!canSynchronize(repo) || refuseDuringOperation(repo.id)) return
  const id = repo.id
  const gen = tabGeneration(id)
  const live = () => isCurrent(id, gen)
  const fail = (kind: 'pull' | 'push', e: unknown) => toast('error', t('ops.failed', { name: opName(kind, id) }), translateError(errText(e)))

  const rebase = await pullRebaseFlag(repo)
  if (rebase === null || !live()) return
  const before = syncMark(id)
  let pulled: OpWait | AutoStashResult
  try {
    pulled = await opAndWait(id, 'pull', { rebase })
  } catch (e) {
    if (errorCode(errText(e)) !== 'pull_would_overwrite' || !repoCaps(repo).stash || !live()) return fail('pull', e)
    const go = await confirm({ title: t('refs.autoStash.title'), message: t('pull.autoStash.message'), okLabel: t('pull.autoStash.ok') })
    if (!go || !live()) return
    try {
      pulled = await withAutoStash(repo, { stash: 'pull', label: opName('pull', id) }, () => opAndWait(id, 'pull', { rebase }))
    } catch (e2) {
      return fail('pull', e2)
    }
  }
  // 'kept' pulled too (the stash notice was shown); anything else but 'done' stopped and said why.
  if ((pulled !== 'done' && pulled !== 'kept') || !live()) return
  await refresh(id)
  if (!live()) return
  const brought = syncMark(id) !== before

  let pushed = false
  if ((ui.status[id]?.ahead ?? 0) > 0) {
    let r: OpWait
    try {
      r = await opAndWait(id, 'push')
    } catch (e) {
      return fail('push', e)
    }
    if (r !== 'done' || !live()) return
    pushed = true
  }
  toast(brought || pushed ? 'success' : 'info', t(brought || pushed ? 'ops.syncDone' : 'ops.syncUpToDate'))
}
