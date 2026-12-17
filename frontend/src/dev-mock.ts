// Dev-only fake Wails backend so the UI can run in a plain browser (`npx vite`).
// Loaded from main.ts only when import.meta.env.DEV && !window.go.
// Query params: ?welcome (no restored tabs), ?nogit (git missing), ?theme=light|dark|system, ?lang=vi|en,
// ?os=darwin|linux (simulated platform; default windows),
// ?watcherror (watch:error for the first tab), ?opfail (fetch/pull/push end with a structured error),
// ?commitunsafe (an SVN commit fails with svn_commit_unsafe_dir on the first marked row),
// ?nosvn (svn missing: Checkout shows the error), ?nosvnauth (the SVN repo's first Update no longer fails with svn_auth_required).
// ?slowstage (Stage/Unstage take 1.5s; calls counted in window.__mock.stageCalls), ?diffail (FileDiff fails while
// window.__mock.diffFail is true), ?discardchanged (DiscardChecked fails with changed_since_confirm),
// ?oldsvn (svn 1.9: password on the command line), ?watchdegraded (first tab: linked git dir not watched),
// ?watchstatusfail (WatchStatus itself fails), ?signindelay=<ms> (SetCredentials latency),
// ?linechanged (StageLines/DiscardLines fail with content_changed), ?notutf8 (every FileDiff is flagged not UTF-8), ?dirtycheckout (CheckoutBranch fails with checkout_would_overwrite), ?dirtypull (Pull fails with pull_would_overwrite until stashed), ?corruptsettings (startup notice: settings moved to a backup), ?commitneedschildren (SVN commit needs unmarked rows),
// ?incoming (the SourceHub remote has a commit not fetched yet: RemoteHeads differs from the tracking ref until a fetch/pull), ?incomingfail (RemoteHeads fails, as offline),
// ?mergeconflict (the SourceHub tab starts with a merge stopped on conflicts),
// ?blamefiles (the SourceHub tab lists a .png and a latin1.txt row), ?bigblame (Blame of any .ts file returns 6,000 lines). Blame of *.png / latin1.txt / new tracked files fails like the backend (binary / not UTF-8 / untracked).
// ?gitextras: the SourceHub repo has two submodules (one not initialised), a linked worktree and Git LFS with a tracked pattern, and origin has a separate push URL; without it there are none (the sidebar shows no such sections). ?lfsmissing: git-lfs is not installed. ?wtdirty: removing the linked worktree first fails with worktree_dirty. Calls are logged in window.__mock.extraCalls.
// ?consoleflood: the SVN repo's Update streams 20 000 console lines (instead of 11 files of the mock explorer tree) in 50 ms batches, like the backend.
// Project explorer: ExplorerTree/ExplorerRemote/ExplorerLastCommits answer for every tab (Git tab: all Git states, SVN tab: all SVN states, revisions,
// authors and a lock); ?bigtree (or ?bigexplorer) adds 10 000 generated files to the SourceHub tab. ExplorerPrefs / SetExplorerPrefs keep the
// per-repo preferences in memory (?explorerprefs=<json> preloads the SourceHub tab's). Calls are logged in window.__mock.explorerCalls
// (RevealPath / OpenPath too; OpenPath of a file outside the backend's allowlist fails with open_refused like the backend).
// ?browserfail (SVNList of /trunk/docs fails with a network error until window.__mock.browserOk is set), ?graphfail (SVNRevisionGraph fails once).
// Project list: kept in localStorage (sh.mock.projects) so it survives a reload; seeded from the recent list (its
// "thư viện tiện ích" folder does not exist: a missing project). ?nav=list starts in list navigation;
// ?manyprojects adds eight more git repos (proj-01 … proj-08); window.__mock.pickFolder overrides PickFolder's answer.
// Dock layouts (LayoutsLoad/LayoutSave*): kept in localStorage (sh.mock.layouts) so a reload restores the layout;
// ?layout=<json> preloads the current layout (?layout=broken: malformed JSON); ?layoutsbackup: the first LayoutsLoad reports
// a corrupt layouts.json moved to a backup; calls are counted in window.__mock.layoutSaves.
// Errors follow the backend contract: known errors are JSON {"code","params","detail"} (internal/apperr).
import { mockDiffs, mockExplorerRemote, mockExplorerTree } from './dev-mock-data'
import { layoutName as sharedLayoutName } from './lib/dock/layouts'

const q = new URLSearchParams(location.search)
const now = Math.floor(Date.now() / 1000)
const caps = { staging: true, stash: true, rebase: true, virtualStaging: false, amend: true, push: true, fetch: true, branches: true, branchOps: true, tags: true, cleanup: false, resolve: false, lineStaging: true, historyEdit: true, interactiveRebase: true, conflicts3: true, blame: true, fileHistory: true, fileOps: true, updateToRev: false, ignore: true, svnBranch: false, svnMerge: false, locks: false, changelists: false, properties: false, repoBrowser: false, explorer: true, explorerLastCommits: true }
const svnCaps = { staging: true, stash: false, rebase: false, virtualStaging: true, amend: false, push: false, fetch: true, branches: true, branchOps: false, tags: false, cleanup: true, resolve: true, lineStaging: false, historyEdit: false, interactiveRebase: false, conflicts3: true, blame: true, fileHistory: true, fileOps: true, updateToRev: true, ignore: true, svnBranch: true, svnMerge: true, locks: true, changelists: true, properties: true, repoBrowser: true, explorer: true, explorerLastCommits: false }
const SVN_ID = 'd:/work/legacy-svn'
/** OpenPath's allowlist: the same list as internal/app SafeOpenExts (a Go test keeps them in step). */
const OPEN_SAFE_EXTS = 'png jpg jpeg gif bmp webp svg ico tif tiff pdf txt md markdown log csv tsv rtf docx xlsx pptx odt ods odp json xml yml yaml toml ini cfg conf properties ts tsx java c h cpp hpp cc cs go rs kt swift css scss less sass svelte vue sql gradle proto'
const OPEN_SAFE = new Set(OPEN_SAFE_EXTS.split(/\s+/))
/** ExplorerPrefs per repo id (the backend keeps them in settings.json). */
const explorerPrefs: Record<string, string> = q.get('explorerprefs') ? { 'd:/mashicode/sourcehub': q.get('explorerprefs')! } : {}

const repos: Record<string, any> = {
  'd:/mashicode/sourcehub': { id: 'd:/mashicode/sourcehub', name: 'SourceHub', root: 'D:\\mashicode\\SourceHub', kind: 'git', capabilities: caps },
  'd:/work/web-portal': { id: 'd:/work/web-portal', name: 'web-portal', root: 'D:\\work\\web-portal', kind: 'git', capabilities: caps },
  'd:/work/new-thing': { id: 'd:/work/new-thing', name: 'new-thing', root: 'D:\\work\\new-thing', kind: 'git', capabilities: caps },
  [SVN_ID]: { id: SVN_ID, name: 'legacy-svn', root: 'D:\\work\\legacy-svn', kind: 'svn', capabilities: svnCaps },
}

const IMG_OLD = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAEAAAAAwCAIAAAAuKetIAAAAYklEQVR4nO3PQQkAMAzAwKqr9smaiD2OQSACLnN2v264oAEtaEALGtCCBrSgAS1oQAsa0IIGtKABLWhACxrQgga0oAEtaEALGtCCBrSgAS1oQAsa0IIGtKABLWhACxrQgscuowvw4gxnR1AAAAAASUVORK5CYII='
const IMG_NEW = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAeklEQVR4nO3QMQ0AIADAMIShBHVIxQEPBzuaTMDSMffSpfH9IB4gQIAAAQoHCBAgQIDCAQIECBCgcIAAAQIEKBwgQIAAAQoHCBAgQIDCAQIECBCgcIAAAQIEKBwgQIAAAQoHCBAgQIDCAQIECBCgcIAAAQIEKBwgQG8d/+QRtPJ06KMAAAAASUVORK5CYII='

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
    locks: [],
  },
}
// ?svnext: the SVN repo has a changelist, a lock of its own and one held by someone else.
if (q.has('svnext')) {
  const s = statuses[SVN_ID]
  s.unstaged.push({ ...fc('src/util.c', 'modified', false), changelist: 'refactor' }, { ...fc('src/util.h', 'modified', false), changelist: 'refactor' })
  s.staged[0].lockOwner = 'you'
  s.locks = [{ path: 'src/main.c', owner: 'you', mine: true }, { path: 'assets/logo.psd', owner: 'alice', mine: false }]
}
const svnProps: Record<string, Record<string, string>> = { 'src/main.c': { 'svn:eol-style': 'native', 'svn:binary-demo': 'caf\uFFFD' }, '': { 'svn:ignore': '*.o\nbuild\n' } }
const svnRepoUrl = 'https://svn.example.com/repo'
const svnFiles = (id: string) => [...(statuses[id]?.staged ?? []), ...(statuses[id]?.unstaged ?? [])]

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

// Test hooks (e2e): toggled/read from the page.
// Stash stack per git repo, newest first. ?stashconflict: applying/popping fails with stash_conflict (stash kept).
const mkStash = (hash: string, message: string, branch: string, ageH: number) => ({ ref: '', index: 0, hash, message, branch, time: Math.floor(Date.now() / 1000) - ageH * 3600 })
const stashes: Record<string, any[]> = {
  'd:/mashicode/sourcehub': [
    mkStash('5a1c9e07d3b24f6a8c0e1b2d3f4a5b6c7d8e9f01', 'WIP: stash dialog', 'feat/complete-roadmap', 2),
    mkStash('9b2d8f16e4c35a7b9d1f2c3e4a5b6c7d8e9f0a12', 'experiment with graph colors', 'main', 30),
  ],
}
const stashRefs = (id: string) => (stashes[id] ??= []).forEach((s, i) => { s.index = i; s.ref = `stash@{${i}}` })
for (const id of Object.keys(stashes)) stashRefs(id)
const SRC = 'd:/mashicode/sourcehub'
const SUB_ID = 'd:/mashicode/sourcehub/libs/ui-kit'
const WT_ID = 'd:/work/sourcehub-hotfix'
const gitExtras = q.has('gitextras')
if (gitExtras) {
  repos[SUB_ID] = { id: SUB_ID, name: 'ui-kit', root: 'D:\\mashicode\\SourceHub\\libs\\ui-kit', kind: 'git', capabilities: caps }
  repos[WT_ID] = { id: WT_ID, name: 'sourcehub-hotfix', root: 'D:\\work\\sourcehub-hotfix', kind: 'git', capabilities: caps }
  for (const id of [SUB_ID, WT_ID]) {
    statuses[id] = JSON.parse(JSON.stringify(statuses['d:/work/new-thing']))
    branches[id] = []
  }
}
const submodules: Record<string, any[]> = gitExtras
  ? { [SRC]: [
      { path: 'libs/ui-kit', absPath: 'D:\\mashicode\\SourceHub\\libs\\ui-kit', hash: '3f2a9c1d7e5b4a6c8d0e1f2a3b4c5d6e7f8a9b0c', state: 'modified', describe: 'v2.1.0-3-g3f2a9c1' },
      { path: 'vendor/protocol', absPath: 'D:\\mashicode\\SourceHub\\vendor\\protocol', hash: '8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b', state: 'uninitialized', describe: '' },
    ] }
  : {}
