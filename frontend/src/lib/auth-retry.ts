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
  /** Bumped by reset so a prompt settled after its tab closed doesn't touch the new state. */
  private epoch = new Map<string, number>()

  constructor(private ask: (repoId: string, url: string) => Promise<boolean>) {}

  request: SignInPrompt = (repoId, url, { background }) => {
    const cur = this.pending.get(repoId)
    if (cur) return cur
    if (background && this.declined.has(repoId)) return Promise.resolve(false)
    const ep = this.epoch.get(repoId) ?? 0
    const p = this.ask(repoId, url).then(
      (ok) => {
        if ((this.epoch.get(repoId) ?? 0) !== ep) return ok
        if (ok) this.declined.delete(repoId)
        else this.declined.add(repoId)
        return ok
      },
      () => false,
    )
    const tracked = p.finally(() => {
      if (this.pending.get(repoId) === tracked) this.pending.delete(repoId)
    })
    this.pending.set(repoId, tracked)
    return tracked
  }

  /** Forget a repo (tab closed): its pending prompt no longer coalesces or records a cancel. */
  reset(repoId: string) {
    this.declined.delete(repoId)
    this.pending.delete(repoId)
    this.epoch.set(repoId, (this.epoch.get(repoId) ?? 0) + 1)
  }
}

/** One sign-in prompt waiting in (or shown by) a PromptQueue. */
export interface QueuedPrompt {
  repoId: string
  url: string
  /** Backend generation of the repo instance the prompt was raised for (see RepoInfo.generation). */
  generation?: number
  /** Settles the prompt: true after credentials were stored, false on cancel. */
  resolve: (ok: boolean) => void
}

/**
 * Shows sign-in prompts one at a time, first come first served, across repositories.
 * A request for another repo waits behind the shown one instead of replacing (and so
 * cancelling) it; each prompt stays bound to its own repo id. `onChange` receives the
 * prompt to show (null when none).
 */
export class PromptQueue {
  private items: QueuedPrompt[] = []

  constructor(
    private onChange: (current: QueuedPrompt | null) => void = () => {},
    /** Generation of the open repo instance, recorded on each prompt when it is raised. */
    private generationOf: (repoId: string) => number | undefined = () => undefined,
  ) {}

  /** The prompt currently shown. */
  get current(): QueuedPrompt | null {
    return this.items[0] ?? null
  }

  /** Prompts shown or waiting. */
  get size(): number {
    return this.items.length
  }

  ask = (repoId: string, url: string): Promise<boolean> =>
    new Promise<boolean>((resolve) => {
      this.items.push({ repoId, url, generation: this.generationOf(repoId), resolve })
      if (this.items.length === 1) this.onChange(this.current)
    })

  /** Settle `item` (shown or waiting) and show the next one. No-op if it was already settled. */
  settle(item: QueuedPrompt, ok: boolean) {
    const i = this.items.indexOf(item)
    if (i < 0) return
    this.items.splice(i, 1)
    item.resolve(ok)
    if (i === 0) this.onChange(this.current)
  }

  /** Cancel every prompt of a repo (tab closed); other repos' prompts are kept. */
  dropRepo(repoId: string) {
    for (const it of this.items.filter((x) => x.repoId === repoId)) this.settle(it, false)
  }
}

/**
 * True when an svn client of this version reads passwords from stdin (≥ 1.10). Older
 * clients get the password as a --password argument, visible to other local processes.
 * Unknown versions count as false (the backend treats them the same way).
 */
export function svnStdinPassword(version: string): boolean {
  const m = /^(\d+)\.(\d+)/.exec(version.trim())
  if (!m) return false
  const [major, minor] = [Number(m[1]), Number(m[2])]
  return major > 1 || (major === 1 && minor >= 10)
}
