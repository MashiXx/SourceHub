// Repo-instance lifecycle (generations), the per-repo mutation reservation, stale async
// feedback and toast/activity retention — against a mocked backend.
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

type Handler = (p: any) => void
const handlers = new Map<string, Handler>()

const deferred = <T = void>() => {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const api = {
  status: vi.fn(async (_id: string): Promise<any> => ({ staged: [], unstaged: [], behind: 0 })),
  stage: vi.fn(async (_id: string, _p: string[]) => {}),
  unstage: vi.fn(async (_id: string, _p: string[]) => {}),
  cleanup: vi.fn(async (_id: string) => {}),
  watchStatus: vi.fn(async (_id: string) => ''),
  closeRepo: vi.fn(async (_id: string) => {}),
  setCredentials: vi.fn(async (_id: string, _g: number, _u: string, _p: string) => {}),
  credentialInfo: vi.fn(async (_id: string) => ({ viaStdin: true })),
  getSettings: vi.fn(async () => ({ language: 'en', theme: 'dark' })),
  gitInfo: vi.fn(async () => ({ ok: true, version: '2.47', error: '' })),
  restoreTabs: vi.fn(async () => []),
  settingsNotice: vi.fn(async () => ({ backupPath: '', readOnly: false, readError: '' })),
  setLanguage: vi.fn(async () => {}),
  startPull: vi.fn(async (_id: string, _rebase: boolean) => 'op-pull'),
  startPush: vi.fn(async (_id: string, _force: boolean) => 'op-push'),
  stashSave: vi.fn(async (_id: string, _msg: string, _untracked: boolean, _keep: boolean) => {}),
  stashList: vi.fn(async (_id: string): Promise<any[]> => [{ ref: 'stash@{0}', hash: 'h1' }]),
  stashApply: vi.fn(async (_id: string, _ref: string, _hash: string, _pop: boolean) => {}),
}

vi.mock('./api', () => ({
  api,
  errText: (e: unknown) => (typeof e === 'string' ? e : e instanceof Error ? e.message : String(e)),
  onEvent: (name: string, cb: Handler) => {
    handlers.set(name, cb)
    return () => {}
  },
}))
vi.mock('../../wailsjs/runtime/runtime', () => ({}))

const { MutationGate } = await import('./mutation')
const state = await import('./state.svelte')
const { ui, addTab, closeTab, runMutation, isCurrent, tabGeneration, startApp, opAndWait } = state
const { withAutoStash } = await import('./auto-stash')
const { toasts, activity, toast, dismiss, MAX_TOASTS, MAX_ACTIVITY, clearActivity } = await import('./toast.svelte')
const { requestSignIn, submitSignIn, signIn } = await import('./auth.svelte')
const { command } = await import('./commands')

const gitCaps = { staging: true, stash: true, rebase: true, virtualStaging: false, amend: true, push: true, fetch: true, branches: true, cleanup: false, resolve: false }
const svnCaps = { ...gitCaps, virtualStaging: true, amend: false, push: false, cleanup: true, resolve: true }
const info = (id: string, generation: number, kind: 'git' | 'svn' = 'git') =>
  ({ id, name: id, root: id, kind, capabilities: kind === 'svn' ? svnCaps : gitCaps, generation }) as any
const flush = () => new Promise((r) => setTimeout(r, 0))
const sticky = 'sticky'

beforeAll(async () => {
  ;(globalThis as any).matchMedia = () => ({ matches: true, addEventListener() {} })
  ;(globalThis as any).document = { documentElement: { dataset: {}, style: {}, lang: 'en' } }
  await startApp()
})

beforeEach(() => {
  for (const t of [...ui.tabs]) closeTab(t.id)
  vi.clearAllMocks()
  toasts.list = []
  clearActivity()
})

describe('MutationGate', () => {
  it('allows one mutation per repo and ignores stale releases', () => {
    const changes: [string, string | undefined][] = []
    const g = new MutationGate((id, k) => changes.push([id, k]))
    const a = g.reserve('r', 'staging')!
    expect(g.reserve('r', 'discarding')).toBeNull()
    expect(g.reserve('other', 'committing')).not.toBeNull()
    g.forget('r') // tab closed
    const b = g.reserve('r', 'unstaging')!
    g.release(a) // the closed instance's call finishing late
    expect(g.get('r')).toBe('unstaging')
    g.release(b)
    expect(g.get('r')).toBeUndefined()
    expect(changes[0]).toEqual(['r', 'staging'])
  })

  it('run() holds the reservation until `after` (the refresh) finished', async () => {
    const g = new MutationGate()
    const refresh = deferred()
    const p = g.run('r', 'staging', async () => 1, () => refresh.promise)
    expect(g.get('r')).toBe('staging')
    await flush()
    expect(g.get('r')).toBe('staging') // fn done, refresh pending
    expect(await g.run('r', 'staging', async () => 2)).toEqual({ ran: false })
    refresh.resolve()
    expect(await p).toEqual({ ran: true, value: 1 })
    expect(g.get('r')).toBeUndefined()
  })

  it('run() releases after a failure and rethrows', async () => {
    const g = new MutationGate()
    await expect(g.run('r', 'discarding', async () => Promise.reject('boom'))).rejects.toBe('boom')
    expect(g.get('r')).toBeUndefined()
  })
})

describe('per-repo mutation state', () => {
  it('repeated stage requests during a slow stage call the backend once', async () => {
    addTab(info('a', 1))
    await flush()
    const slow = deferred()
    api.stage.mockImplementationOnce(() => slow.promise)
    const first = runMutation('a', 'staging', () => api.stage('a', ['x']))
    // Reserved synchronously: header, rows, keys and menus all see it at once.
    expect(ui.mutation.a).toBe('staging')
    const again = await Promise.all([1, 2, 3].map(() => runMutation('a', 'staging', () => api.stage('a', ['x']), { quiet: true })))
    expect(again).toEqual([false, false, false])
    expect(api.stage).toHaveBeenCalledTimes(1)
    slow.resolve()
    expect(await first).toBe(true)
    expect(ui.mutation.a).toBeUndefined()
    expect(api.status).toHaveBeenCalled() // released only after the refresh
  })

  it('the command registry shares the reservation (menu/shortcut stage all)', async () => {
    addTab(info('a', 1))
    await flush()
    const st = { unstaged: [{ path: 'x', oldPath: '', kind: 'modified', staged: false }], staged: [] }
    api.status.mockResolvedValue(st)
    await state.refresh('a')
    const hold = deferred()
    const busy = runMutation('a', 'committing', () => hold.promise)
    expect(command('repo.stageAll').enabled!()).toBe(false)
    await command('repo.stageAll').run()
    expect(api.stage).not.toHaveBeenCalled()
    hold.resolve()
    await busy
    expect(command('repo.stageAll').enabled!()).toBe(true)
    await command('repo.stageAll').run()
    expect(api.stage).toHaveBeenCalledTimes(1)
    api.status.mockResolvedValue({ staged: [], unstaged: [], behind: 0 })
  })

  it('a busy repo says what it is waiting for (unless quiet)', async () => {
    addTab(info('a', 1))
    const hold = deferred()
    const p = runMutation('a', 'discarding', () => hold.promise)
    expect(await runMutation('a', 'staging', async () => {})).toBe(false)
    expect(toasts.list.at(-1)?.title).toContain('Discarding')
    hold.resolve()
    await p
  })

  it('closing the tab drops the reservation; the old call cannot clear the new one', async () => {
    addTab(info('a', 1))
    const hold = deferred()
    const old = runMutation('a', 'staging', () => hold.promise)
    closeTab('a')
    expect(ui.mutation.a).toBeUndefined()
    addTab(info('a', 2))
    const hold2 = deferred()
    const cur = runMutation('a', 'committing', () => hold2.promise)
    hold.resolve()
    await old
    expect(ui.mutation.a).toBe('committing')
    hold2.resolve()
    await cur
  })
})

describe('repo generations', () => {
  it('tracks the open instance across close/reopen', () => {
    addTab(info('a', 1))
    expect(tabGeneration('a')).toBe(1)
    expect(isCurrent('a', 1)).toBe(true)
    closeTab('a')
    expect(isCurrent('a', 1)).toBe(false)
    addTab(info('a', 5))
    expect(isCurrent('a', 1)).toBe(false)
    expect(isCurrent('a', 5)).toBe(true)
  })

  it('a watcher-health check that fails surfaces as "unknown", not healthy', async () => {
    api.watchStatus.mockRejectedValueOnce('boom')
    addTab(info('w', 1))
    await flush()
    await flush()
    expect(ui.watchUnknown.w).toBe('boom')
  })

  it('a degraded report does not hide a full watcher failure', async () => {
    addTab(info('w', 1))
    handlers.get('watch:error')!({ repoId: 'w', error: JSON.stringify({ code: 'watch_failed' }) })
    handlers.get('watch:error')!({ repoId: 'w', error: JSON.stringify({ code: 'watch_degraded' }) })
    expect(ui.watchError.w).toContain('watch_failed')
  })
})

describe('sign-in across close/reopen', () => {
  it('a submission in flight while the tab is closed and reopened is dropped', async () => {
    addTab(info('s', 1, 'svn'))
    const asked = requestSignIn('s', 'https://svn', { background: false })
    await flush()
    expect(signIn.current?.generation).toBe(1)
    const pending = deferred()
    api.setCredentials.mockImplementationOnce(() => pending.promise)
    const submit = submitSignIn('user', 'pw')
    expect(api.setCredentials).toHaveBeenCalledWith('s', 1, 'user', 'pw')
    closeTab('s')
    addTab(info('s', 2, 'svn'))
    expect(await asked).toBe(false) // the closed instance's prompt was cancelled
    pending.reject(JSON.stringify({ code: 'stale_repo' })) // backend refuses the old generation
    await expect(submit).resolves.toBeUndefined() // no error shown in a dialog of another repo
    expect(signIn.current).toBeNull()
  })

  it('passes the prompt generation, never the current one', async () => {
    addTab(info('s', 3, 'svn'))
    const asked = requestSignIn('s', 'https://svn', { background: false })
    await flush()
    await submitSignIn('u', 'p')
    expect(api.setCredentials).toHaveBeenCalledWith('s', 3, 'u', 'p')
    expect(await asked).toBe(true)
  })
})

describe('stale async feedback', () => {
  it('an SVN update check finishing after close/reopen shows no toast', async () => {
    addTab(info('s', 1, 'svn'))
    await flush()
    await flush()
    const st = deferred<any>()
    api.status.mockImplementationOnce(() => st.promise)
    handlers.get('op:done')!({ opId: 'op-1', repoId: 's', kind: 'fetch', error: '' })
    closeTab('s')
    addTab(info('s', 2, 'svn'))
    st.resolve({ staged: [], unstaged: [], behind: 3 })
    await flush()
    await flush()
    expect(toasts.list.filter((t) => t.kind === 'success')).toEqual([])
  })
})

describe('operations a caller waits for (auto-stash, Synchronize)', () => {
  const texts = () => toasts.list.map((t) => t.title)

  it('closing the tab ends the wait; a pull of the reopened tab is not routed to it', async () => {
    addTab(info('g', 1))
    await flush()
    const waited = opAndWait('g', 'pull', { rebase: false })
    await flush()
    closeTab('g')
    expect(await waited).toBe('closed')
    addTab(info('g', 2))
    await flush()
    api.startPull.mockResolvedValueOnce('op-pull-2')
    expect(await state.startOp('g', 'pull', { rebase: false })).toBe(true)
    handlers.get('op:done')!({ opId: 'op-pull-2', repoId: 'g', kind: 'pull', error: '' })
    await flush()
    expect(texts()).toContain('Pull completed') // handled as a plain pull
  })

  it('a refused start returns quietly: the refusal is said once, not again as a failure', async () => {
    addTab(info('g', 1))
    await flush()
    expect(await state.startOp('g', 'push')).toBe(true)
    expect(await opAndWait('g', 'pull', { rebase: false })).toBe('refused')
    expect(texts().filter((x) => /already running/.test(x))).toHaveLength(1)
    expect(texts().some((x) => /failed/i.test(x))).toBe(false)
    handlers.get('op:done')!({ opId: 'op-push', repoId: 'g', kind: 'push', error: '' })
  })

  it('a canceled op is said once and ends the wait', async () => {
    addTab(info('g', 1))
    await flush()
    const waited = opAndWait('g', 'push')
    await flush()
    handlers.get('op:done')!({ opId: 'op-push', repoId: 'g', kind: 'push', error: 'canceled' })
    expect(await waited).toBe('canceled')
    expect(texts().filter((x) => /canceled/i.test(x))).toHaveLength(1)
  })

  it('auto-stash: a tab closed during the pull leaves the stash alone and says where the changes are', async () => {
    addTab(info('g', 1))
    await flush()
    const r = withAutoStash(ui.tabs[0], { stash: 'pull', label: 'Pull' }, () => opAndWait('g', 'pull', { rebase: false }))
    for (let i = 0; i < 5; i++) await flush()
    expect(api.startPull).toHaveBeenCalledTimes(1)
    closeTab('g')
    expect(await r).toBe('stopped')
    expect(api.stashApply).not.toHaveBeenCalled()
    expect(texts()).toContain('Pull stopped because the tab was closed; your changes stay in the stash')
  })

  it('auto-stash: a failed step whose restore conflicts says the changes stay in the stash', async () => {
    addTab(info('g', 1))
    await flush()
    api.stashApply.mockRejectedValueOnce('stash_conflict')
    await expect(withAutoStash(ui.tabs[0], { stash: 'pull', label: 'Pull' }, () => Promise.reject(new Error('conflicts')))).rejects.toThrow('conflicts')
    expect(api.stashApply).toHaveBeenCalledTimes(1)
    expect(texts()).toContain('Pull did not finish, and your changes stay in the stash (restoring them conflicts)')
  })
})

describe('toasts and the activity log', () => {
  it('info toasts never evict sticky errors', () => {
    for (let i = 0; i < MAX_TOASTS; i++) toast('error', `${sticky}${i}`, 'detail')
    toast('info', 'later info')
    expect(toasts.list.map((t) => t.title)).toEqual(Array.from({ length: MAX_TOASTS }, (_, i) => `${sticky}${i}`))
    expect(activity.list.at(-1)?.title).toBe('later info') // still recorded
  })

  it('evicts transient toasts first and keeps every notification in the log', () => {
    toast('error', 'kept', 'detail')
    for (let i = 0; i < MAX_TOASTS + 3; i++) toast('success', `s${i}`)
    expect(toasts.list[0].title).toBe('kept')
    expect(toasts.list).toHaveLength(MAX_TOASTS)
    dismiss(toasts.list[0].id)
    expect(activity.list.some((e) => e.title === 'kept' && e.kind === 'error')).toBe(true)
  })

  it('keeps the last MAX_ACTIVITY entries', () => {
    for (let i = 0; i < MAX_ACTIVITY + 10; i++) toast('info', `n${i}`)
    expect(activity.list).toHaveLength(MAX_ACTIVITY)
    expect(activity.list[0].title).toBe('n10')
  })
})
