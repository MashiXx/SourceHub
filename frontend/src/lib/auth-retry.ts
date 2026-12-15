// Pure sign-in retry logic for SVN network actions (no UI, no Wails): see auth.svelte.ts for
// the dialog glue. A backend error {"code":"svn_auth_required","params":{"url"}} asks for
// credentials; after the user signs in, the failed action is retried exactly once.
import { errText } from './api'
import { errorCode, errorParams } from './i18n/index.svelte'

/** Server URL of an svn_auth_required error; null for any other error. */
export function authRequiredUrl(e: unknown): string | null {
  const msg = errText(e)
  if (errorCode(msg) !== 'svn_auth_required') return null
  const url = errorParams(msg).url
  return typeof url === 'string' ? url : ''
}

/**
 * Asks the user to sign in to `url` for `repoId`; resolves true once credentials were
 * stored, false when the user cancelled (or, for background loads, was not asked).
 */
export type SignInPrompt = (repoId: string, url: string, opts: { background: boolean }) => Promise<boolean>

export interface RetryOptions {
  /**
   * Background loads (history, branches) don't open the dialog again after the user
   * cancelled it for this repo; user-initiated actions always ask.
   */
  background?: boolean
}

/**
 * Runs `fn`; when it fails with svn_auth_required, asks for credentials via `prompt` and
 * runs `fn` once more. Cancel, or any other error, rethrows the original error; a failure
 * of the retry propagates as-is (no second prompt).
 */
export async function withAuthRetryUsing<T>(
  prompt: SignInPrompt,
  repoId: string,
  fn: () => Promise<T>,
  opts: RetryOptions = {},
): Promise<T> {
  try {
    return await fn()
  } catch (e) {
    const url = authRequiredUrl(e)
    if (url === null) throw e
    const ok = await prompt(repoId, url, { background: !!opts.background })
    if (!ok) throw e
    return await fn()
  }
}

/**
 * Coalesces sign-in prompts: concurrent requests for the same repo share one dialog, and
 * after a cancel, background requests for that repo resolve false without asking until a
 * user-initiated action signs in successfully (or `reset` is called).
 */
export class PromptGate {
  private pending = new Map<string, Promise<boolean>>()
  private declined = new Set<string>()

  constructor(private ask: (repoId: string, url: string) => Promise<boolean>) {}

  request: SignInPrompt = (repoId, url, { background }) => {
    const cur = this.pending.get(repoId)
    if (cur) return cur
    if (background && this.declined.has(repoId)) return Promise.resolve(false)
    const p = this.ask(repoId, url).then(
      (ok) => {
        if (ok) this.declined.delete(repoId)
        else this.declined.add(repoId)
        return ok
      },
      () => false,
    )
    const tracked = p.finally(() => this.pending.delete(repoId))
    this.pending.set(repoId, tracked)
    return tracked
  }

  /** Forget a repo (tab closed). */
  reset(repoId: string) {
    this.declined.delete(repoId)
  }
}
