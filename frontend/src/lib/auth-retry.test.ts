import { describe, expect, it, vi } from 'vitest'
import { PromptGate, PromptQueue, authRequiredUrl, svnStdinPassword, withAuthRetryUsing } from './auth-retry'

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

describe('PromptQueue', () => {
  const setup = () => {
    const shown: (string | null)[] = []
    const q = new PromptQueue((cur) => shown.push(cur ? cur.repoId : null))
    return { q, shown }
  }

  it("a second repo's prompt waits instead of cancelling the first (FIFO)", async () => {
    const { q, shown } = setup()
    const a = q.ask('repoA', 'https://a')
    const b = q.ask('repoB', 'https://b')
    expect(q.current?.repoId).toBe('repoA')
    expect(shown).toEqual(['repoA'])
    q.settle(q.current!, true)
    await expect(a).resolves.toBe(true)
    expect(q.current?.repoId).toBe('repoB')
    expect(q.current?.url).toBe('https://b')
    q.settle(q.current!, false)
    await expect(b).resolves.toBe(false)
    expect(shown).toEqual(['repoA', 'repoB', null])
  })

  it('closing a tab cancels only its prompts, shown or waiting', async () => {
    const { q, shown } = setup()
    const a = q.ask('A', 'u')
    const b = q.ask('B', 'u')
    const c = q.ask('C', 'u')
    q.dropRepo('B') // waiting: removed silently, shown prompt unchanged
    await expect(b).resolves.toBe(false)
    expect(q.current?.repoId).toBe('A')
    q.dropRepo('A') // shown: next one appears
    await expect(a).resolves.toBe(false)
    expect(q.current?.repoId).toBe('C')
    expect(shown).toEqual(['A', 'C'])
    q.settle(q.current!, true)
    await expect(c).resolves.toBe(true)
    expect(q.size).toBe(0)
  })

  it('settling an already-settled prompt is a no-op (tab closed during sign-in)', async () => {
    const { q } = setup()
    const a = q.ask('A', 'u')
    const item = q.current!
    q.dropRepo('A')
    q.settle(item, true)
    await expect(a).resolves.toBe(false)
  })

  it('with PromptGate: simultaneous prompts for two repos are both answered, per repo', async () => {
    const { q } = setup()
    const gate = new PromptGate(q.ask)
    const a1 = gate.request('A', 'ua', { background: false })
    const a2 = gate.request('A', 'ua', { background: true }) // coalesced with a1
    const b = gate.request('B', 'ub', { background: false })
    expect(q.size).toBe(2)
    q.settle(q.current!, false) // cancel A
    await expect(a1).resolves.toBe(false)
    await expect(a2).resolves.toBe(false)
    expect(q.current?.repoId).toBe('B')
    q.settle(q.current!, true)
    await expect(b).resolves.toBe(true)
  })

  it('close then reopen: a prompt cancelled by the close does not mark the reopened repo as declined', async () => {
    const { q } = setup()
    const gate = new PromptGate(q.ask)
    const p = gate.request('A', 'u', { background: false })
    gate.reset('A') // tab closed …
    q.dropRepo('A')
    await expect(p).resolves.toBe(false)
    // … and reopened: background loads may ask again.
    const again = gate.request('A', 'u', { background: true })
    expect(q.current?.repoId).toBe('A')
    q.settle(q.current!, true)
    await expect(again).resolves.toBe(true)
  })

  it('retry failure: after a successful sign-in whose retry fails, no second prompt', async () => {
    const { q } = setup()
    const gate = new PromptGate(q.ask)
    const fn = vi.fn().mockRejectedValue(authErr())
    const run = withAuthRetryUsing(gate.request, 'A', fn)
    await Promise.resolve()
    await Promise.resolve()
    q.settle(q.current!, true)
    await expect(run).rejects.toBe(authErr())
    expect(fn).toHaveBeenCalledTimes(2)
    expect(q.size).toBe(0)
  })
})

describe('prompt generations and svn password transport', () => {
  it('records the repo generation on each prompt when it is raised', () => {
    let gen = 4
    const q = new PromptQueue(() => {}, () => gen)
    void q.ask('r', 'u')
    gen = 5
    void q.ask('r2', 'u')
    expect(q.current?.generation).toBe(4)
  })
  it('svn reads the password from stdin from 1.10 on', () => {
    expect(svnStdinPassword('1.14.3')).toBe(true)
    expect(svnStdinPassword('1.10.0')).toBe(true)
    expect(svnStdinPassword('1.9.7')).toBe(false)
    expect(svnStdinPassword('1.8')).toBe(false)
    expect(svnStdinPassword('2.0.0')).toBe(true)
    expect(svnStdinPassword('')).toBe(false)
  })
})
