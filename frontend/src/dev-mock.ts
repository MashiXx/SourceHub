// Dev-only fake Wails backend so the UI can run in a plain browser (`npx vite`).
// Loaded from main.ts only when import.meta.env.DEV && !window.go.
// Query params: ?welcome (no restored tabs), ?nogit (git missing), ?theme=light|dark|system, ?lang=vi|en,
// ?watcherror (watch:error for the first tab), ?opfail (fetch/pull/push end with a structured error),
// ?commitunsafe (an SVN commit fails with svn_commit_unsafe_dir on the first marked row),
// ?nosvn (svn missing: Checkout shows the error), ?nosvnauth (the SVN repo's first Update no longer fails with svn_auth_required).
// Errors follow the backend contract: known errors are JSON {"code","params","detail"} (internal/apperr).
const q = new URLSearchParams(location.search)
const now = Math.floor(Date.now() / 1000)
const caps = { staging: true, stash: true, rebase: true, virtualStaging: false, amend: true, push: true, fetch: true, branches: true, cleanup: false, resolve: false }
const svnCaps = { staging: true, stash: false, rebase: false, virtualStaging: true, amend: false, push: false, fetch: true, branches: true, cleanup: true, resolve: true }
const SVN_ID = 'd:/work/legacy-svn'

const repos: Record<string, any> = {
  'd:/mashicode/sourcehub': { id: 'd:/mashicode/sourcehub', name: 'SourceHub', root: 'D:\\mashicode\\SourceHub', kind: 'git', capabilities: caps },
  'd:/work/web-portal': { id: 'd:/work/web-portal', name: 'web-portal', root: 'D:\\work\\web-portal', kind: 'git', capabilities: caps },
  'd:/work/new-thing': { id: 'd:/work/new-thing', name: 'new-thing', root: 'D:\\work\\new-thing', kind: 'git', capabilities: caps },
  [SVN_ID]: { id: SVN_ID, name: 'legacy-svn', root: 'D:\\work\\legacy-svn', kind: 'svn', capabilities: svnCaps },
}

const fc = (path: string, kind: string, staged: boolean) => ({ path, oldPath: '', kind, staged })
const statuses: Record<string, any> = {
  'd:/mashicode/sourcehub': {
    branch: 'main', upstream: 'origin/main', headShort: 'b1b3e2a', detached: false, noCommits: false, ahead: 2, behind: 1,
    staged: [fc('frontend/src/App.svelte', 'modified', true), fc('frontend/src/dev-mock.ts', 'added', true)],
    unstaged: [fc('internal/app/app.go', 'modified', false), fc('thư mục/tệp mới.txt', 'untracked', false), fc('go.sum', 'modified', false)],
  },
  'd:/work/web-portal': {
    branch: '', upstream: '', headShort: '9f2c4e1', detached: true, noCommits: false, ahead: 0, behind: 0, staged: [], unstaged: [],
  },
  'd:/work/new-thing': {
    branch: 'main', upstream: '', headShort: '', detached: false, noCommits: true, ahead: 0, behind: 0, staged: [], unstaged: [fc('README.md', 'untracked', false)],
  },
  [SVN_ID]: {
    branch: 'trunk', upstream: '', headShort: 'r1287', detached: false, noCommits: false, ahead: 0, behind: 2,
    staged: [fc('src/main.c', 'modified', true)],
    unstaged: [fc('src/config.h', 'conflicted', false), fc('docs/README.txt', 'modified', false), fc('notes.txt', 'untracked', false)],
  },
}

const br = (name: string, o: Partial<{ remote: boolean; current: boolean; tag: boolean; upstream: string }> = {}) => ({
  name, upstream: o.upstream ?? '', hash: 'abc1234', remote: !!o.remote, current: !!o.current, tag: !!o.tag,
})
const branches: Record<string, any[]> = {
  'd:/mashicode/sourcehub': [
    br('main', { current: true, upstream: 'origin/main' }),
    br('develop', { upstream: 'origin/develop' }),
    br('feature/app-shell'),
    br('feature/diff-viewer'),
    br('fix/crlf-handling'),
    br('origin/main', { remote: true }),
    br('origin/develop', { remote: true }),
    br('origin/feature/app-shell', { remote: true }),
    br('origin/feature/history/graph', { remote: true }),
    br('upstream/main', { remote: true }),
    br('v0.1.0', { tag: true }),
    br('v0.2.0', { tag: true }),
  ],
  'd:/work/web-portal': [br('main', { upstream: 'origin/main' }), br('origin/main', { remote: true })],
  'd:/work/new-thing': [],
  [SVN_ID]: [br('trunk', { current: true }), br('branches/release-2.x'), br('branches/feature/new-ui'), br('tags/2.0.0', { tag: true })],
}

