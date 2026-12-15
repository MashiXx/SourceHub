// SVN sign-in: state for <SignInDialog/> and the app-wide auth-retry entry point.
// Credentials are never stored here — only passed through to api.setCredentials.
import { api } from './api'
import { PromptGate, withAuthRetryUsing, type RetryOptions } from './auth-retry'

export interface SignInRequest {
  repoId: string
  url: string
  /** Settles the prompt: true after credentials were stored, false on cancel. */
  resolve: (ok: boolean) => void
}

export const signIn = $state<{ current: SignInRequest | null }>({ current: null })

function ask(repoId: string, url: string): Promise<boolean> {
  return new Promise((resolve) => {
    // A dialog replaced by another one counts as cancelled.
    signIn.current?.resolve(false)
    signIn.current = { repoId, url, resolve }
  })
}

const gate = new PromptGate(ask)

/** Opens the sign-in dialog (shared by concurrent requests for the same repo). */
export const requestSignIn = gate.request

/** Store credentials for the open request's repo, then close the dialog (throws on failure; dialog stays open). */
export async function submitSignIn(user: string, pass: string): Promise<void> {
  const r = signIn.current
  if (!r) return
  await api.setCredentials(r.repoId, user, pass)
  if (signIn.current === r) signIn.current = null
  r.resolve(true)
}

export function cancelSignIn() {
  const r = signIn.current
  signIn.current = null
  r?.resolve(false)
}

/** Forget the "user cancelled" memory for a repo (tab closed). */
export function forgetSignIn(repoId: string) {
  gate.reset(repoId)
  if (signIn.current?.repoId === repoId) cancelSignIn()
}

/**
 * Runs a backend call; on svn_auth_required asks the user to sign in and retries it once.
 * Pass `{ background: true }` for automatic loads (no re-prompt after a cancel).
 */
export function withAuthRetry<T>(repoId: string, fn: () => Promise<T>, opts: RetryOptions = {}): Promise<T> {
  return withAuthRetryUsing(requestSignIn, repoId, fn, opts)
}
