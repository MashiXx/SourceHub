import { api, errText, type RepoInfo } from './api'
import { t, translateError } from './i18n/index.svelte'
import { isCurrent, runMutation, tabGeneration } from './state.svelte'
import { toast } from './toast.svelte'

/**
 * 'done': the step ran and the changes are back. 'kept': the step ran but restoring conflicted (the
 * stash is kept and this said so). 'stopped': the step did not run to the end without an error
 * (refused, canceled, tab closed; the changes were put back or this said where they are). 'busy':
 * nothing ran (another change holds the repo; runMutation said so). Callers announce success only on 'done'.
 */
export type AutoStashResult = 'done' | 'kept' | 'stopped' | 'busy'

/** What the auto-stash is for: `stash` goes in the stash message (English), `label` in notices (translated). */
export interface AutoStashOp {
  stash: string
  label: string
}

/**
 * Results of `run` that mean it stopped quietly (see opAndWait): the changes are put back
 * ('refused', 'canceled') or, when the tab was closed ('closed'), left in the stash.
 */
const STOPPED = new Set(['refused', 'canceled', 'closed'])

/**
 * SmartGit-style: put local changes aside (untracked files included), run `run`, bring them back
 * — one reservation, so nothing runs in between. When `run` fails the changes are put back and its
 * error is rethrown; when they cannot be put back (a pull stopped on conflicts) the stash is kept and
 * this says so. Callers ask the user before calling this.
 */
export async function withAutoStash(repo: RepoInfo, op: AutoStashOp, run: () => Promise<unknown>): Promise<AutoStashResult> {
  const id = repo.id
  const gen = tabGeneration(id)
  let result: AutoStashResult = 'done'
  const kept = (key: string, detail?: string) => toast('info', t(key, { op: op.label }), detail, 12000)
  const ran = await runMutation(id, 'refs', async () => {
    await api.stashSave(id, `SourceHub: auto-stash before ${op.stash}`, true, false)
    const top = (await api.stashList(id))[0]
    /** Pops the stash back: null when restored, else the (translated) reason it was kept. */
    const restore = async (): Promise<string | null> => {
      if (!top) return null
      try {
        await api.stashApply(id, top.ref, top.hash, true)
        return null
      } catch (e) {
        return translateError(errText(e))
      }
    }
    let r: unknown
    try {
      r = await run()
    } catch (e) {
      if (!top) throw e
      if (!isCurrent(id, gen)) kept('refs.autoStash.keptClosed')
      else {
        const why = await restore()
        if (why !== null) kept('refs.autoStash.keptFailed', why || undefined)
      }
      throw e
    }
    if (typeof r === 'string' && STOPPED.has(r)) result = 'stopped'
    if (!isCurrent(id, gen) || r === 'closed') {
      result = 'stopped'
      if (top) kept('refs.autoStash.keptClosed')
      return
    }
    const why = await restore()
    if (why === null) return
    if (result === 'stopped') kept('refs.autoStash.keptFailed', why || undefined)
    else {
      result = 'kept'
      kept('refs.autoStash.kept', why || undefined)
    }
  })
  return ran ? result : 'busy'
}