let theme = q.get('theme') || 'system'
let language = q.get('lang') === 'en' ? 'en' : 'vi'
const delay = <T>(v: T, ms = 30) => new Promise<T>((r) => setTimeout(() => r(v), ms))
const appErr = (code: string, params: Record<string, unknown> = {}, detail = '') => JSON.stringify({ code, params, detail })
const reject = (code: string, params: Record<string, unknown> = {}, detail = '') => Promise.reject(appErr(code, params, detail))

// Minimal Wails event bus so op:* / repo:changed / watch:error reach the UI.
const listeners = new Map<string, Set<(data: unknown) => void>>()
const emit = (name: string, data: unknown) => listeners.get(name)?.forEach((cb) => cb(data))
const changed = (repoId: string, refs: boolean) => setTimeout(() => emit('repo:changed', { repoId, refs }), 10)

// One remote op per repo, like the backend: a second Start* returns "".
let opSeq = 0
const running = new Map<string, { opId: string; kind: string }>() // repoId → active op
const opTimers = new Map<string, ReturnType<typeof setTimeout>[]>()
function startOp(repoId: string, kind: 'fetch' | 'pull' | 'push'): Promise<string> {
  if (!repos[repoId]) {
    const opId = `op-${++opSeq}`
    setTimeout(() => emit('op:done', { opId, repoId, kind, error: appErr('repo_not_open') }), 0)
    return delay(opId)
  }
  if (running.has(repoId)) return delay('')
  const opId = `op-${++opSeq}`
  running.set(repoId, { opId, kind })
  if (repoId === SVN_ID && kind === 'pull' && !q.has('nosvnauth') && !svnAuthed) {
    const url = 'https://svn.example.com/legacy/trunk'
    setTimeout(() => finishOp(repoId, kind, opId, appErr('svn_auth_required', { url }, `svn: E170013: Unable to connect to a repository at URL '${url}'`)), 400)
    return delay(opId)
  }
  const lines = ['Enumerating objects: 12, done.', 'Counting objects: 100% (12/12), done.', 'Receiving objects: 100% (8/8), done.']
  const timers = lines.map((line, i) => setTimeout(() => emit('op:progress', { opId, repoId, line }), 300 * (i + 1)))
  timers.push(setTimeout(() => finishOp(repoId, kind, opId, q.has('opfail') ? appErr(kind === 'pull' ? 'no_upstream' : 'no_remote') : ''), 1200))
  opTimers.set(opId, timers)
  return delay(opId)
}
function finishOp(repoId: string, kind: string, opId: string, error: string) {
  opTimers.get(opId)?.forEach(clearTimeout)
  opTimers.delete(opId)
  if (running.get(repoId)?.opId !== opId) return
  running.delete(repoId)
  if (!error && kind === 'pull' && statuses[repoId] && repos[repoId]?.kind === 'svn') statuses[repoId].behind = 0
  emit('op:done', { opId, repoId, kind, error })
  changed(repoId, true)
}
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v))
let svnAuthed = false
const watchErrors: Record<string, string> = {}
if (q.has('watcherror')) watchErrors['d:/mashicode/sourcehub'] = appErr('watch_failed', {}, 'watch D:\\mashicode\\SourceHub: Access is denied.')
function emitEarlyWatchError() {
  for (const [repoId, error] of Object.entries(watchErrors)) emit('watch:error', { repoId, error })
}
let checkoutTimer: { timer: ReturnType<typeof setTimeout>; reject: (e: string) => void } | null = null

const log = [
  { hash: 'ed11d0c5a1f0000000000000000000000000000', shortHash: 'ed11d0c', parents: ['5a1670c'], author: 'Dev', email: 'dev@example.com', time: now - 90, subject: 'feat: frameless window, language setting, open in explorer/terminal; i18n core', body: '', refs: ['HEAD -> main', 'origin/main'] },
  { hash: '5a1670c000000000000000000000000000000000', shortHash: '5a1670c', parents: ['3b42ced'], author: 'Dev', email: 'dev@example.com', time: now - 2 * 3600, subject: 'fix: review findings — explicit push refspecs, nested-repo discard guard', body: '', refs: [] },
  { hash: '3b42ced000000000000000000000000000000000', shortHash: '3b42ced', parents: ['9e234ff'], author: 'Dev', email: 'dev@example.com', time: now - 86400 - 7200, subject: 'feat(ui): app shell, local changes with commit box, diff viewer, history', body: '', refs: ['tag: v0.2.0'] },
  { hash: '9e234ff000000000000000000000000000000000', shortHash: '9e234ff', parents: ['b1b3e2a'], author: 'Dev', email: 'dev@example.com', time: now - 9 * 86400, subject: 'feat: git backend (status/stage/discard, commit/log/diff/branches)', body: '', refs: [] },
]

