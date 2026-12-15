// SVN sign-in: state for <SignInDialog/> and the app-wide auth-retry entry point.
// Credentials are never stored here — only passed through to api.setCredentials.
import { api } from './api'
import { PromptGate, PromptQueue, withAuthRetryUsing, type QueuedPrompt, type RetryOptions } from './auth-retry'

export type SignInRequest = QueuedPrompt

export const signIn = $state<{ current: SignInRequest | null }>({ current: null })

// One dialog at a time; prompts of other repos wait (FIFO) instead of cancelling the shown one.
const queue = new PromptQueue((cur) => {
  signIn.current = cur
})

const gate = new PromptGate(queue.ask)

/** Opens the sign-in dialog (shared by concurrent requests for the same repo). */
export const requestSignIn = gate.request

/** Store credentials for the open request's repo, then close the dialog (throws on failure; dialog stays open). */
export async function submitSignIn(user: string, pass: string): Promise<void> {
  // The raw queue item: signIn.current is a $state proxy, which settle() would not recognise.
  const r = queue.current
  if (!r) return
  await api.setCredentials(r.repoId, user, pass)
  queue.settle(r, true) // no-op when the tab was closed meanwhile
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