const worktrees: Record<string, any[]> = {
  [SRC]: [
    { path: 'D:/mashicode/SourceHub', head: 'b1b3e2a', branch: 'main', main: true, detached: false, bare: false, locked: false, prunable: false },
    ...(gitExtras ? [{ path: 'D:/work/sourcehub-hotfix', head: 'c4d5e6f', branch: 'hotfix/crash', main: false, detached: false, bare: false, locked: false, prunable: false }] : []),
  ],
}
const remotes: Record<string, any[]> = {
  [SRC]: [
    { name: 'origin', fetchUrl: 'https://github.com/example/sourcehub.git', pushUrl: gitExtras ? 'ssh://git@github.com/example/sourcehub.git' : 'https://github.com/example/sourcehub.git' },
    { name: 'upstream', fetchUrl: 'https://github.com/upstream/sourcehub.git', pushUrl: 'https://github.com/upstream/sourcehub.git' },
  ],
  'd:/work/web-portal': [{ name: 'origin', fetchUrl: 'https://example.com/web-portal.git', pushUrl: 'https://example.com/web-portal.git' }],
}
const lfsState: Record<string, { installed: boolean; tracked: string[]; files: number }> = {
  [SRC]: { installed: gitExtras && !q.has('lfsmissing'), tracked: gitExtras ? ['*.psd'] : [], files: gitExtras ? 3 : 0 },
}
// ?syncpullonly (first repo: behind 1, ahead 0) / ?syncnoop (in sync): Synchronize's other paths.
if (q.has('syncpullonly') || q.has('syncnoop')) Object.assign(statuses['d:/mashicode/sourcehub'], { ahead: 0, behind: q.has('syncnoop') ? 0 : 1 })
const mock = { pickFolder: null as string | null, historyCalls: [] as string[], rebaseCalls: [] as { base: string; items: any[] }[], stashStaleDone: false, fetchedIncoming: false, dirtyStashed: false, tagPushes: [] as { id: string; name: string; del: boolean }[], stageCalls: 0, diffFail: q.has('diffail'), discardCalls: 0, credentials: [] as { id: string; generation: number; user: string }[], lineCalls: [] as { kind: string; id: string; path: string; expected: string; content: string }[], conflictCalls: [] as any[], svnCalls: [] as { kind: string; id: string; [k: string]: any }[], fileCalls: [] as { kind: string; id: string; paths?: string[]; from?: string; to?: string; keepLocal?: boolean; rev?: string }[], extraCalls: [] as { kind: string; id: string; [k: string]: any }[], explorerCalls: [] as { kind: string; id: string; [k: string]: any }[], layoutSaves: 0 }
;(window as any).__mock = mock

let theme = q.get('theme') || 'system'
let language = q.get('lang') === 'vi' ? 'vi' : 'en'
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v))
const delay = <T>(v: T, ms = 30) => new Promise<T>((r) => setTimeout(() => r(v), ms))
const appErr = (code: string, params: Record<string, unknown> = {}, detail = '') => JSON.stringify({ code, params, detail })
const reject = (code: string, params: Record<string, unknown> = {}, detail = '') => Promise.reject(appErr(code, params, detail))

// Minimal Wails event bus so op:* / repo:changed / watch:error reach the UI.
// RepoInfo.generation: a new value on every open of a repo id (like the backend).
let genSeq = 0
const gens: Record<string, number> = {}
const openInfo = (key: string) => {
  gens[key] ??= ++genSeq
  return { ...clone(repos[key]), generation: gens[key] }
}

const listeners = new Map<string, Set<(data: unknown) => void>>()
const emit = (name: string, data: unknown) => listeners.get(name)?.forEach((cb) => cb(data))
// Tests: window.__mockEmit('repo:changed', { repoId, refs: false }) simulates a file-watcher event.
;(window as any).__mockEmit = emit
const changed = (repoId: string, refs: boolean) => setTimeout(() => emit('repo:changed', { repoId, refs }), 10)

// One remote op per repo, like the backend: a second Start* returns "".
let opSeq = 0
const running = new Map<string, { opId: string; kind: string }>() // repoId → active op
const opTimers = new Map<string, ReturnType<typeof setTimeout>[]>()
function startOp(repoId: string, kind: 'fetch' | 'pull' | 'push' | 'update' | 'switch' | 'merge' | 'submodule' | 'lfs'): Promise<string> {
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
    consoleProc(repoId, 'svn update --non-interactive', 'write', true, [], { ms: 350, code: 1 })
    setTimeout(() => finishOp(repoId, kind, opId, appErr('svn_auth_required', { url }, `svn: E170013: Unable to connect to a repository at URL '${url}'`)), 400)
    return delay(opId)
  }
  if (kind === 'pull' && q.has('dirtypull') && !mock.dirtyStashed) {
    // ?dirtypull: the working tree is dirty until it is stashed (then the pull goes through).
    setTimeout(() => finishOp(repoId, kind, opId, appErr('pull_would_overwrite')), 100)
    return delay(opId)
  }
  consoleForOp(repoId, kind, q.has('opfail'))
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
  const st = statuses[repoId]
  if (!error && kind === 'pull' && st && repos[repoId]?.kind === 'git' && (st.behind > 0 || (q.has('incoming') && !mock.fetchedIncoming))) {
    // A Git pull that brings commits: merged in, so HEAD moves and nothing is behind any more.
    st.behind = 0
    st.headShort = 'c0ffee1'
  }
  if (!error && (kind === 'fetch' || kind === 'pull')) mock.fetchedIncoming = true
  if (!error && kind === 'switch' && statuses[repoId]) statuses[repoId].branch = mock.svnCalls.filter((c) => c.kind === 'switch').pop()?.url?.split('/').pop() ?? statuses[repoId].branch
  if (!error && (kind === 'pull' || kind === 'update') && statuses[repoId] && repos[repoId]?.kind === 'svn') statuses[repoId].behind = 0
  emit('op:done', { opId, repoId, kind, error })
  changed(repoId, true)
}
// Console (console:lines + ConsoleHistory/ConsoleClear): the backend's ring of command lines, faked.
// Lines are emitted in batches at most every 50 ms like the backend (one batch may carry thousands).
const consoleRing: any[] = []
let conSeq = 0
let conProc = 0
function consoleEmit(lines: any[]) {
  consoleRing.push(...lines)
  if (consoleRing.length > 5000) consoleRing.splice(0, consoleRing.length - 5000)
  emit('console:lines', lines)
}
function consoleProc(repoId: string, text: string, cls: 'write' | 'network' | 'read', user: boolean, out: string[], o: { ms?: number; code?: number } = {}) {
  const proc = ++conProc
  const ms = o.ms ?? 0
  const line = (kind: string, t = '', extra: object = {}) => ({ seq: ++conSeq, proc, repoId, kind, text: t, class: cls, user, code: 0, millis: 0, time: Date.now(), ...extra })
  consoleEmit([line('cmd', text)])
  const batches = Math.max(1, Math.floor(ms / 50))
  const per = Math.ceil(out.length / batches)
  for (let b = 0; b < batches && b * per < out.length; b++) {
    const chunk = out.slice(b * per, (b + 1) * per)
    setTimeout(() => consoleEmit(chunk.map((t) => line('out', t))), ms ? 50 * (b + 1) : 0)
  }
  setTimeout(() => consoleEmit([line('exit', '', { code: o.code ?? 0, millis: ms })]), ms + 50)
}
// The default stream names files of the SVN tab's mock explorer tree (svnSpecs / mockExplorerRemote.svn),
// so a click on a console file line selects it in the explorer; ?consoleflood generates its 20 000 paths.
const SVN_UPDATE_FILES = [
  'U    src/util.c', 'A    docs/CHANGES.txt', 'D    assets/logo.psd', 'C    src/config.h', 'G    src/main.c', 'U    src/util.h',
  'U    docs/README.txt', 'U    docs/manual.doc', ' U   Makefile', 'A    assets/tệp mới.bmp', 'U    src/renamed.c',
]
function svnUpdateLines(): string[] {
  const out = ["Updating '.':"]
  if (q.has('consoleflood')) {
    const codes = ['U', 'A', 'D', 'C', 'G', 'U', 'U', 'A']
    for (let i = 0; i < 20000; i++) out.push(`${codes[i % codes.length]}    src/module${i % 7}/file${String(i).padStart(5, '0')}.c`)
  } else out.push(...SVN_UPDATE_FILES)
  out.push('Updated to revision 1289.')
  return out
}
function consoleForOp(repoId: string, kind: string, failed: boolean) {
  if (repos[repoId]?.kind === 'svn') {
    const cmd = kind === 'pull' || kind === 'update' ? 'svn update --non-interactive' : `svn ${kind} --non-interactive`
    consoleProc(repoId, cmd, 'write', true, svnUpdateLines(), { ms: 1000, code: failed ? 1 : 0 })
    return
  }
  const progress = ['Enumerating objects: 12, done.', 'Counting objects: 100% (12/12), done.', 'Receiving objects: 100% (8/8), done.']
  const extra = kind === 'pull' ? ['Updating b1b3e2a..c4d5e6f', 'Fast-forward', ' src/b.ts | 4 ++--', ' create mode 100644 src/a.ts', ' 2 files changed, 3 insertions(+), 1 deletion(-)'] : []
  consoleProc(repoId, `git ${kind} origin`, kind === 'fetch' || kind === 'push' ? 'network' : 'write', true, [...progress, ...extra], { ms: 900, code: failed ? 1 : 0 })
}
let svnAuthed = false
const watchErrors: Record<string, string> = {}
if (q.has('watcherror')) watchErrors['d:/mashicode/sourcehub'] = appErr('watch_failed', {}, 'watch D:\\mashicode\\SourceHub: Access is denied.')
if (q.has('watchdegraded'))
  watchErrors['d:/mashicode/sourcehub'] = appErr('watch_degraded', { dir: 'D:\\mashicode\\SourceHub.git\\worktrees\\wt', reason: 'inaccessible' }, 'Access is denied.')