const App = {
  GitInfo: () => delay(q.has('nogit')
    ? { ok: false, version: '', error: appErr('git_not_found', {}, 'exec: "git": executable file not found in %PATH%') }
    : { ok: true, version: '2.47.1', error: '' }),
  PickFolder: () => delay('D:\\work\\web-portal'),
  OpenRepo: (p: string) => {
    const key = Object.keys(repos).find((k) => repos[k].root.toLowerCase() === p.toLowerCase())
    if (!key) return reject('not_repo', { path: p })
    return delay(clone(repos[key]))
  },
  // ?watcherror: the first repo's watcher fails at once, i.e. before the UI registered the tab
  // (the event arrives early; the stored health is also returned by WatchStatus).
  WatchStatus: (id: string) => delay(watchErrors[id] ?? ''),
  OpenRepoAs: (p: string) => App.OpenRepo(p),
  CloseRepo: () => delay(undefined),
  RestoreTabs: () => (emitEarlyWatchError(), delay(q.has('welcome') ? [] : [clone(repos['d:/mashicode/sourcehub']), clone(repos['d:/work/web-portal']), clone(repos['d:/work/new-thing']), clone(repos[SVN_ID])])),
  RecentRepos: () => delay([
    { path: 'D:\\mashicode\\SourceHub', name: 'SourceHub', kind: 'git', openedAt: now - 120 },
    { path: 'D:\\work\\web-portal', name: 'web-portal', kind: 'git', openedAt: now - 3 * 3600 },
    { path: 'D:\\work\\new-thing', name: 'new-thing', kind: 'git', openedAt: now - 86400 - 3600 },
    { path: 'D:\\work\\legacy-svn', name: 'legacy-svn', kind: 'svn', openedAt: now - 2 * 86400 },
    { path: 'C:\\Users\\dev\\Projects\\thư viện tiện ích', name: 'thư viện tiện ích', kind: 'git', openedAt: now - 12 * 86400 },
  ]),
  GetSettings: () => delay({ recent: [], openTabs: [], kindChoice: {}, theme, language }),
  SetTheme: (t: string) => { theme = t; return delay(undefined) },
  SetLanguage: (l: string) => { language = l; return delay(undefined) },
  OpenInExplorer: (id: string) => { console.info('[mock] explorer', id); return delay(undefined) },
  OpenInTerminal: (id: string) => { console.info('[mock] terminal', id); return delay(undefined) },
  Status: (id: string) => (statuses[id] ? delay(clone(statuses[id])) : reject('repo_not_open')),
  Branches: (id: string) => delay(clone(branches[id] ?? [])),
  Stage: (id: string) => { changed(id, false); return delay(undefined) },
  Unstage: (id: string) => { changed(id, false); return delay(undefined) },
  Discard: (id: string) => { changed(id, false); return delay(undefined) },
  Commit: (id: string, message: string) => {
    if (!message.trim()) return reject('empty_commit_message')
    // ?commitunsafe: an SVN commit runs ~1.5s, then fails on the first marked row (unsafe folder).
    if (q.has('commitunsafe') && repos[id]?.kind === 'svn') {
      const path = statuses[id]?.staged?.[0]?.path ?? ''
      return new Promise((_, rej) => setTimeout(() => rej(appErr('svn_commit_unsafe_dir', { path })), 1500))
    }
    changed(id, true)
    return delay(undefined)
  },
  HeadMessage: () => delay(''),
  Log: (id: string, lq: { skip: number; limit: number }) => delay(id === 'd:/mashicode/sourcehub' && lq.skip === 0 ? clone(log) : []),
  CommitFiles: () => delay([fc('frontend/src/lib/i18n/messages.ts', 'modified', false), fc('internal/app/app.go', 'modified', false)]),
  FileDiff: (_id: string, r: any) =>
    delay({
      path: r.path,
      old: Array.from({ length: 40 }, (_, i) => `line ${i + 1}`).join('\n'),
      new: Array.from({ length: 40 }, (_, i) => (i === 20 ? 'line 21 changed' : `line ${i + 1}`)).join('\n'),
      binary: false,
      tooLarge: false,
    }),
  StartFetch: (id: string) => startOp(id, 'fetch'),
  StartPull: (id: string) => startOp(id, 'pull'),
  StartPush: (id: string) => startOp(id, 'push'),
  // SVN
  SVNInfo: () => delay(q.has('nosvn')
    ? { ok: false, version: '', error: appErr('svn_not_found', {}, 'exec: "svn": executable file not found in %PATH%') }
    : { ok: true, version: '1.14.3', error: '' }),
  SetCredentials: (_id: string, user: string) => {
    console.info('[mock] credentials set for', user) // never log the password
    svnAuthed = true
    return delay(undefined, 200)
  },
  Resolve: (id: string, paths: string[]) => {
    const s = statuses[id]
    if (s) for (const f of s.unstaged) if (paths.includes(f.path) && f.kind === 'conflicted') f.kind = 'modified'
    changed(id, false)
    return delay(undefined)
  },
  Cleanup: (id: string) => { changed(id, false); return delay(undefined, 400) },
  Checkout: (url: string, dir: string) => {
    if (!/^(https?|svn(\+ssh)?|file):\/\//i.test(url)) return reject('svn_invalid_url', { url })
    if (Object.values(repos).some((r) => r.root.toLowerCase() === dir.toLowerCase())) return reject('checkout_dir_not_empty', { dir })
    return new Promise((resolve, rejectP) => {
      const timer = setTimeout(() => {
        checkoutTimer = null
        const name = dir.split(/[\\/]/).filter(Boolean).pop() || 'checkout'
        const id = dir.toLowerCase().replace(/\\/g, '/')
        repos[id] = { id, name, root: dir, kind: 'svn', capabilities: svnCaps }
        statuses[id] = { branch: 'trunk', upstream: '', headShort: 'r42', detached: false, noCommits: false, ahead: 0, behind: 0, staged: [], unstaged: [] }
        branches[id] = [br('trunk', { current: true })]
        resolve(clone(repos[id]))
      }, 1500)
      checkoutTimer = { timer, reject: rejectP }
    })
  },
  CancelCheckout: () => {
    if (checkoutTimer) {
      clearTimeout(checkoutTimer.timer)
      checkoutTimer.reject('canceled')
      checkoutTimer = null
    }
    return delay(undefined)
  },
  CancelOp: (opId: string) => {
    for (const [repoId, op] of running) if (op.opId === opId) finishOp(repoId, op.kind, opId, 'canceled')
    return delay(undefined)
  },
}

// ?bigrepo (frontend perf e2e, frontend/e2e/perf.spec.ts): the SourceHub tab gets 5,000 unstaged
// files, a 10,000-commit history served in pages, and 5,000-line diffs (a change every 25 lines).
if (q.has('bigrepo')) {
  const id = 'd:/mashicode/sourcehub'
  const kinds = ['modified', 'untracked', 'added', 'deleted']
  statuses[id].unstaged = Array.from({ length: 5000 }, (_, i) => fc(`src/module${String(i % 50).padStart(2, '0')}/file${String(i).padStart(4, '0')}.ts`, kinds[i % 4], false))
  const total = 10000
  const hex = (n: number) => n.toString(16).padStart(8, '0')
  const baseLog = App.Log
  App.Log = (rid: string, lq: { skip: number; limit: number }) => {
    if (rid !== id) return baseLog(rid, lq)
    const n = Math.max(0, Math.min(lq.limit, total - lq.skip))
    return delay(Array.from({ length: n }, (_, k) => {
      const i = lq.skip + k
      return { hash: hex(total - i).repeat(5), shortHash: hex(total - i).slice(1), parents: [hex(total - i - 1).repeat(5)], author: `Dev ${i % 7}`, email: 'dev@example.com',
        time: now - i * 600, subject: `change ${total - i}: generated commit for scrolling`, body: '', refs: i === 0 ? ['HEAD -> main', 'origin/main'] : [] }
    }))
  }
  const lines = (changed: string) => Array.from({ length: 5000 }, (_, i) =>
    changed && i % 25 === 0 ? `  const value${i} = compute(${i}) // changed in ${changed}` : `  const value${i} = compute(${i - 1}) + ${i % 97}`).join('\n')
  App.FileDiff = (_id: string, r: any) => delay({ path: r.path, old: lines(''), new: lines(r.path), binary: false, tooLarge: false })
}

const w = window as any
w.go = { app: { App } }
w.runtime = {
  EventsOnMultiple: (name: string, cb: (data: unknown) => void, max: number) => {
    let left = max
    const set = listeners.get(name) ?? new Set()
    listeners.set(name, set)
    const wrapped = (data: unknown) => {
      cb(data)
      if (left > 0 && --left === 0) set.delete(wrapped)
    }
    set.add(wrapped)
    return () => set.delete(wrapped)
  },
  WindowMinimise: () => {},
  WindowToggleMaximise: () => {},
  WindowIsMaximised: () => Promise.resolve(false),
  WindowSetTitle: (t: string) => { document.title = t },
  WindowFullscreen: () => {},
  WindowUnfullscreen: () => {},
  WindowIsFullscreen: () => Promise.resolve(false),
  Quit: () => console.info('[mock] quit'),
  EventsOn: (name: string, cb: (data: unknown) => void) => w.runtime.EventsOnMultiple(name, cb, -1),
  EventsOff: (...names: string[]) => names.forEach((n) => listeners.delete(n)),
  EventsEmit: () => {},
  BrowserOpenURL: (u: string) => console.info('[mock] open', u),
}
console.info('[dev-mock] fake Wails backend installed')
export {}
