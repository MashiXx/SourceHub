// SVN sign-in: state for <SignInDialog/> and the app-wide auth-retry entry point.
// Credentials are never stored here — only passed through to api.setCredentials.
import { api, errText } from './api'
import { errorCode } from './i18n/index.svelte'
import { PromptGate, PromptQueue, withAuthRetryUsing, type QueuedPrompt, type RetryOptions } from './auth-retry'

export type SignInRequest = QueuedPrompt

export const signIn = $state<{ current: SignInRequest | null }>({ current: null })

/** Generation of an open tab (state.svelte.ts registers it; avoids an import cycle). */
let generationOf: (repoId: string) => number | undefined = () => undefined
export function setGenerationLookup(fn: (repoId: string) => number | undefined) {
  generationOf = fn
}

// One dialog at a time; prompts of other repos wait (FIFO) instead of cancelling the shown one.
const queue = new PromptQueue(
  (cur) => {
    signIn.current = cur
  },
  (id) => generationOf(id),
)

const gate = new PromptGate(queue.ask)

/** Opens the sign-in dialog (shared by concurrent requests for the same repo). */
export const requestSignIn = gate.request

/**
 * Store credentials for the open request's repo instance, then close the dialog (throws on
 * failure; dialog stays open). The submission is bound to the generation the prompt was
 * raised for: if the tab was closed — or closed and reopened — meanwhile, it is dropped
 * (here, or by the backend with stale_repo) and never signs in the new instance.
 */
export async function submitSignIn(user: string, pass: string): Promise<void> {
  // The raw queue item: signIn.current is a $state proxy, which settle() would not recognise.
  const r = queue.current
  if (!r) return
  const gen = r.generation
  if (gen === undefined || generationOf(r.repoId) !== gen) {
    queue.settle(r, false)
    return
  }
  try {
    await api.setCredentials(r.repoId, gen, user, pass)
  } catch (e) {
    const code = errorCode(errText(e))
    if (code === 'stale_repo' || code === 'repo_not_open') {
      queue.settle(r, false) // the prompt's tab is gone: nothing to sign in
      return
    }
    throw e
  }
  queue.settle(r, true) // no-op when the tab was closed meanwhile
}

/** How the repo's svn receives a password (false only for svn < 1.10: on its command line). */
export async function passwordViaStdin(repoId: string): Promise<boolean> {
  try {
    return (await api.credentialInfo(repoId)).viaStdin
  } catch {
    return true // unknown: don't warn about something we can't confirm
  }
}

export function cancelSignIn() {
  const r = queue.current
  if (r) queue.settle(r, false)
}

/** Tab closed: cancel its shown/queued prompts and forget its "user cancelled" memory. */
export function forgetSignIn(repoId: string) {
  gate.reset(repoId)
  queue.dropRepo(repoId)
}

/**
 * Runs a backend call; on svn_auth_required asks the user to sign in and retries it once.
 * Pass `{ background: true }` for automatic loads (no re-prompt after a cancel).
 */
export function withAuthRetry<T>(repoId: string, fn: () => Promise<T>, opts: RetryOptions = {}): Promise<T> {
  return withAuthRetryUsing(requestSignIn, repoId, fn, opts)
}