function emitEarlyWatchError() {
  for (const [repoId, error] of Object.entries(watchErrors)) emit('watch:error', { repoId, error })
}
const ghAccount = { login: 'octocat', name: 'The Octocat', avatarUrl: '' }
let ghOn = q.has('ghconnected')
let ghLogin = q.has('ghconnected') || q.has('ghsaved') ? 'octocat' : ''
let ghSSH = false
let ghPending: { timer: ReturnType<typeof setTimeout>; reject: (e: string) => void } | null = null
const ghConnect = () => { ghOn = true; ghLogin = 'octocat' }
const ghState = () => ({ connected: ghOn, account: ghOn ? ghAccount : { login: '', name: '', avatarUrl: '' }, savedLogin: ghLogin })
const ghRepoNames = ['acme/rocket', 'acme/web-portal', 'octocat/hello-world', 'octocat/dotfiles', 'octocat/old-site', 'umbrella/secret-lab']
const ghRepos = Array.from({ length: 60 }, (_, i) => {
  const base = ghRepoNames[i % ghRepoNames.length]
  const fullName = i < ghRepoNames.length ? base : `${base.split('/')[0]}/${base.split('/')[1]}-${i}`
  const [owner, name] = fullName.split('/')
  return {
    fullName, name, owner, description: i % 3 === 0 ? '' : `Description of ${name}`, private: i % 4 === 0, fork: i % 5 === 1, archived: i === 4,
    language: ['Go', 'TypeScript', 'Rust', ''][i % 4], stars: i * 7, updatedAt: now - i * 5000,
    cloneUrl: `https://github.com/${fullName}.git`, sshUrl: `git@github.com:${fullName}.git`, defaultBranch: 'main',
  }
})
let cloneOp: { opId: string; timers: ReturnType<typeof setTimeout>[] } | null = null
let checkoutTimer: { timer: ReturnType<typeof setTimeout>; reject: (e: string) => void } | null = null

const H = (seed: string) => (seed + '0123456789abcdef'.repeat(3)).slice(0, 40)
const commit = (hash: string, parents: string[], author: string, email: string, ago: number, subject: string, body = '', refs: string[] = []) =>
  ({ hash: H(hash), shortHash: hash.slice(0, 7), parents: parents.map(H), author, email, time: now - ago, subject, body, refs })
const log = [
  commit('ed11d0c5a1', ['5a1670c'], 'Trần Minh Anh', 'minhanh@example.com', 90, 'feat(app): watch repositories and track open generations',
    'Each open repository now gets a file watcher (debounced 400 ms) and a generation\nnumber, so stale async calls from a closed tab are rejected.\n\nRefs #142', ['HEAD -> main', 'origin/main']),
  commit('5a1670c', ['3b42ced', 'c8d1f02'], 'Lê Quốc Bảo', 'bao.le@example.com', 2 * 3600, "Merge branch 'feature/diff-viewer'"),
  commit('c8d1f02', ['77a0e19'], 'Emily Carter', 'emily@example.com', 5 * 3600, 'diff: side-by-side view with collapsed unchanged regions', '', ['origin/feature/diff-viewer']),
  commit('3b42ced', ['9e234ff'], 'Trần Minh Anh', 'minhanh@example.com', 86400 + 7200, 'fix(svn): keep the commit selection while status refreshes', '', ['tag: v0.2.0']),
  commit('77a0e19', ['9e234ff'], 'Emily Carter', 'emily@example.com', 2 * 86400, 'refactor(ui): split LocalChanges into list, commit box and diff panes'),
  commit('9e234ff', ['b1b3e2a'], 'Phạm Gia Huy', 'huy.pham@example.com', 3 * 86400 + 3600, 'i18n: Vietnamese and English dictionaries with parity test'),
  commit('b1b3e2a', ['41c9e7d'], 'Lê Quốc Bảo', 'bao.le@example.com', 4 * 86400, 'perf: virtualize file and history lists (10k rows at 60 fps)'),
  commit('41c9e7d', ['0f5ab3c'], 'Nguyễn Thảo Vy', 'vy.nguyen@example.com', 6 * 86400, 'feat(git): fetch, pull and push with live progress and cancel'),
  commit('0f5ab3c', ['8d2e641'], 'Phạm Gia Huy', 'huy.pham@example.com', 8 * 86400, 'build: Wails v2.9, Svelte 5 and Tailwind v4', '', ['tag: v0.1.0']),
  commit('8d2e641', ['e03b7aa'], 'Trần Minh Anh', 'minhanh@example.com', 9 * 86400, 'feat: git backend (status, stage, discard, commit, log, diff, branches)'),
  commit('e03b7aa', [], 'Trần Minh Anh', 'minhanh@example.com', 12 * 86400, 'Initial commit'),
]

// A stopped operation: the status before it, restored by abort/skip (continue keeps the resolution).
const opBackup: Record<string, { staged: any[]; unstaged: any[] }> = {}
function stopOp(id: string, op: string, step: string, conflicted: string[]) {
  const s = statuses[id]
  if (!s) return
  opBackup[id] = clone({ staged: s.staged, unstaged: s.unstaged })
  s.operation = op
  s.operationStep = step
  s.unstaged = [...conflicted.map((p) => fc(p, 'conflicted', false)), ...s.unstaged.filter((f: any) => !conflicted.includes(f.path))]
}
function endOp(id: string, restore: boolean) {
  const s = statuses[id]
  if (!s) return
  const b = opBackup[id]
  delete opBackup[id]
  if (b && restore) { s.staged = b.staged; s.unstaged = b.unstaged }
  else if (b) { s.staged = b.staged; s.unstaged = b.unstaged.filter((f: any) => f.kind !== 'conflicted') }
  s.operation = ''
  s.operationStep = ''
  changed(id, true)
}

/** A conflicted path was resolved: git stages it, svn shows it modified. */
function resolveConflictMock(id: string, path: string) {
  const s = statuses[id]
  if (!s?.unstaged.some((f: any) => f.path === path && f.kind === 'conflicted')) return reject('not_conflicted', { path })
  s.unstaged = s.unstaged.filter((f: any) => !(f.path === path && f.kind === 'conflicted'))
  if (repos[id]?.kind === 'svn') s.unstaged.unshift(fc(path, 'modified', false))
  else s.staged.push(fc(path, 'modified', true))
  changed(id, false)
  return delay(undefined)
}

// ---------------------------------------------------------------- project list
type MockProject = { path: string; name: string; kind: string; group: string; order: number }
type MockGroup = { id: string; name: string; order: number; collapsed: boolean }
if (q.has('manyprojects')) {
  for (let i = 1; i <= 8; i++) {
    const n = `proj-${String(i).padStart(2, '0')}`
    const id = `d:/work/${n}`
    repos[id] = { id, name: n, root: `D:\\work\\${n}`, kind: 'git', capabilities: caps }
    statuses[id] = { ...clone(statuses['d:/work/new-thing']), unstaged: [] }
    branches[id] = []
  }
}
const recentList = [
  { path: 'D:\\mashicode\\SourceHub', name: 'SourceHub', kind: 'git', openedAt: now - 120 },
  { path: 'D:\\work\\web-portal', name: 'web-portal', kind: 'git', openedAt: now - 3 * 3600 },
  { path: 'D:\\work\\new-thing', name: 'new-thing', kind: 'git', openedAt: now - 86400 - 3600 },
  { path: 'D:\\work\\legacy-svn', name: 'legacy-svn', kind: 'svn', openedAt: now - 2 * 86400 },
  ...Object.values(repos)
    .filter((r) => r.id.startsWith('d:/work/proj-'))
    .map((r, i) => ({ path: r.root, name: r.name, kind: 'git', openedAt: now - (3 + i) * 86400 })),
  { path: 'C:\\Users\\dev\\Projects\\thư viện tiện ích', name: 'thư viện tiện ích', kind: 'git', openedAt: now - 12 * 86400 },
]
const keyOf = (p: string) => p.replace(/\\/g, '/').toLowerCase()
const PROJ_KEY = 'sh.mock.projects'
const projState: { nav: string; projects: MockProject[]; groups: MockGroup[] } = (() => {
  let saved: any = null
  try {
    saved = JSON.parse(localStorage.getItem(PROJ_KEY) ?? 'null')
  } catch {
    /* fresh list */
  }
  const st = saved ?? { nav: 'tabs', groups: [], projects: recentList.map((r, i) => ({ path: r.path, name: r.name, kind: r.kind, group: '', order: i })) }
  if (q.get('nav') === 'list' || q.get('nav') === 'tabs') st.nav = q.get('nav')
  return st
})()
function saveProjState() {
  try {
    localStorage.setItem(PROJ_KEY, JSON.stringify(projState))
  } catch {
    /* storage unavailable */
  }
}
const projectsView = () => ({
  nav: projState.nav,
  groups: clone(projState.groups),
  projects: projState.projects.map((p) => ({ ...clone(p), id: keyOf(p.path), missing: !repos[keyOf(p.path)] })),
})
/** Lists an opened repo (unsorted) unless known; true when the list changed. */
function addProject(r: { root: string; name: string; kind: string }): boolean {
  if (projState.projects.some((p) => keyOf(p.path) === keyOf(r.root))) return false
  projState.projects.push({ path: r.root, name: r.name, kind: r.kind, group: '', order: projState.projects.filter((p) => !p.group).length })
  saveProjState()
  return true
}

const LAYOUT_KEY = 'sh.mock.layouts'
let layoutsBackup = q.has('layoutsbackup') ? 'C:\\Users\\dev\\AppData\\Roaming\\SourceHub\\layouts.json.corrupt-20261216.bak' : ''
const layoutState: { current: string; saved: Record<string, string> } = (() => {
  let st: any = null
  try {
    st = JSON.parse(localStorage.getItem(LAYOUT_KEY) ?? 'null')
  } catch {
    /* fresh store */
  }
  st ??= { current: '', saved: {} }
  const pre = q.get('layout')
  if (pre !== null) st.current = pre === 'broken' ? '{"version":1,"dock":{"grid":' : pre
  return st
})()
function saveLayoutState() {
  try {
    localStorage.setItem(LAYOUT_KEY, JSON.stringify(layoutState))
  } catch {
    /* storage unavailable */
  }
}
function layoutCheck(json: string) {
  if (json.length > 256 * 1024) return reject('layout_too_large', { max: '256 KB' })
  try {
    const o = JSON.parse(json)
    if (!o || typeof o !== 'object' || Array.isArray(o)) return reject('invalid_request')
  } catch {
    return reject('invalid_request')
  }
  return null
}
// The backend's name rules (settings.LayoutName), shared with the UI.
const layoutName = sharedLayoutName

