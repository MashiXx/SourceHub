// Dev-only fake Wails backend so the UI can run in a plain browser (`npx vite`).
// Loaded from main.ts only when import.meta.env.DEV && !window.go.
// Query params: ?welcome (no restored tabs), ?nogit (git missing), ?theme=light|dark|system, ?lang=vi|en
const q = new URLSearchParams(location.search)
const now = Math.floor(Date.now() / 1000)
const caps = { staging: true, stash: true, rebase: true }

const repos: Record<string, any> = {
  'd:/mashicode/sourcehub': { id: 'd:/mashicode/sourcehub', name: 'SourceHub', root: 'D:\\mashicode\\SourceHub', kind: 'git', capabilities: caps },
  'd:/work/web-portal': { id: 'd:/work/web-portal', name: 'web-portal', root: 'D:\\work\\web-portal', kind: 'git', capabilities: caps },
  'd:/work/new-thing': { id: 'd:/work/new-thing', name: 'new-thing', root: 'D:\\work\\new-thing', kind: 'git', capabilities: caps },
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
}

let theme = q.get('theme') || 'system'
let language = q.get('lang') === 'en' ? 'en' : 'vi'
const delay = <T>(v: T, ms = 30) => new Promise<T>((r) => setTimeout(() => r(v), ms))
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v))

const log = [
  { hash: 'ed11d0c5a1f0000000000000000000000000000', shortHash: 'ed11d0c', parents: ['5a1670c'], author: 'Dev', email: 'dev@example.com', time: now - 90, subject: 'feat: frameless window, language setting, open in explorer/terminal; i18n core', body: '', refs: ['HEAD -> main', 'origin/main'] },
  { hash: '5a1670c000000000000000000000000000000000', shortHash: '5a1670c', parents: ['3b42ced'], author: 'Dev', email: 'dev@example.com', time: now - 2 * 3600, subject: 'fix: review findings — explicit push refspecs, nested-repo discard guard', body: '', refs: [] },
  { hash: '3b42ced000000000000000000000000000000000', shortHash: '3b42ced', parents: ['9e234ff'], author: 'Dev', email: 'dev@example.com', time: now - 86400 - 7200, subject: 'feat(ui): app shell, local changes with commit box, diff viewer, history', body: '', refs: ['tag: v0.2.0'] },
  { hash: '9e234ff000000000000000000000000000000000', shortHash: '9e234ff', parents: ['b1b3e2a'], author: 'Dev', email: 'dev@example.com', time: now - 9 * 86400, subject: 'feat: git backend (status/stage/discard, commit/log/diff/branches)', body: '', refs: [] },
]

const App = {
  GitInfo: () => delay(q.has('nogit')
    ? { ok: false, version: '', error: 'không tìm thấy git. Hãy cài Git ≥ 2.30 từ https://git-scm.com/download/win' }
    : { ok: true, version: '2.47.1', error: '' }),
  PickFolder: () => delay('D:\\work\\web-portal'),
  OpenRepo: (p: string) => {
    const key = Object.keys(repos).find((k) => repos[k].root.toLowerCase() === p.toLowerCase())
    return key ? delay(clone(repos[key])) : Promise.reject('Thư mục này không phải repo Git')
  },
  OpenRepoAs: (p: string) => App.OpenRepo(p),
  CloseRepo: () => delay(undefined),
  RestoreTabs: () => delay(q.has('welcome') ? [] : [clone(repos['d:/mashicode/sourcehub']), clone(repos['d:/work/web-portal']), clone(repos['d:/work/new-thing'])]),
  RecentRepos: () => delay([
    { path: 'D:\\mashicode\\SourceHub', name: 'SourceHub', kind: 'git', openedAt: now - 120 },
    { path: 'D:\\work\\web-portal', name: 'web-portal', kind: 'git', openedAt: now - 3 * 3600 },
    { path: 'D:\\work\\new-thing', name: 'new-thing', kind: 'git', openedAt: now - 86400 - 3600 },
    { path: 'C:\\Users\\dev\\Projects\\thư viện tiện ích', name: 'thư viện tiện ích', kind: 'git', openedAt: now - 12 * 86400 },
  ]),
  GetSettings: () => delay({ recent: [], openTabs: [], kindChoice: {}, theme, language }),
  SetTheme: (t: string) => { theme = t; return delay(undefined) },
  SetLanguage: (l: string) => { language = l; return delay(undefined) },
  OpenInExplorer: (id: string) => { console.info('[mock] explorer', id); return delay(undefined) },
  OpenInTerminal: (id: string) => { console.info('[mock] terminal', id); return delay(undefined) },
  Status: (id: string) => (statuses[id] ? delay(clone(statuses[id])) : Promise.reject('unknown repo')),
  Branches: (id: string) => delay(clone(branches[id] ?? [])),
  Stage: () => delay(undefined),
  Unstage: () => delay(undefined),
  Discard: () => delay(undefined),
  Commit: () => delay(undefined),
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
  StartFetch: () => delay('op1'),
  StartPull: () => delay('op2'),
  StartPush: () => delay('op3'),
  CancelOp: () => delay(undefined),
}

const w = window as any
w.go = { app: { App } }
w.runtime = {
  EventsOnMultiple: () => () => {},
  WindowMinimise: () => {},
  WindowToggleMaximise: () => {},
  WindowIsMaximised: () => Promise.resolve(false),
  WindowSetTitle: (t: string) => { document.title = t },
  WindowFullscreen: () => {},
  WindowUnfullscreen: () => {},
  WindowIsFullscreen: () => Promise.resolve(false),
  Quit: () => console.info('[mock] quit'),
  EventsOn: () => () => {},
  EventsOff: () => {},
  EventsEmit: () => {},
  BrowserOpenURL: (u: string) => console.info('[mock] open', u),
}
console.info('[dev-mock] fake Wails backend installed')
export {}
