import { describe, expect, it, vi } from 'vitest'
import { PromptGate, authRequiredUrl, withAuthRetryUsing } from './auth-retry'

const authErr = (url = 'https://svn.example.com/repo') => JSON.stringify({ code: 'svn_auth_required', params: { url }, detail: 'E170013' })
const otherErr = JSON.stringify({ code: 'svn_cert_untrusted', params: { url: 'https://x' }, detail: '' })

describe('authRequiredUrl', () => {
  it('extracts the url of svn_auth_required only', () => {
    expect(authRequiredUrl(authErr('https://a/b'))).toBe('https://a/b')
    expect(authRequiredUrl(new Error(authErr('https://a/b')))).toBe('https://a/b')
    expect(authRequiredUrl(JSON.stringify({ code: 'svn_auth_required', params: {} }))).toBe('')
    expect(authRequiredUrl(otherErr)).toBeNull()
    expect(authRequiredUrl('fatal: plain text')).toBeNull()
  })
})

describe('withAuthRetryUsing', () => {
  it('returns the result without prompting when the call succeeds', async () => {
    const prompt = vi.fn()
    await expect(withAuthRetryUsing(prompt, 'r', async () => 42)).resolves.toBe(42)
    expect(prompt).not.toHaveBeenCalled()
  })

  it('signs in and retries once after svn_auth_required', async () => {
    const prompt = vi.fn(async () => true)
    const fn = vi.fn().mockRejectedValueOnce(authErr('https://u')).mockResolvedValueOnce('ok')
    await expect(withAuthRetryUsing(prompt, 'repo1', fn)).resolves.toBe('ok')
    expect(prompt).toHaveBeenCalledWith('repo1', 'https://u', { background: false })
    expect(fn).toHaveBeenCalledTimes(2)
  })

  it('rethrows the original error when the user cancels', async () => {
    const prompt = vi.fn(async () => false)
    const fn = vi.fn().mockRejectedValue(authErr())
    await expect(withAuthRetryUsing(prompt, 'r', fn)).rejects.toBe(authErr())
    expect(fn).toHaveBeenCalledTimes(1)
  })

  it('does not prompt a second time when the retry fails too', async () => {
    const prompt = vi.fn(async () => true)
    const fn = vi.fn().mockRejectedValue(authErr())
    await expect(withAuthRetryUsing(prompt, 'r', fn)).rejects.toBe(authErr())
    expect(prompt).toHaveBeenCalledTimes(1)
    expect(fn).toHaveBeenCalledTimes(2)
  })

  it('passes other errors through (certificate errors are never auto-handled)', async () => {
    const prompt = vi.fn(async () => true)
    await expect(withAuthRetryUsing(prompt, 'r', () => Promise.reject(otherErr))).rejects.toBe(otherErr)
    expect(prompt).not.toHaveBeenCalled()
  })

  it('forwards the background flag', async () => {
    const prompt = vi.fn(async () => false)
    await expect(withAuthRetryUsing(prompt, 'r', () => Promise.reject(authErr()), { background: true })).rejects.toBeDefined()
    expect(prompt).toHaveBeenCalledWith('r', expect.any(String), { background: true })
  })
})

describe('PromptGate', () => {
  it('shares one prompt between concurrent requests for a repo', async () => {
    let answer!: (ok: boolean) => void
    const ask = vi.fn(() => new Promise<boolean>((r) => (answer = r)))
    const gate = new PromptGate(ask)
    const a = gate.request('r', 'u', { background: false })
    const b = gate.request('r', 'u', { background: true })
    answer(true)
    await expect(a).resolves.toBe(true)
    await expect(b).resolves.toBe(true)
    expect(ask).toHaveBeenCalledTimes(1)
  })

  it('after a cancel, background requests do not ask again but user actions do', async () => {
    const ask = vi.fn(async () => false)
    const gate = new PromptGate(ask)
    await expect(gate.request('r', 'u', { background: true })).resolves.toBe(false)
    await expect(gate.request('r', 'u', { background: true })).resolves.toBe(false)
    expect(ask).toHaveBeenCalledTimes(1)
    await gate.request('r', 'u', { background: false })
    expect(ask).toHaveBeenCalledTimes(2)
    // Other repos are unaffected.
    await gate.request('other', 'u', { background: true })
    expect(ask).toHaveBeenCalledTimes(3)
  })

  it('a successful sign-in or reset re-enables background prompts', async () => {
    let ok = false
    const ask = vi.fn(async () => ok)
    const gate = new PromptGate(ask)
    await gate.request('r', 'u', { background: true })
    ok = true
    await gate.request('r', 'u', { background: false })
    await gate.request('r', 'u', { background: true })
    expect(ask).toHaveBeenCalledTimes(3)
    ok = false
    await gate.request('r', 'u', { background: true })
    gate.reset('r')
    await gate.request('r', 'u', { background: true })
    expect(ask).toHaveBeenCalledTimes(5)
  })
})
