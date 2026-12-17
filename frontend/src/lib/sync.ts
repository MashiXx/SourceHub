import { errText, type RepoInfo } from './api'
import { withAutoStash } from './auto-stash'
import { choose, confirm } from './dialogs.svelte'
import { errorCode, t, translateError } from './i18n/index.svelte'
import { isPullModeChosen, pullMode, setPullMode } from './pull-mode.svelte'
import { opAndWait, opName, refresh, refuseDuringOperation, ui } from './state.svelte'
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

/**
 * Pull (when behind) then push (when ahead). Stops at the first failure and says which step
 * failed; commits already pulled stay. A pull blocked by local changes offers the auto-stash.
 */
export async function synchronize(repo: RepoInfo): Promise<void> {
  if (!canSynchronize(repo) || refuseDuringOperation(repo.id)) return
  const id = repo.id
  const fail = (kind: 'pull' | 'push', e: unknown) => toast('error', t('ops.failed', { name: opName(kind, id) }), translateError(errText(e)))

  let pulled = false
  if ((ui.status[id]?.behind ?? 0) > 0) {
    const rebase = await pullRebaseFlag(repo)
    if (rebase === null) return
    try {
      await opAndWait(id, 'pull', { rebase })
    } catch (e) {
      if (errorCode(errText(e)) !== 'pull_would_overwrite' || !repoCaps(repo).stash) return fail('pull', e)
      const go = await confirm({ title: t('refs.autoStash.title'), message: t('pull.autoStash.message'), okLabel: t('pull.autoStash.ok') })
      if (!go) return
      try {
        if ((await withAutoStash(repo, 'pull', () => opAndWait(id, 'pull', { rebase }))) === 'busy') return
      } catch (e2) {
        return fail('pull', e2)
      }
    }
    pulled = true
    await refresh(id)
  }

  let pushed = false
  if ((ui.status[id]?.ahead ?? 0) > 0) {
    try {
      await opAndWait(id, 'push')
    } catch (e) {
      return fail('push', e)
    }
    pushed = true
  }
  toast(pulled || pushed ? 'success' : 'info', t(pulled || pushed ? 'ops.syncDone' : 'ops.syncUpToDate'))
}
