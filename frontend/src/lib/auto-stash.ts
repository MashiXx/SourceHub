import { api, errText, type RepoInfo } from './api'
import { t, translateError } from './i18n/index.svelte'
import { runMutation } from './state.svelte'
import { toast } from './toast.svelte'

export type AutoStashResult = 'done' | 'kept' | 'busy'

/**
 * SmartGit-style: put local changes aside (untracked files included), run `run`, bring them back
 * — one reservation, so nothing runs in between. When `run` fails the changes are put back and its
 * error is rethrown. Returns 'done' (changes are back), 'kept' (the pop conflicted: the stash is kept
 * and this already toasted that, so callers must not announce success), or 'busy' (nothing ran). Callers ask the user before calling this.
 */
export async function withAutoStash(repo: RepoInfo, opLabel: string, run: () => Promise<void>): Promise<AutoStashResult> {
  let ran = false
  let kept = ''
  await runMutation(repo.id, 'refs', async () => {
    await api.stashSave(repo.id, `SourceHub: auto-stash before ${opLabel}`, true, false)
    const top = (await api.stashList(repo.id))[0]
    try {
      await run()
    } catch (e) {
      if (top) await api.stashApply(repo.id, top.ref, top.hash, true).catch(() => {})
      throw e
    }
    ran = true
    if (!top) return
    try {
      await api.stashApply(repo.id, top.ref, top.hash, true)
    } catch (e) {
      kept = translateError(errText(e))
    }
  })
  if (!ran) return 'busy'
  if (!kept) return 'done'
  toast('info', t('refs.autoStash.kept', { op: opLabel }), kept, 12000)
  return 'kept'
}