const App = {
  LayoutsLoad: () => {
    const backup = layoutsBackup
    layoutsBackup = ''
    return delay({ current: layoutState.current, saved: clone(layoutState.saved), backup }, 0)
  },
  LayoutSaveCurrent: (json: string) => {
    const bad = layoutCheck(json)
    if (bad) return bad
    mock.layoutSaves = (mock.layoutSaves ?? 0) + 1
    layoutState.current = json
    saveLayoutState()
    return delay(undefined, 0)
  },
  LayoutSaveAs: (name: string, json: string, overwrite: boolean) => {
    const n = layoutName(name)
    if (!n) return reject('layout_name_invalid', { max: 60 })
    const bad = layoutCheck(json)
    if (bad) return bad
    if (layoutState.saved[n] !== undefined && !overwrite) return reject('layout_exists', { name: n })
    layoutState.saved[n] = json
    saveLayoutState()
    return delay(undefined, 0)
  },
  LayoutDelete: (name: string) => {
    delete layoutState.saved[name]
    saveLayoutState()
    return delay(undefined, 0)
  },
  LayoutRename: (oldName: string, newName: string) => {
    const n = layoutName(newName)
    if (!n) return reject('layout_name_invalid', { max: 60 })
    if (layoutState.saved[oldName] === undefined) return reject('invalid_request')
    if (n === oldName) return delay(undefined, 0)
    if (layoutState.saved[n] !== undefined) return reject('layout_exists', { name: n })
    layoutState.saved[n] = layoutState.saved[oldName]
    delete layoutState.saved[oldName]
    saveLayoutState()
    return delay(undefined, 0)
  },
  GitInfo: () => delay(q.has('nogit')
    ? { ok: false, version: '', error: appErr('git_not_found', {}, 'exec: "git": executable file not found in %PATH%') }
    : { ok: true, version: '2.47.1', error: '' }),
  PickFolder: () => delay(mock.pickFolder ?? 'D:\\work\\web-portal'),
  OpenRepo: (p: string) => {
    const key = Object.keys(repos).find((k) => repos[k].root.toLowerCase() === p.replace(/\//g, '\\').toLowerCase())
    if (!key) return reject('not_repo', { path: p })
    if (addProject(repos[key])) setTimeout(() => emit('projects:changed', null), 0)
    return delay(openInfo(key))
  },
  // ?watcherror: the first repo's watcher fails at once, i.e. before the UI registered the tab
  // (the event arrives early; the stored health is also returned by WatchStatus).
  WatchStatus: (id: string) => (q.has('watchstatusfail') ? reject('repo_not_open') : delay(watchErrors[id] ?? '')),
  OpenRepoAs: (p: string) => App.OpenRepo(p),
  CloseRepo: (id: string) => {
    delete gens[id]
    return delay(undefined)
  },
  RestoreTabs: () => (emitEarlyWatchError(), delay(q.has('welcome') ? [] : ['d:/mashicode/sourcehub', 'd:/work/web-portal', 'd:/work/new-thing', SVN_ID].map(openInfo))),
  RecentRepos: () => delay(clone(recentList)),
  // ?corruptsettings: the settings file was corrupt and moved to a backup at startup.
  SettingsNotice: () =>
    delay(q.has('corruptsettings') ? { backupPath: 'C:\\Users\\dev\\AppData\\Roaming\\SourceHub\\settings.json.corrupt-20261215T100000Z.bak', readOnly: false, readError: '' } : { backupPath: '', readOnly: false, readError: '' }),
  GetSettings: () => delay({ recent: [], openTabs: [], kindChoice: {}, theme, language, githubLogin: ghLogin, githubSSH: ghSSH, projectNav: projState.nav, projects: clone(projState.projects), groups: clone(projState.groups) }),
  Projects: () => delay(projectsView()),
  SetProjectNav: (nav: string) => {
    if (nav !== 'tabs' && nav !== 'list') return reject('invalid_request')
    projState.nav = nav
    saveProjState()
    return delay(undefined)
  },
  SaveProjects: (ps: MockProject[], gs: MockGroup[]) => {
    if (ps.some((p) => !p.path || (p.kind && p.kind !== 'git' && p.kind !== 'svn'))) return reject('invalid_request')
    const ids = new Set<string>()
    projState.groups = gs.filter((g) => g.id && !ids.has(g.id) && ids.add(g.id)).map((g) => ({ id: g.id, name: g.name, order: g.order, collapsed: !!g.collapsed }))
    const seen = new Set<string>()
    projState.projects = ps
      .filter((p) => !seen.has(keyOf(p.path)) && seen.add(keyOf(p.path)))
      .map((p) => ({ path: p.path, name: p.name, kind: p.kind, group: ids.has(p.group) ? p.group : '', order: p.order }))
    saveProjState()
    return delay(undefined)
  },
  RelocateProject: (oldPath: string, newPath: string) => {
    const r = repos[keyOf(newPath)]
    if (!r) return reject('not_a_repository')
    const p = projState.projects.find((x) => keyOf(x.path) === keyOf(oldPath))
    if (!p) return reject('invalid_request')
    if (p.kind && p.kind !== r.kind) return reject('repo_kind_mismatch')
    projState.projects = projState.projects.filter((x) => x === p || keyOf(x.path) !== keyOf(r.root))
    p.path = r.root
    p.kind = r.kind
    saveProjState()
    return delay(projectsView())
  },
  RevealProject: (path: string) => {
    if (!projState.projects.some((p) => keyOf(p.path) === keyOf(path))) return reject('invalid_request')
    console.info('[mock] reveal', path)
    return delay(undefined)
  },
  SetTheme: (t: string) => { theme = t; return delay(undefined) },
  SetLanguage: (l: string) => { language = l; return delay(undefined) },
  OpenInExplorer: (id: string) => { console.info('[mock] explorer', id); return delay(undefined) },
  OpenInTerminal: (id: string) => { console.info('[mock] terminal', id); return delay(undefined) },
  Status: (id: string) => {
    if (!statuses[id]) return reject('repo_not_open')
    // A background read: only its command and exit line reach the console (like the backend).
    consoleProc(id, repos[id].kind === 'svn' ? 'svn status --xml' : 'git status --porcelain=v2 -z', 'read', false, [])
    return delay(clone(statuses[id]))
  },
  ConsoleHistory: () => delay(clone(consoleRing)),
  ConsoleClear: () => {
    consoleRing.length = 0
    return delay(undefined)
  },
  StashList: (id: string) => (repos[id]?.kind === 'git' ? delay(clone(stashes[id] ?? [])) : reject('unsupported')),
  StashSave: (id: string, message: string) => {
    if (repos[id]?.kind !== 'git') return reject('unsupported')
    const list = (stashes[id] ??= [])
    list.unshift(mkStash(Math.random().toString(16).slice(2).padEnd(40, '0'), message, statuses[id]?.branch ?? 'main', 0))
    mock.dirtyStashed = true
    stashRefs(id)
    changed(id, true)
    return delay(undefined)
  },
  StashApply: (id: string, ref: string, hash: string, pop: boolean) => {
    const list = stashes[id] ?? []
    if (q.has('stashstale') && !mock.stashStaleDone) { mock.stashStaleDone = true; list.shift(); stashRefs(id) }
    if (list.find((s) => s.ref === ref)?.hash !== hash) return reject('stash_changed')
    if (q.has('stashconflict')) return reject('stash_conflict', {}, 'CONFLICT (content): Merge conflict in a.txt')
    if (pop) { list.splice(list.findIndex((s) => s.ref === ref), 1); stashRefs(id) }
    changed(id, pop)
    return delay(undefined)
  },
  StashDrop: (id: string, ref: string, hash: string) => {
    const list = stashes[id] ?? []
    if (list.find((s) => s.ref === ref)?.hash !== hash) return reject('stash_changed')
    list.splice(list.findIndex((s) => s.ref === ref), 1)
    stashRefs(id)
    changed(id, true)
    return delay(undefined)
  },
  StashFiles: () => delay([fc('internal/vcs/git/stash.go', 'modified', false), fc('notes/todo.txt', 'added', false)]),
  Branches: (id: string) => delay(clone(branches[id] ?? [])),
  // Branch & tag management (git repos). `fix/crlf-handling` is "unmerged" (needs force).
  CreateBranch: (id: string, name: string, start: string, checkout: boolean) => {
    const list = branches[id]
    if (!list || repos[id]?.kind !== 'git') return reject('unsupported')
    if (!name || name.startsWith('-') || name.includes('..')) return reject('invalid_ref_name', { name })
    if (list.some((b) => !b.remote && !b.tag && b.name === name)) return reject('ref_exists', { name })
    if (checkout) list.forEach((b) => (b.current = false))
    list.push(br(name, { current: checkout }))
    if (checkout && statuses[id]) statuses[id].branch = name
    changed(id, true)
    return delay(undefined)
  },
  CheckoutBranch: (id: string, name: string) => {
    const list = branches[id]
    if (!list || repos[id]?.kind !== 'git') return reject('unsupported')
    // ?dirtycheckout: the working tree is dirty until it is stashed (then the switch goes through).
    if (q.has('dirtycheckout') && !mock.dirtyStashed) return reject('checkout_would_overwrite', { name })
    let target = list.find((b) => !b.remote && !b.tag && b.name === name)
    if (!target) {
      const rem = list.find((b) => b.remote && b.name === name)
      if (!rem) return reject('invalid_ref_name', { name })
      target = br(name.slice(name.indexOf('/') + 1), { upstream: name })
      list.push(target)
    }
    list.forEach((b) => (b.current = false))
    target.current = true
    if (statuses[id]) { statuses[id].branch = target.name; statuses[id].detached = false }
    changed(id, true)
    return delay(undefined)
  },
  RenameBranch: (id: string, oldName: string, newName: string) => {
    const b = branches[id]?.find((x) => !x.remote && !x.tag && x.name === oldName)
    if (!b) return reject('invalid_ref_name', { name: oldName })
    if (!newName || newName.includes('..')) return reject('invalid_ref_name', { name: newName })
    b.name = newName
    if (b.current && statuses[id]) statuses[id].branch = newName
    changed(id, true)
    return delay(undefined)
  },
  DeleteBranch: (id: string, name: string, force: boolean) => {
    const list = branches[id]
    const i = list?.findIndex((x) => !x.remote && !x.tag && x.name === name) ?? -1
    if (i < 0) return reject('invalid_ref_name', { name })
    if (name === 'fix/crlf-handling' && !force) return reject('branch_not_merged', { name })
    list.splice(i, 1)
    changed(id, true)
    return delay(undefined)
  },
  SetUpstream: (id: string, branch: string, upstream: string) => {
    const b = branches[id]?.find((x) => !x.remote && !x.tag && x.name === branch)
    if (!b) return reject('invalid_ref_name', { name: branch })
    b.upstream = upstream
    changed(id, true)
    return delay(undefined)
  },
  CreateTag: (id: string, name: string) => {
    const list = branches[id]
    if (!list || repos[id]?.kind !== 'git') return reject('unsupported')
    if (!name || name.startsWith('-') || name.includes('..')) return reject('invalid_ref_name', { name })
    if (list.some((b) => b.tag && b.name === name)) return reject('ref_exists', { name })
    list.push(br(name, { tag: true }))
    changed(id, true)
    return delay(undefined)
  },
  DeleteTag: (id: string, name: string) => {
    const list = branches[id]
    const i = list?.findIndex((x) => x.tag && x.name === name) ?? -1
    if (i < 0) return reject('invalid_ref_name', { name })
    list.splice(i, 1)
    changed(id, true)
    return delay(undefined)
  },
  PushTag: (id: string, _remote: string, name: string, del: boolean) => {
    mock.tagPushes.push({ id, name, del })
    changed(id, true)
    return delay(undefined)
  },
  // Merge / rebase / cherry-pick / revert / reset (git). Merging "feature/diff-viewer" or rebasing onto
  // "develop" stops on conflicts (Status.operation + conflicted rows); calls are logged in __mock.historyCalls.
  Merge: (id: string, ref: string, o: { noFF: boolean; squash: boolean }) => {
    mock.historyCalls.push(`merge:${ref}:${o.noFF}:${o.squash}`)
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    if (ref === 'feature/diff-viewer') stopOp(id, 'merge', '', ['frontend/src/lib/components/DiffView.svelte', 'internal/vcs/git/diff.go'])
    changed(id, true)
    return delay(undefined)
  },
  Rebase: (id: string, onto: string) => {
    mock.historyCalls.push(`rebase:${onto}`)
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    if (onto === 'develop') stopOp(id, 'rebase', '1/3', ['internal/app/app.go'])
    changed(id, true)
    return delay(undefined)
  },
  // Interactive rebase: the commits after `base` (log is newest first). A merge commit in the range is
  // refused like git would, unless ?linear (then the whole list is a plain pick list).
  RebaseTodo: (id: string, base: string) => {
    if (statuses[id]?.detached) return reject('rebase_detached')
    const i = log.findIndex((c) => c.hash === base)
    if (i < 0) return reject('ref_not_found', { ref: base })
    const range = log.slice(0, i)
    if (!range.length) return reject('rebase_nothing')
    if (!q.has('linear') && range.some((c) => c.parents.length > 1)) return reject('rebase_has_merges')
    return delay(range.reverse().map((c) => ({ hash: c.hash, subject: c.subject, action: 'pick', message: c.subject + (c.body ? '\n\n' + c.body : '') })))
  },
  // The call is logged as `irebase:<base>:<action> <shortHash>,…` ("squash" with a custom message is "squash*",
  // "reword" always carries its message: the full requests are in __mock.rebaseCalls). ?rebasestop makes the run stop.
  InteractiveRebase: (id: string, base: string, items: any[]) => {
    mock.historyCalls.push(`irebase:${base.slice(0, 7)}:${items.map((i) => `${i.action}${i.action === 'squash' && i.message ? '*' : ''} ${i.hash.slice(0, 7)}`).join(',')}`)
    mock.rebaseCalls.push({ base, items: JSON.parse(JSON.stringify(items)) })
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    if (q.has('rebasestop')) stopOp(id, 'rebase', '1/' + items.length, ['internal/app/app.go'])
    changed(id, true)
    return delay(undefined)
  },
  CherryPick: (id: string, hashes: string[]) => {
    mock.historyCalls.push(`pick:${hashes.join(',')}`)
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    const merge = log.find((c) => hashes.includes(c.hash) && c.parents.length > 1)
    if (merge) return reject('merge_commit_needs_parent', { hash: merge.hash })
    changed(id, true)
    return delay(undefined)
  },
  Revert: (id: string, hashes: string[]) => {
    mock.historyCalls.push(`revert:${hashes.join(',')}`)
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    const merge = log.find((c) => hashes.includes(c.hash) && c.parents.length > 1)
    if (merge) return reject('merge_commit_needs_parent', { hash: merge.hash })
    changed(id, true)
    return delay(undefined)
  },
  Reset: (id: string, target: string, mode: string) => {
    mock.historyCalls.push(`reset:${target}:${mode}`)
    if (statuses[id]?.operation) return reject('operation_in_progress', { op: statuses[id].operation })
    if (mode === 'hard' && statuses[id]) { statuses[id].staged = []; statuses[id].unstaged = [] }
    changed(id, true)
    return delay(undefined)
  },
  ContinueOp: (id: string) => {
    mock.historyCalls.push('continue')
    const s = statuses[id]
    if (!s?.operation) return reject('nothing_to_continue')
    const n = s.unstaged.filter((f: any) => f.kind === 'conflicted').length
    if (n) return reject('conflicts_remaining', { count: n })
    endOp(id, false)
    return delay(undefined)
  },
  SkipOp: (id: string) => {
    mock.historyCalls.push('skip')
    const s = statuses[id]
    if (!s?.operation) return reject('nothing_to_skip')
    if (s.operation === 'merge') return reject('cannot_skip_merge')
    endOp(id, true)
    return delay(undefined)
  },
  AbortOp: (id: string) => {
    mock.historyCalls.push('abort')
    if (!statuses[id]?.operation) return reject('nothing_to_abort')
    endOp(id, true)
    return delay(undefined)
  },
  Stage: (id: string, paths: string[] = []) => {
    mock.stageCalls++
    // Staging a conflicted file marks it resolved (like git add).
    const s = statuses[id]
    if (s && repos[id]?.kind === 'git') {
      const hit = s.unstaged.filter((f: any) => f.kind === 'conflicted' && paths.includes(f.path))
      s.unstaged = s.unstaged.filter((f: any) => !hit.includes(f))
      for (const f of hit) s.staged.push(fc(f.path, 'modified', true))
    }
    changed(id, false)
    return delay(undefined, q.has('slowstage') ? 1500 : 30)
  },
  Unstage: (id: string) => { mock.stageCalls++; changed(id, false); return delay(undefined, q.has('slowstage') ? 1500 : 30) },
  Discard: (id: string) => { changed(id, false); return delay(undefined) },
  FingerprintsCancel: (_t: string) => delay(undefined, 0),
  FingerprintsCancelable: (_id: string, paths: string[], _t: string) => delay(Object.fromEntries(paths.map((p) => [p, `file:1:${p.length}`]))),
  Fingerprints: (_id: string, paths: string[]) => delay(Object.fromEntries(paths.map((p) => [p, `file:1:${p.length}`]))),
  DiscardChecked: (id: string, generation: number, changes: { path: string }[]) => {
    mock.discardCalls++
    if (gens[id] !== generation) return reject('stale_repo')
    if (q.has('discardchanged')) return reject('changed_since_confirm', { paths: changes.map((c) => c.path) })
    changed(id, false)
    return delay(undefined)
  },
  // Hunk/line staging: the mock diff of a path is its unstaged view (old = index, new = working file)
  // unless the path is listed as staged (old = HEAD, new = index). ?linechanged: always content_changed.
  StageLines: (id: string, path: string, expected: string, content: string) => {
    mock.lineCalls.push({ kind: 'index', id, path, expected, content })
    const d = mockDiffs[path]
    const stagedView = !!statuses[id]?.staged?.some((f: { path: string }) => f.path === path)
    const cur = d ? (stagedView ? d.new : d.old) : ''
    if (q.has('linechanged') || cur !== expected) return reject('content_changed', { path })
    if (d) {
      if (stagedView) d.new = content
      else d.old = content
    }
    changed(id, false)
    return delay(undefined)
  },
  DiscardLines: (id: string, path: string, expected: string, content: string) => {
    mock.lineCalls.push({ kind: 'working', id, path, expected, content })
    const d = mockDiffs[path]
    if (q.has('linechanged') || (d?.new ?? '') !== expected) return reject('content_changed', { path })
    if (d) d.new = content
    changed(id, false)
    return delay(undefined)
  },
  Commit: (id: string, message: string) => {
    if (!message.trim()) return reject('empty_commit_message')
    // ?commitunsafe: an SVN commit runs ~1.5s, then fails on the first marked row (unsafe folder).
    // ?commitneedschildren: an SVN commit fails because the first marked row needs two unmarked rows.
    if (q.has('commitneedschildren') && repos[id]?.kind === 'svn') {
      const path = statuses[id]?.staged?.[0]?.path ?? ''
      const children = ['docs/README.txt', 'notes.txt']
      return reject('svn_commit_needs_children', { path, children, count: children.length, list: children.join(', ') })
    }
    if (q.has('commitunsafe') && repos[id]?.kind === 'svn') {
      const path = statuses[id]?.staged?.[0]?.path ?? ''
      return new Promise((_, rej) => setTimeout(() => rej(appErr('svn_commit_unsafe_dir', { path })), 1500))
    }
    changed(id, true)
    return delay(undefined)
  },
  HeadMessage: () => delay(''),
  // Unpushed commits: two non-adjacent ones, so marks follow hashes, not the first rows.
  // ?incoming: the remote has a commit the tracking ref lacks until a fetch/pull finishes (SVN: never).
  RemoteHeads: (id: string) => q.has('incomingfail') ? Promise.reject(appErr('git_auth_failed')) : delay(id === 'd:/mashicode/sourcehub' && statuses[id].upstream ? { remote: q.has('incoming') && !mock.fetchedIncoming ? 'e5f60718' : 'b1b3e2a0', tracking: 'b1b3e2a0' } : {}),
  UnpushedCommits: (id: string) => delay(id === 'd:/mashicode/sourcehub' && statuses[id].ahead > 0 ? [log[0].hash, log[3].hash] : []),
  Log: (id: string, lq: { skip: number; limit: number; search?: string; searchKind?: string }) => {
    if (id === SVN_ID && lq.skip === 0 && !lq.search)
      return delay(clone(log.slice(0, 6)).map((c: any, i: number) => ({ ...c, hash: String(1287 - i), shortHash: `r${1287 - i}`, parents: i < 5 ? [String(1286 - i)] : [], refs: i === 0 ? ['HEAD'] : [] })))
    if (id !== 'd:/mashicode/sourcehub' || lq.skip !== 0) return delay([])
    const term = (lq.search ?? '').trim().toLowerCase()
    if (!term) return delay(clone(log))
    const kind = lq.searchKind || 'all'
    const hit = (c: (typeof log)[number]) =>
      (kind !== 'author' && kind !== 'hash' && c.subject.toLowerCase().includes(term)) ||
      (kind !== 'message' && kind !== 'hash' && c.author.toLowerCase().includes(term)) ||
      (kind !== 'message' && kind !== 'author' && c.hash.startsWith(term))
    return delay(clone(log.filter(hit)))
  },
  CommitFiles: () => delay([fc('internal/app/app.go', 'modified', false), fc('frontend/src/App.svelte', 'modified', false), fc('frontend/src/lib/i18n/messages.ts', 'modified', false), fc('frontend/src/dev-mock.ts', 'added', false)]),
  FileDiff: (_id: string, r: any) => {
    // Image files (e.g. assets/logo.png from ?blamefiles): a 64x48 red "before" and a 96x64 green "after".
    const imgOv = (window as any).__imgOverride?.[r.path]
    if (imgOv) return delay({ path: r.path, old: '', new: '', binary: true, tooLarge: false, notUtf8: false, notRegular: false, imageKey: imgOv.key ?? 'ov', oldImage: imgOv.oldImage ?? '', newImage: imgOv.newImage ?? '' })
    if (/\.png$/i.test(r.path)) return delay({ path: r.path, old: '', new: '', binary: true, tooLarge: false, notUtf8: false, notRegular: false, imageKey: 'mock-img', ...(r.knownImageKey === 'mock-img' ? { imageUnchanged: true, oldImage: '', newImage: '' } : { oldImage: IMG_OLD, newImage: IMG_NEW }) })
    if (mock.diffFail) return Promise.reject(`fatal: unable to read tree object for ${r.path}\nerror: inflate: data stream error (incorrect header check)`)
    const d = mockDiffs[r.path] ?? { old: '', new: `// ${r.path}\n` }
    return delay({ path: r.path, old: d.old, new: d.new, binary: false, tooLarge: false, notUtf8: q.has('notutf8'), notRegular: false })
  },
  // Blame: lines cycle through the mock commits in blocks of 1–5 lines; line 4 is uncommitted.
  Blame: (id: string, path: string, _rev: string) => {
    if (path.endsWith('.png')) return reject('blame_binary', { path })
    if (path.endsWith('latin1.txt')) return reject('blame_not_utf8', { path })
    if (path.startsWith('thư mục/')) return reject('blame_untracked', { path })
    const svn = repos[id]?.kind === 'svn'
    const total = q.has('bigblame') ? 6000 : 36
    const src = log.slice(0, 8)
    let k = 0
    let left = 0
    let c = src[0]
    return delay(Array.from({ length: total }, (_, i) => {
      if (left === 0) {
        left = 1 + ((i * 7 + 3) % 5)
        c = src[k++ % src.length]
      }
      left--
      const unc = i >= 3 && i < 5 && !q.has('bigblame')
      return {
        line: i + 1, text: i % 9 === 0 ? `// ${path} line ${i + 1}` : `  const value${i} = compute(${i}) + ${i % 97}`,
        hash: unc ? '0'.repeat(40) : svn ? String(1287 - src.indexOf(c)) : c.hash.padEnd(40, '0'),
        author: unc ? '' : c.author, time: unc ? 0 : c.time, summary: unc ? '' : c.subject, uncommitted: unc,
      }
    }), q.has('bigblame') ? 60 : 30)
  },
  // File history: the commits newest-first, the oldest two under the file's previous name.
  FileLog: (_id: string, path: string, lq: { skip: number; limit: number }) => {
    if (lq.skip > 0) return delay([])
    const cs = clone(log.slice(0, 7)).map((c: any, i: number, all: any[]) => ({
      ...c, parents: i + 1 < all.length ? [all[i + 1].hash] : [], path: i < 5 ? path : 'frontend/src/old-name.ts', oldPath: i === 4 ? 'frontend/src/old-name.ts' : '',
    }))
    return delay(cs)
  },
  // Project explorer (see mockExplorerTree in dev-mock-data.ts).
  ExplorerTree: (id: string) => {
    mock.explorerCalls.push({ kind: 'tree', id })
    if (!repos[id]) return reject('repo_not_open')
    const kind = id === SVN_ID ? 'svn' : id === 'd:/work/new-thing' ? 'new' : id === 'd:/work/web-portal' ? 'web' : 'git'
    const big = q.has('bigexplorer') || q.has('bigtree')
    return delay(mockExplorerTree(kind, kind === 'git' && big ? 10000 : 0), big ? 120 : 40)
  },
  ExplorerRemoteCancelable: (id: string, token: string, user = false) => {
    mock.explorerCalls.push({ kind: 'remote', id, token, user })
    if (!repos[id]) return reject('repo_not_open')
    if (id === SVN_ID) return delay(clone(mockExplorerRemote.svn), 400) // svn status -u asks the server
    return delay(id === 'd:/mashicode/sourcehub' ? clone(mockExplorerRemote.git) : [])
  },
  ExplorerRemote: (id: string) => App.ExplorerRemoteCancelable(id, '', false),
  ExplorerRemoteCancel: (token: string) => { mock.explorerCalls.push({ kind: 'cancel', id: '', token }); return delay(undefined, 0) },
  ExplorerLastCommits: (id: string, paths: string[]) => {
    mock.explorerCalls.push({ kind: 'lastCommits', id, paths })
    if (!repos[id]) return reject('repo_not_open')
    if (repos[id].kind === 'svn') return reject('unsupported')
    if (paths.length > 500) return reject('over_limit', { max: 500 })
    if (id !== 'd:/mashicode/sourcehub') return delay({})
    const noCommit = new Set(mockExplorerTree('git').entries.filter((e) => ['untracked', 'ignored', 'added'].includes(e.local)).map((e) => e.path))
    const out: Record<string, any> = {}
    for (const p of paths) {
      if (noCommit.has(p)) continue
      let h = 0
      for (const ch of p) h = (h * 31 + ch.charCodeAt(0)) >>> 0
      out[p] = { ...clone(log[h % log.length]), body: '', refs: [] }
    }
    return delay(out)
  },
  ExplorerPrefs: (id: string) => {
    mock.explorerCalls.push({ kind: 'prefs', id })
    return delay(explorerPrefs[id] ?? '', 0)
  },
  SetExplorerPrefs: (id: string, json: string) => {
    mock.explorerCalls.push({ kind: 'setPrefs', id, json })
    if (json.length > 8192) return reject('over_limit', { max: '8 KB' })
    if (json) explorerPrefs[id] = json
    else delete explorerPrefs[id]
    return delay(undefined, 0)
  },
  RevealPath: (id: string, path: string) => { mock.explorerCalls.push({ kind: 'reveal', id, path }); return delay(undefined, 0) },
  OpenPath: (id: string, path: string) => {
    mock.explorerCalls.push({ kind: 'open', id, path })
    const name = path.slice(path.lastIndexOf('/') + 1)
    const ext = name.lastIndexOf('.') > 0 ? name.slice(name.lastIndexOf('.') + 1).toLowerCase() : ''
    if (!OPEN_SAFE.has(ext)) return reject('open_refused', { path })
    return delay(undefined, 0)
  },
  StartFetch: (id: string) => startOp(id, 'fetch'),
  StartPull: (id: string) => startOp(id, 'pull'),
  StartPush: (id: string) => startOp(id, 'push'),
  StartUpdate: (id: string, rev: string) => {
    mock.fileCalls.push({ kind: 'update', id, rev })
    return startOp(id, 'update')
  },
  // File operations (context menu): recorded in __mock.fileCalls; a target ending in "/existing.txt" already exists.
  AddFiles: (id: string, paths: string[]) => { mock.fileCalls.push({ kind: 'add', id, paths }); changed(id, false); return delay(undefined) },
  RemoveFiles: (id: string, paths: string[], keepLocal: boolean) => { mock.fileCalls.push({ kind: 'remove', id, paths, keepLocal }); changed(id, false); return delay(undefined) },
  IgnoreFiles: (id: string, paths: string[]) => { mock.fileCalls.push({ kind: 'ignore', id, paths }); changed(id, false); return delay(undefined) },
  MoveFile: (id: string, from: string, to: string) => {
    mock.fileCalls.push({ kind: 'move', id, from, to })
    if (to.endsWith('existing.txt')) return reject('move_target_exists', { path: to })
    changed(id, false)
    return delay(undefined)
  },
  // SVN phase 3: branch/tag copy, switch, merge, locks, changelists, properties (calls recorded in __mock.svnCalls).
  SVNLayout: (id: string) => {
    if (repos[id]?.kind !== 'svn') return reject('unsupported')
    const std = !q.has('svnnonstandard')
    return delay({
      repoRoot: svnRepoUrl, url: `${svnRepoUrl}/trunk`, relativeUrl: '^/trunk', revision: 1287, standard: std, kind: std ? 'trunk' : '', name: std ? 'trunk' : '',
      trunkUrl: std ? `${svnRepoUrl}/trunk` : '', branchesUrl: std ? `${svnRepoUrl}/branches` : '', tagsUrl: std ? `${svnRepoUrl}/tags` : '',
    })
  },
  SVNBranchTag: (id: string, src: string, dst: string, message: string) => {
    mock.svnCalls.push({ kind: 'copy', id, src, dst, message })
    if (!message.trim()) return reject('empty_commit_message')
    if (dst.endsWith('/existing')) return reject('svn_dest_exists', { url: dst })
    changed(id, true)
    return delay(undefined)
  },
  StartSwitch: (id: string, url: string, rev: string) => {
    mock.svnCalls.push({ kind: 'switch', id, url, rev })
    return startOp(id, 'switch')
  },
  // Repository browser (calls recorded in __mock.svnCalls): a small repository below svnRepoUrl.
  SVNList: (id: string, url: string, rev: string) => {
    mock.svnCalls.push({ kind: 'list', id, url, rev })
    const e = (name: string, kind: 'file' | 'dir', parent: string, size = 0, lock = '') => ({ name, kind, size, rev: String(1200 - name.length), author: 'alice', time: now - 3600 * (name.length + 1), lock, url: `${parent}/${encodeURIComponent(name)}` })
    const R = svnRepoUrl
    const tree: Record<string, any[]> = {
      [R]: [e('branches', 'dir', R), e('tags', 'dir', R), e('trunk', 'dir', R), e('README.txt', 'file', R, 120)],
      [`${R}/trunk`]: [e('docs', 'dir', `${R}/trunk`), e('empty', 'dir', `${R}/trunk`), e('src', 'dir', `${R}/trunk`), e('big.bin', 'file', `${R}/trunk`, 600 << 20), e('data.bin', 'file', `${R}/trunk`, 2048), e('logo.png', 'file', `${R}/trunk`, 900), e('notes txt.txt', 'file', `${R}/trunk`, 40, 'bob')],
      [`${R}/trunk/src`]: [e('main.c', 'file', `${R}/trunk/src`, 640), e('util.c', 'file', `${R}/trunk/src`, 300)],
      [`${R}/trunk/docs`]: [e('guide.md', 'file', `${R}/trunk/docs`, 200)],
      [`${R}/trunk/empty`]: [],
      [`${R}/branches`]: [e('feature-x', 'dir', `${R}/branches`), e('release-1.0', 'dir', `${R}/branches`)],
      [`${R}/tags`]: [e('v1.0', 'dir', `${R}/tags`)],
    }
    if (q.has('browserfail') && !(mock as any).browserOk && url === `${R}/trunk/docs`) return Promise.reject('svn: E170013: Unable to connect to a repository at URL')
    const list = tree[url]
    if (!list) return reject('svn_path_not_found', { url })
    return delay(clone(list), 120)
  },
  SVNCat: (id: string, url: string, rev: string) => {
    mock.svnCalls.push({ kind: 'cat', id, url, rev })
    const name = decodeURIComponent(url.split('/').pop() ?? '')
    const base = { path: name, old: '', new: '', binary: false, tooLarge: false, notUtf8: false, notRegular: false, oldImage: '', newImage: '', imageKey: '', imageUnchanged: false }
    if (name === 'big.bin') return delay({ ...base, tooLarge: true })
    if (name === 'data.bin') return delay({ ...base, binary: true })
    if (name === 'logo.png') return delay({ ...base, binary: true, newImage: IMG_NEW, imageKey: 'mock-cat' })
    if (/\/(trunk|branches|tags)\/?$|\/(src|docs|empty)$/.test(url)) return reject('svn_not_file', { url })
    const d = mockDiffs['internal/app/app.go']
    return delay({ ...base, new: name.endsWith('.c') ? '#include <stdio.h>\n\nint main(void) {\n  puts("hello");\n  return 0;\n}\n' : `# ${name}\n\nr${rev || 'HEAD'} content of ${name}\n${d ? d.new.split('\n').slice(0, 12).join('\n') : ''}\n` }, 150)
  },
  SVNBrowseCancel: (token: string) => { mock.svnCalls.push({ kind: 'cancel', id: '', token }); return delay(undefined, 0) },
  SVNRevisionInfo: (id: string, url: string, rev: string) => {
    mock.svnCalls.push({ kind: 'revinfo', id, url, rev })
    if (rev === '99999') return reject('svn_revision_not_found', { rev })
    const sel = url.replace(/^\^/, '') || '/trunk'
    return delay({
      commit: { hash: rev, shortHash: 'r' + rev, parents: [], author: 'alice', time: now - 3600, subject: `Change r${rev}`, body: '', refs: [] },
      selection: sel,
      paths: [
        { action: 'M', kind: 'file', path: sel + '/src/main.c', copyFromPath: '', copyFromRev: 0, inSelection: true },
        { action: 'A', kind: 'file', path: '/branches/other/new.txt', copyFromPath: '', copyFromRev: 0, inSelection: false },
      ],
    }, 100)
  },
  SVNRevisionGraph: (id: string, limit: number) => {
    mock.svnCalls.push({ kind: 'graph', id, limit })
    if (q.has('graphfail') && !(mock as any).graphOk) { (mock as any).graphOk = true; return Promise.reject('svn: E175002: Unable to connect to a repository') }
    const lane = (laneId: string, kind: string, name: string) => ({ id: laneId, kind, name, base: '' })
    const n = (rev: number, laneId: string, kind: string, extra: object = {}) => ({ rev, lane: laneId, kind, author: 'alice', time: now - (1300 - rev) * 3600, message: `Change r${rev}`, from: '', fromRev: 0, revs: '', head: false, ...extra })
    return delay({
      lanes: [lane('/trunk', 'trunk', 'trunk'), lane('/branches/release-1.0', 'branch', 'release-1.0'), lane('/branches/feature-x', 'branch', 'feature-x'), lane('/tags/v1.0', 'tag', 'v1.0')],
      nodes: [
        n(1, '/trunk', 'create'),
        n(1100, '/branches/release-1.0', 'copy', { from: '/trunk', fromRev: 1099, message: 'Create release branch' }),
        n(1150, '/branches/feature-x', 'copy', { from: '/trunk', fromRev: 1149, message: 'Start feature x' }),
        n(1180, '/tags/v1.0', 'copy', { from: '/branches/release-1.0', fromRev: 1170, head: true, message: 'Tag 1.0' }),
        n(1200, '/branches/release-1.0', 'head', { head: true }),
        n(1250, '/trunk', 'merge', { from: '/branches/feature-x', revs: '1150-1240', head: true, message: 'Merge feature x' }),
        n(1240, '/branches/feature-x', 'head', { head: true }),
      ],
      truncated: limit < 1000, scanned: Math.min(limit, 1287), oldest: Math.max(1, 1288 - limit),
    }, 150)
  },
  SVNMergePreview: (id: string, src: string, mode: string, revs: string) => {
    mock.svnCalls.push({ kind: 'preview', id, src, mode, revs })
    if (src.endsWith('/bad')) return reject('svn_merge_mixed_revision')
    if (src.endsWith('/empty')) return delay([])
    return delay([{ action: 'U', props: '', path: 'src/main.c' }, { action: 'A', props: '', path: 'src/new.c' }, { action: 'C', props: '', path: 'src/config.h' }])
  },
  StartSVNMerge: (id: string, src: string, mode: string, revs: string) => {
    mock.svnCalls.push({ kind: 'merge', id, src, mode, revs })
    return startOp(id, 'merge')
  },
  LockFiles: (id: string, paths: string[], message: string, steal: boolean) => {
    mock.svnCalls.push({ kind: 'lock', id, paths, message, steal })
    const s = statuses[id]
    if (s) for (const p of paths) {
      s.locks = (s.locks ?? []).filter((l: any) => l.path !== p).concat({ path: p, owner: 'you', mine: true })
      for (const f of svnFiles(id)) if (f.path === p) f.lockOwner = 'you'
    }
    changed(id, false)
    return delay(undefined)
  },
  UnlockFiles: (id: string, paths: string[], force: boolean) => {
    mock.svnCalls.push({ kind: 'unlock', id, paths, force })
    const s = statuses[id]
    if (s) for (const p of paths) {
      s.locks = (s.locks ?? []).filter((l: any) => l.path !== p)
      for (const f of svnFiles(id)) if (f.path === p) f.lockOwner = ''
    }
    changed(id, false)
    return delay(undefined)
  },
  ChangelistAdd: (id: string, name: string, paths: string[]) => {
    mock.svnCalls.push({ kind: 'cl-add', id, name, paths })
    for (const f of svnFiles(id)) if (paths.includes(f.path)) f.changelist = name
    changed(id, false)
    return delay(undefined)
  },
  ChangelistRemove: (id: string, paths: string[]) => {
    mock.svnCalls.push({ kind: 'cl-remove', id, paths })
    for (const f of svnFiles(id)) if (paths.includes(f.path)) f.changelist = ''
    changed(id, false)
    return delay(undefined)
  },
  Properties: (id: string, path: string) => delay({ values: clone(svnProps[path === '.' ? '' : path] ?? {}), readOnly: path === 'src/main.c' ? ['svn:binary-demo'] : [] }),
  SetProperty: (id: string, path: string, name: string, value: string) => {
    mock.svnCalls.push({ kind: 'propset', id, path, name, value })
    if (name === 'svn:bad') return reject('svn_invalid_property', { name })
    ;(svnProps[path] ??= {})[name] = value
    changed(id, false)
    return delay(undefined)
  },
  DeleteProperty: (id: string, path: string, name: string) => {
    mock.svnCalls.push({ kind: 'propdel', id, path, name })
    delete svnProps[path]?.[name]
    changed(id, false)
    return delay(undefined)
  },
  // SVN
  SVNInfo: () => delay(q.has('nosvn')
    ? { ok: false, version: '', error: appErr('svn_not_found', {}, 'exec: "svn": executable file not found in %PATH%') }
    : { ok: true, version: q.has('oldsvn') ? '1.9.7' : '1.14.3', error: '' }),
  CredentialInfo: () => delay({ viaStdin: !q.has('oldsvn') }),
  SetCredentials: (id: string, generation: number, user: string) => {
    console.info('[mock] credentials set for', user) // never log the password
    return delay(undefined, Number(q.get('signindelay') ?? 200)).then(() => {
      if (!(id in gens)) return reject('repo_not_open')
      if (gens[id] !== generation) return reject('stale_repo')
      mock.credentials.push({ id, generation, user })
      svnAuthed = true
      return undefined
    })
  },
  // Three-way merge editor: every conflicted path gets the same small three-way text (two
  // conflicts and one clean change); paths ending in ".png" are binary. Calls go to __mock.conflictCalls.
  ConflictSides: (id: string, path: string) => {
    const s = statuses[id]
    if (!s?.unstaged.some((f: any) => f.path === path && f.kind === 'conflicted')) return reject('not_conflicted', { path })
    const svn = repos[id]?.kind === 'svn'
    const base = 'header\nalpha\nkeep 1\nkeep 2\nbeta\nkeep 3\ntail\n'
    const ours = 'header\nalpha OURS\nkeep 1\nkeep 2\nbeta OURS\nkeep 3\ntail\n'
    const theirs = 'HEADER\nalpha THEIRS\nkeep 1\nkeep 2\nbeta THEIRS\nkeep 3\ntail\n'
    const binary = path.endsWith('.png')
    // internal/vcs/git/diff.go: already partly resolved in another editor (conflict 1 fixed by
    // hand, a line outside the conflicts edited); only conflict 2 still has markers.
    const partly = path === 'internal/vcs/git/diff.go'
      ? 'HEADER edited\nalpha MANUAL\nkeep 1\nkeep 2\n<<<<<<< HEAD\nbeta OURS\n=======\nbeta THEIRS\n>>>>>>> feature\nkeep 3\ntail\n'
      : ''
    return delay({
      path, base: binary ? '' : base, ours: binary ? '' : ours, theirs: binary ? '' : theirs,
      working: binary ? '' : ((window as any).__workingOverride?.[path] ?? partly) || 'HEADER\n<<<<<<< HEAD\nalpha OURS\n=======\nalpha THEIRS\n>>>>>>> feature\nkeep 1\nkeep 2\n<<<<<<< HEAD\nbeta OURS\n=======\nbeta THEIRS\n>>>>>>> feature\nkeep 3\ntail\n',
      hasBase: true, hasOurs: true, hasTheirs: true, hasWorking: true, binary, workingHash: 'h-' + path,
      ...((window as any).__sidesOverride?.[path] ?? {}), // e.g. { hasOurs: false } = deleted on our side
      operation: svn ? 'update' : (s.operation ?? ''),
      oursLabel: svn ? 'r1287' : 'HEAD (main)', theirsLabel: svn ? 'r1289' : 'feature/diff-viewer',
    })
  },
  ResolveConflict: (id: string, path: string, expected: string, content: string) => {
    mock.conflictCalls.push({ kind: 'content', id, path, expected, content })
    return resolveConflictMock(id, path)
  },
  ResolveConflictSide: (id: string, path: string, side: string, hash: string) => {
    mock.conflictCalls.push({ kind: 'side', id, path, side, hash })
    return resolveConflictMock(id, path)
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
        resolve(openInfo(id))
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
  // Clone/Init (Git): ?clonefail makes the clone end with git_auth_failed.
  StartClone: (url: string, dir: string, recursive: boolean) => {
    if (cloneOp) return delay('')
    const opId = `op-${++opSeq}`
    const timers: ReturnType<typeof setTimeout>[] = []
    cloneOp = { opId, timers }
    const lines = ["Cloning into '" + dir + "'...", 'remote: Counting objects: 100% (12/12), done.', 'Receiving objects: 45% (5/12)', 'Receiving objects: 100% (12/12), done.']
    lines.forEach((line, i) => timers.push(setTimeout(() => emit('op:progress', { opId, repoId: '', line }), 250 * (i + 1))))
    // The backend's console sees the clone before any repo is open: repoId ''.
    consoleProc('', `git clone --progress -- ${url} ${dir}`, 'network', true, lines, { ms: 250 * (lines.length + 1), code: q.has('clonefail') ? 128 : 0 })
    timers.push(setTimeout(() => {
      cloneOp = null
      if (q.has('clonefail')) return emit('op:done', { opId, repoId: '', kind: 'clone', error: appErr('git_auth_failed', { url }, 'fatal: Authentication failed') })
      if (Object.values(repos).some((r) => r.root.toLowerCase() === dir.toLowerCase())) return emit('op:done', { opId, repoId: '', kind: 'clone', error: appErr('dir_not_empty', { dir }) })
      const name = dir.split(/[\\/]/).filter(Boolean).pop() || 'clone'
      const id = dir.toLowerCase().replace(/\\/g, '/')
      repos[id] = { id, name, root: dir, kind: 'git', capabilities: caps }
      statuses[id] = { branch: 'main', upstream: 'origin/main', headShort: 'a1b2c3d', detached: false, noCommits: false, ahead: 0, behind: 0, staged: [], unstaged: [] }
      branches[id] = [br('main', { current: true, upstream: 'origin/main' }), br('origin/main', { remote: true })]
      emit('op:done', { opId, repoId: '', kind: 'clone', error: '', repo: openInfo(id) })
    }, 250 * (lines.length + 1)))
    return delay(opId)
  },
  CancelClone: () => {
    if (cloneOp) {
      const { opId, timers } = cloneOp
      timers.forEach(clearTimeout)
      cloneOp = null
      emit('op:done', { opId, repoId: '', kind: 'clone', error: 'canceled' })
    }
    return delay(undefined)
  },
  InitRepo: (dir: string) => {
    const id = dir.toLowerCase().replace(/\\/g, '/')
    if (repos[id]?.kind === 'git') return reject('already_repo', { dir })
    const name = dir.split(/[\\/]/).filter(Boolean).pop() || 'repo'
    repos[id] = { id, name, root: dir, kind: 'git', capabilities: caps }
    statuses[id] = { branch: 'main', upstream: '', headShort: '', detached: false, noCommits: true, ahead: 0, behind: 0, staged: [], unstaged: [] }
    branches[id] = []
    return delay(openInfo(id))
  },
  // GitHub: ?ghconnected (starts connected), ?ghsaved (remembered login, needs Reconnect), ?ghnocred (helper has
  // no credential), ?gh401 (repo list fails with github_auth), ?ghrate (github_rate_limited), ?ghcapped (list is cut).
  GitHubStatus: () => delay(ghState()),
  GitHubReconnect: () => {
    if (q.has('ghsaved') && !q.has('ghnocred') && !q.has('ghkeepoff')) ghConnect()
    return delay(ghState())
  },
  GitHubConnect: () => {
    if (q.has('ghnocred')) return new Promise((_, rej) => setTimeout(() => rej(appErr('github_no_credential')), 300))
    return new Promise((res, rej) => {
      ghPending = { timer: setTimeout(() => { ghPending = null; ghConnect(); res(ghAccount) }, 700), reject: rej }
    })
  },
  GitHubCancelConnect: () => {
    if (ghPending) { clearTimeout(ghPending.timer); ghPending.reject('canceled'); ghPending = null }
    return delay(undefined)
  },
  GitHubPATConnect: (token: string) => {
    if (token === 'bad') return reject('github_auth')
    ghConnect()
    return delay(ghAccount)
  },
  GitHubDisconnect: () => { ghOn = false; ghLogin = ''; return delay(undefined) },
  GitHubRepos: (_refresh: boolean) => {
    if (!ghOn) return reject('github_auth')
    if (q.has('gh401')) { ghOn = false; return reject('github_auth') }
    if (q.has('ghrate')) return reject('github_rate_limited')
    return delay({ repos: ghRepos, capped: q.has('ghcapped') }, 200)
  },
  SetGitHubSSH: (v: boolean) => { ghSSH = v; return delay(undefined) },
  // Git extras: submodules, worktrees, LFS, remotes (calls recorded in __mock.extraCalls).
  Submodules: (id: string) => (repos[id]?.kind === 'git' ? delay(clone(submodules[id] ?? [])) : reject('unsupported')),
  StartSubmoduleUpdate: (id: string, paths: string[], init: boolean) => {
    mock.extraCalls.push({ kind: 'submoduleUpdate', id, paths, init })
    return startOp(id, 'submodule')
  },
  Worktrees: (id: string) => (repos[id]?.kind === 'git' ? delay(clone(worktrees[id] ?? [])) : reject('unsupported')),
  WorktreeAdd: (id: string, path: string, branch: string, newBranch: boolean) => {
    mock.extraCalls.push({ kind: 'worktreeAdd', id, path, branch, newBranch })
    if (path.endsWith('/taken') || path.endsWith('\\taken')) return reject('dir_not_empty', { dir: path })
    if (/\s/.test(branch)) return reject('invalid_ref_name', { name: branch })
    ;(worktrees[id] ??= []).push({ path: path.replace(/\\/g, '/'), head: 'abc1234', branch, main: false, detached: false, bare: false, locked: false, prunable: false })
    changed(id, true)
    return delay(undefined)
  },
  WorktreeRemove: (id: string, path: string, force: boolean) => {
    mock.extraCalls.push({ kind: 'worktreeRemove', id, path, force })
    if (q.has('wtdirty') && !force) return reject('worktree_dirty', { path })
    worktrees[id] = (worktrees[id] ?? []).filter((w) => w.path !== path)
    changed(id, true)
    return delay(undefined)
  },
  LFSInfo: (id: string) => (repos[id]?.kind === 'git' ? delay(clone(lfsState[id] ?? { installed: false, tracked: [], files: 0 })) : reject('unsupported')),
  LFSTrack: (id: string, pattern: string, untrack: boolean) => {
    mock.extraCalls.push({ kind: untrack ? 'lfsUntrack' : 'lfsTrack', id, pattern })
    const st = (lfsState[id] ??= { installed: true, tracked: [], files: 0 })
    st.tracked = untrack ? st.tracked.filter((p) => p !== pattern) : [...st.tracked, pattern]
    changed(id, false)
    return delay(undefined)
  },
  StartLFSPull: (id: string) => {
    mock.extraCalls.push({ kind: 'lfsPull', id })
    return startOp(id, 'lfs')
  },
  Remotes: (id: string) => (repos[id]?.kind === 'git' ? delay(clone(remotes[id] ?? [])) : reject('unsupported')),
  RemoteAdd: (id: string, name: string, url: string) => {
    mock.extraCalls.push({ kind: 'remoteAdd', id, name, url })
    const list = (remotes[id] ??= [])
    if (list.some((r) => r.name === name)) return reject('remote_exists', { name })
    if (/\s/.test(name) || name.startsWith('-')) return reject('invalid_remote_name', { name })
    list.push({ name, fetchUrl: url, pushUrl: url })
    changed(id, true)
    return delay(undefined)
  },
  RemoteRemove: (id: string, name: string) => {
    mock.extraCalls.push({ kind: 'remoteRemove', id, name })
    remotes[id] = (remotes[id] ?? []).filter((r) => r.name !== name)
    changed(id, true)
    return delay(undefined)
  },
  RemoteRename: (id: string, oldName: string, newName: string) => {
    mock.extraCalls.push({ kind: 'remoteRename', id, oldName, newName })
    const r = (remotes[id] ?? []).find((x) => x.name === oldName)
    if (!r) return reject('remote_not_found', { name: oldName })
    r.name = newName
    changed(id, true)
    return delay(undefined)
  },
  RemoteSetURL: (id: string, name: string, url: string, push: boolean) => {
    mock.extraCalls.push({ kind: 'remoteSetURL', id, name, url, push })
    const r = (remotes[id] ?? []).find((x) => x.name === name)
    if (!r) return reject('remote_not_found', { name })
    if (push) r.pushUrl = url
    else {
      if (r.pushUrl === r.fetchUrl) r.pushUrl = url
      r.fetchUrl = url
    }
    changed(id, true)
    return delay(undefined)
  },
  CancelOp: (opId: string) => {
    for (const [repoId, op] of running) if (op.opId === opId) finishOp(repoId, op.kind, opId, 'canceled')
    return delay(undefined)
  },
}

// ?mergeconflict: the SourceHub tab starts with a merge stopped on two conflicted files.
if (q.has('blamefiles')) statuses['d:/mashicode/sourcehub'].unstaged.push(fc('assets/logo.png', 'modified', false), fc('docs/latin1.txt', 'modified', false))
if (q.has('mergeconflict')) stopOp('d:/mashicode/sourcehub', 'merge', '', ['frontend/src/lib/components/DiffView.svelte', 'internal/vcs/git/diff.go'])

// ?bigrepo (frontend perf e2e, frontend/e2e/perf.spec.ts): the SourceHub tab gets 5,000 unstaged
// files, a 10,000-commit history served in pages, and 5,000-line diffs (a change every 25 lines).
if (q.has('bigrepo')) {
  const id = 'd:/mashicode/sourcehub'
  const kinds = ['modified', 'untracked', 'added', 'deleted']
  statuses[id].unstaged = Array.from({ length: 5000 }, (_, i) => fc(`src/module${String(i % 50).padStart(2, '0')}/file${String(i).padStart(4, '0')}.ts`, kinds[i % 4], false))
  const total = 10000
  const hex = (n: number) => n.toString(16).padStart(8, '0')
  const baseLog = App.Log
  App.Log = (rid: string, lq: { skip: number; limit: number; search?: string; searchKind?: string }) => {
    if (rid !== id) return baseLog(rid, lq)
    const n = Math.max(0, Math.min(lq.limit, total - lq.skip))
    return delay(Array.from({ length: n }, (_, k) => {
      const i = lq.skip + k
      return { hash: hex(total - i).repeat(5), shortHash: hex(total - i).slice(1), parents: i % 10 === 9 ? [hex(total - i - 1).repeat(5), hex(total - i - 5).repeat(5)] : [hex(total - i - 1).repeat(5)], author: `Dev ${i % 7}`, email: 'dev@example.com',
        time: now - i * 600, subject: `change ${total - i}: generated commit for scrolling`, body: '', refs: i === 0 ? ['HEAD -> main', 'origin/main'] : [] }
    }))
  }
  const lines = (changed: string) => Array.from({ length: 5000 }, (_, i) =>
    changed && i % 25 === 0 ? `  const value${i} = compute(${i}) // changed in ${changed}` : `  const value${i} = compute(${i - 1}) + ${i % 97}`).join('\n')
  App.FileDiff = (_id: string, r: any) => delay({ path: r.path, old: lines(''), new: lines(r.path), binary: false, tooLarge: false, notUtf8: false, notRegular: false })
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
  // ?os=darwin simulates macOS (⌘ shortcuts, traffic-light inset, no window buttons).
  Environment: () => Promise.resolve({ buildType: 'dev', platform: q.get('os') || 'windows', arch: 'amd64' }),
  EventsOn: (name: string, cb: (data: unknown) => void) => w.runtime.EventsOnMultiple(name, cb, -1),
  EventsOff: (...names: string[]) => names.forEach((n) => listeners.delete(n)),
  EventsEmit: () => {},
  BrowserOpenURL: (u: string) => console.info('[mock] open', u),
}
console.info('[dev-mock] fake Wails backend installed')
export {}
