// Project explorer state, one per repo: the snapshot (ExplorerTree), the remote state
// (ExplorerRemote), Git's last commits of the rows on screen (ExplorerLastCommits), the selected
// folder / files and the per-repo preferences (filters, sort, column widths; saved in settings).
//
// The snapshot is only loaded while an explorer panel of the repo is shown (spec §8.5): panels
// register with setExplorerVisible. A repo:changed / manual refresh (ui.version) marks it stale
// and reloads it when shown. Snapshots of at most LRU_MAX repos stay in memory.
// SVN's remote state asks the server: only on the Remote button or right after a fetch / pull /
// update / switch of the repo while the explorer is shown — never on a timer.
import { api, errText, onEvent, type RepoInfo } from './api'
import { withAuthRetry } from './auth.svelte'
import { errorCode, t, translateError } from './i18n/index.svelte'
import { toast } from './toast.svelte'
import { isCurrent, repoById, tabGeneration, ui } from './state.svelte'
import { repoCaps, repoKind } from './vcs-ui'
import { pickView } from './dock/keep.svelte'
import {
  ancestors,
  buttonOf,
  defaultFilter,
  leafSet,
  setButton,
  stateShown,
  typeNameShown,
  type Row,
  dirTree,
  extsPresent,
  STATE_BUTTONS,
  type DirNode,
  type Entry,
  type ExplorerFilter,
  type RemoteEntry,
  type SortCol,
  type SortDir,
} from './explorer-filter'
import { FILE_GROUPS, fileExt, fileGroup, type FileGroup } from './filetypes'

export const LRU_MAX = 3
/** Batch of ExplorerLastCommits (the backend accepts at most 500). */
export const LAST_COMMITS_BATCH = 200
export const LAST_COMMITS_DEBOUNCE = 150
const PREFS_SAVE_DELAY = 400

export type ColumnId = 'name' | 'local' | 'remote' | 'rev' | 'relDir' | 'author' | 'lock'
export const DEFAULT_WIDTHS: Record<ColumnId, number> = { name: 220, local: 104, remote: 116, rev: 76, relDir: 170, author: 90, lock: 80 }
export const MIN_WIDTH = 48
export const MAX_WIDTH = 1200

export interface LastCommit {
  rev: string
  time: number
  author: string
  subject: string
}

/** One repo's explorer. Big data is $state.raw (replaced, never mutated in place). */
export class RepoExplorer {
  entries = $state.raw<Entry[] | null>(null)
  byPath = $state.raw<Map<string, Entry>>(new Map())
  tree = $state.raw<DirNode | null>(null)
  /** leafSet(entries): rows of the file table (built once per snapshot). */
  leaves = $state.raw<Set<string>>(new Set())
  exts = $state.raw<string[]>([])
  truncated = $state(false)
  loading = $state(false)
  error = $state('')
  /** The snapshot may be outdated (repo changed while hidden). */
  stale = $state(true)

  remote = $state.raw<Map<string, RemoteEntry>>(new Map())
  remoteLoaded = $state(false)
  remoteLoading = $state(false)
  remoteError = $state('')
  /** A fetch/pull/update finished while hidden: reload the remote state when shown again. */
  remoteDirty = false

  /** Git: last commit per path, for the HEAD in lastHead. */
  last = $state.raw<Map<string, LastCommit>>(new Map())
  lastHead = ''

  dir = $state('')
  expanded = $state<string[]>([''])
  /** Replaced on every change (never mutated): 10 000 selected paths must not be a deep proxy. */
  selected = $state.raw<string[]>([])
  /** The focused (and range-anchor) row path. */
  focus = $state('')
  /** Bumped to scroll the focused row into view even when it is already focused (explorerSelect). */
  scrollReq = $state(0)

  filter = $state<ExplorerFilter>(defaultFilter())
  sort = $state<{ col: SortCol; dir: SortDir }>({ col: 'name', dir: 'asc' })
  widths = $state<Record<ColumnId, number>>({ ...DEFAULT_WIDTHS })
  prefsLoaded = false

  /** ui.version last seen. */
  seenVersion = -1
  gen: number | undefined
  constructor(gen: number | undefined) {
    this.gen = gen
  }
}

export const explorers = $state<Record<string, RepoExplorer | undefined>>({})

const visible = new Map<string, Set<string>>()
/** Repo ids with a loaded snapshot, most recently shown first. */
let lru: string[] = []
const loads = new Map<string, { again: boolean }>()
let remoteSeq = 0
const remoteTokens = new Map<string, string>()
let subscribed = false

function stateOf(id: string): RepoExplorer {
  const gen = tabGeneration(id)
  let s = explorers[id]
  if (!s || s.gen !== gen) {
    s = new RepoExplorer(gen)
    explorers[id] = s
  }
  return s
}

/** The explorer of a repo (created on first use). */
export function explorerOf(id: string): RepoExplorer {
  return stateOf(id)
}

export function isExplorerVisible(id: string): boolean {
  return (visible.get(id)?.size ?? 0) > 0
}

/**
 * Registers whether an explorer panel (`owner`) of the repo is shown. The first visible panel
 * loads the snapshot (and preferences) when missing or stale.
 */
export function setExplorerVisible(repo: RepoInfo, owner: string, shown: boolean) {
  subscribe()
  const id = repo.id
  let set = visible.get(id)
  if (!set) visible.set(id, (set = new Set()))
  const was = set.size > 0
  if (shown) set.add(owner)
  else set.delete(owner)
  if (!shown || was) return
  const s = stateOf(id)
  void loadPrefs(id, s)
  lru = [id, ...lru.filter((x) => x !== id)]
  if (!s.entries || s.stale) void loadTree(repo)
  else if (s.remoteDirty && (s.remoteLoaded || repoKind(repo) === 'git')) void refreshRemote(repo)
  evict()
}

/** Called with ui.version[id]: a change marks the snapshot stale and reloads it while shown. */
export function noteVersion(repo: RepoInfo, version: number) {
  const s = stateOf(repo.id)
  if (s.seenVersion === version) return
  const first = s.seenVersion < 0
  s.seenVersion = version
  // The first version seen is the one the coming (or running) load reads.
  if (first) return
  s.stale = true
  if (isExplorerVisible(repo.id) && s.entries) void loadTree(repo)
}

function evict() {
  const keep = lru.slice(0, LRU_MAX)
  for (const id of lru.slice(LRU_MAX)) {
    const s = explorers[id]
    if (!s || isExplorerVisible(id)) continue
    s.entries = null
    s.byPath = new Map()
    s.tree = null
    s.leaves = new Set()
    s.exts = []
    s.remote = new Map()
    s.remoteLoaded = false
    s.last = new Map()
    s.lastHead = ''
    s.stale = true
  }
  lru = keep.concat(lru.slice(LRU_MAX).filter((id) => isExplorerVisible(id)))
}

/** Loads (or reloads) the snapshot; one request in flight per repo, a call meanwhile schedules one more. */
export async function loadTree(repo: RepoInfo): Promise<void> {
  const id = repo.id
  const running = loads.get(id)
  if (running) {
    running.again = true
    return
  }
  const job = { again: false }
  loads.set(id, job)
  try {
    do {
      job.again = false
      const s = stateOf(id)
      const gen = s.gen
      s.loading = true
      s.stale = false
      try {
        const snap = await api.explorerTree(id)
        if (!isCurrent(id, gen) || explorers[id] !== s) return
        applySnapshot(s, (snap?.entries ?? []) as Entry[], !!snap?.truncated)
        s.error = ''
      } catch (e) {
        if (!isCurrent(id, gen) || explorers[id] !== s) return
        s.error = errText(e)
        s.stale = true
      } finally {
        if (explorers[id] === s) s.loading = false
      }
      // Git's remote state is local (last fetch): keep it in step with the snapshot.
      if (repoKind(repo) === 'git' && !s.error) void refreshRemote(repo)
    } while (job.again && isExplorerVisible(id))
  } finally {
    loads.delete(id)
  }
}

function applySnapshot(s: RepoExplorer, entries: Entry[], truncated: boolean) {
  s.entries = entries
  s.byPath = new Map(entries.map((e) => [e.path, e]))
  s.leaves = leafSet(entries)
  s.tree = dirTree(entries)
  s.exts = extsPresent(entries)
  s.truncated = truncated
  // The selected folder may be gone.
  if (s.dir && !s.byPath.get(s.dir)?.dir) {
    const parts = s.dir.split('/')
    while (parts.length && !s.byPath.get(parts.join('/'))?.dir) parts.pop()
    s.dir = parts.join('/')
  }
  const sel = s.selected.filter((p) => s.byPath.has(p) || s.remote.has(p))
  if (sel.length !== s.selected.length) s.selected = sel
}

const isCanceled = (e: unknown) => {
  const m = errText(e)
  return m === 'canceled' || errorCode(m) === 'canceled'
}

/** Remote state (what the next update/pull changes). SVN contacts the server. `user`: the refresh button (a user command in the console). */
export async function refreshRemote(repo: RepoInfo, user = false): Promise<void> {
  const id = repo.id
  const s = stateOf(id)
  const gen = s.gen
  const prev = remoteTokens.get(id)
  if (prev) void api.explorerRemoteCancel(prev).catch(() => {})
  const token = `explorer-remote-${++remoteSeq}`
  remoteTokens.set(id, token)
  s.remoteLoading = true
  s.remoteDirty = false
  try {
    const list = repoKind(repo) === 'svn' ? await withAuthRetry(id, () => api.explorerRemote(id, token, user)) : await api.explorerRemote(id, token, user)
    if (!isCurrent(id, gen) || explorers[id] !== s || remoteTokens.get(id) !== token) return
    s.remote = new Map((list ?? []).map((r) => [r.path, r as RemoteEntry]))
    s.remoteLoaded = true
    s.remoteError = ''
  } catch (e) {
    if (!isCurrent(id, gen) || explorers[id] !== s || remoteTokens.get(id) !== token) return
    s.remoteError = isCanceled(e) ? '' : errText(e)
  } finally {
    if (remoteTokens.get(id) === token) {
      remoteTokens.delete(id)
      if (explorers[id] === s) s.remoteLoading = false
    }
  }
}

/** Stops a running remote-state request (the SVN server may be slow). */
export function cancelRemote(id: string) {
  const token = remoteTokens.get(id)
  if (!token) return
  remoteTokens.delete(id)
  void api.explorerRemoteCancel(token).catch(() => {})
  const s = explorers[id]
  if (s) s.remoteLoading = false
}

function subscribe() {
  if (subscribed) return
  subscribed = true
  onEvent('op:done', (p) => {
    if (!p.repoId || !['fetch', 'pull', 'update', 'switch'].includes(p.kind)) return
    const s = explorers[p.repoId]
    const repo = repoById(p.repoId)
    if (!s || !repo) return
    if (isExplorerVisible(p.repoId)) void refreshRemote(repo)
    else s.remoteDirty = true
  })
}

// ---------------------------------------------------------------- last commits (Git)

const lastPending = new Map<string, { paths: Set<string>; timer: ReturnType<typeof setTimeout> | null }>()
/** Paths asked for under the current HEAD (answered or not: a path not in HEAD has no commit). */
const lastAsked = new Map<string, Set<string>>()

/** Paths whose Last Rev the backend can know: tracked files (not untracked / ignored / only added / server-only). */
export function lastCommitCandidates(rows: readonly { path: string; local: string; dir: boolean }[]): string[] {
  return rows.filter((r) => !r.dir && r.local && r.local !== 'untracked' && r.local !== 'ignored' && r.local !== 'added').map((r) => r.path)
}

/**
 * Asks (debounced) for the last commit of the rows on screen. Cached per HEAD: a new HEAD drops
 * the cache. Only for repos with caps.explorerLastCommits.
 */
export function requestLastCommits(repo: RepoInfo, paths: string[]) {
  if (!repoCaps(repo).explorerLastCommits || !paths.length) return
  const id = repo.id
  const s = stateOf(id)
  const head = headKey(id)
  if (s.lastHead !== head) {
    s.lastHead = head
    s.last = new Map()
    lastAsked.set(id, new Set())
  }
  const asked = lastAsked.get(id) ?? new Set<string>()
  lastAsked.set(id, asked)
  let p = lastPending.get(id)
  if (!p) lastPending.set(id, (p = { paths: new Set(), timer: null }))
  for (const x of paths) if (!asked.has(x) && !s.last.has(x)) p.paths.add(x)
  if (!p.paths.size) return
  if (p.timer) clearTimeout(p.timer)
  p.timer = setTimeout(() => void flushLastCommits(repo), LAST_COMMITS_DEBOUNCE)
}

const headKey = (id: string) => {
  const st = ui.status[id]
  return st ? `${st.branch}@${st.headShort}` : ''
}

async function flushLastCommits(repo: RepoInfo) {
  const id = repo.id
  const p = lastPending.get(id)
  if (!p) return
  p.timer = null
  const s = stateOf(id)
  const gen = s.gen
  const head = s.lastHead
  const asked = lastAsked.get(id) ?? new Set<string>()
  const all = [...p.paths].filter((x) => !asked.has(x))
  p.paths.clear()
  for (const x of all) asked.add(x)
  for (let i = 0; i < all.length; i += LAST_COMMITS_BATCH) {
    const batch = all.slice(i, i + LAST_COMMITS_BATCH)
    try {
      const res = await api.explorerLastCommits(id, batch)
      if (!isCurrent(id, gen) || explorers[id] !== s || s.lastHead !== head) return
      const next = new Map(s.last)
      for (const [path, c] of Object.entries(res ?? {})) next.set(path, { rev: c.shortHash || c.hash.slice(0, 7), time: c.time, author: c.author, subject: c.subject })
      s.last = next
    } catch {
      // Not fatal: the column stays empty; allow a later retry of these paths.
      for (const x of batch) asked.delete(x)
      return
    }
  }
}

// ---------------------------------------------------------------- selection

/** Selects the folder shown in the file table. */
export function selectDir(id: string, dir: string) {
  const s = stateOf(id)
  if (s.dir === dir) return
  s.dir = dir
  s.selected = []
  s.focus = ''
  schedulePrefs(id)
}

export function setExpanded(id: string, path: string, open: boolean) {
  const s = stateOf(id)
  const has = s.expanded.includes(path)
  if (open && !has) s.expanded = [...s.expanded, path]
  else if (!open && has) s.expanded = s.expanded.filter((p) => p !== path)
  else return
  schedulePrefs(id)
}

/**
 * Shows the explorer of the repo with `path` selected (used by the console's file links): the
 * folder shown keeps its place when it contains the file, else the file's folder is selected;
 * its folders are expanded and a name filter that would hide it is cleared.
 */
export function explorerSelect(repoId: string, path: string): void {
  const p = path.replace(/\\/g, '/').replace(/^\.?\/+/, '').replace(/\/+$/, '')
  if (!p || !repoById(repoId)) return
  const s = stateOf(repoId)
  // A pick, not a bare view change: the dock restores a maximized group and shows hidden Dirs/Files
  // even when the view already is the explorer.
  pickView(repoId, 'explorer')
  const parent = p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : ''
  if (!(s.dir === '' || p.startsWith(s.dir + '/'))) s.dir = parent
  const open = new Set(s.expanded)
  for (const a of ancestors(p)) open.add(a)
  if (parent) open.add(parent)
  s.expanded = [...open]
  s.selected = [p]
  s.focus = p
  revealInFilter(s, p)
  s.scrollReq++
  schedulePrefs(repoId)
}

/**
 * Loosens the filters just enough for `path`'s row to show: a name filter that hides it is cleared,
 * its state toggle is switched on, and its type group / extension is added to a type filter.
 */
function revealInFilter(s: RepoExplorer, p: string) {
  const e = s.byPath.get(p)
  const r = s.remote.get(p)
  const name = p.slice(p.lastIndexOf('/') + 1)
  const ext = fileExt(name)
  const row = { path: p, dir: !!e?.dir, local: e?.local ?? '', lastRev: '', author: '', lockOwner: '', size: 0, name, relDir: '', ext: e?.dir ? '' : ext, group: e?.dir ? 'other' : fileGroup(name), remote: r } as Row
  const f = s.filter
  if (f.query && !typeNameShown({ ...f, groups: null, exts: null }, row)) f.query = ''
  if (f.groups && !f.groups.includes(row.group)) f.groups = [...f.groups, row.group]
  if (f.exts && !f.exts.includes(row.ext)) f.exts = [...f.exts, row.ext]
  if (!stateShown(f, row)) {
    if (row.local) setButton(f, buttonOf(row.local), true)
    else f.states.remote = true
  }
}

// ---------------------------------------------------------------- preferences

interface StoredPrefs {
  v: 1
  filter?: Partial<ExplorerFilter>
  sort?: { col: SortCol; dir: SortDir }
  widths?: Partial<Record<ColumnId, number>>
  dir?: string
  expanded?: string[]
}

const SORT_COLS: SortCol[] = ['name', 'local', 'remote', 'rev', 'relDir', 'author', 'lock']
const prefTimers = new Map<string, ReturnType<typeof setTimeout>>()

/** Applies stored preferences, ignoring anything malformed. Exported for tests. */
export function applyPrefs(s: RepoExplorer, raw: string) {
  if (!raw) return
  let p: StoredPrefs
  try {
    p = JSON.parse(raw)
  } catch {
    return
  }
  if (!p || typeof p !== 'object') return
  const f = defaultFilter()
  if (p.filter && typeof p.filter === 'object') {
    const st = p.filter.states
    if (st && typeof st === 'object') for (const k of Object.keys(f.states) as (keyof ExplorerFilter['states'])[]) if (typeof st[k] === 'boolean') f.states[k] = st[k]
    if (Array.isArray(p.filter.groups)) f.groups = p.filter.groups.filter((g): g is FileGroup => FILE_GROUPS.includes(g as FileGroup))
    if (Array.isArray(p.filter.exts)) f.exts = p.filter.exts.filter((x): x is string => typeof x === 'string').slice(0, 200)
    if (typeof p.filter.query === 'string') f.query = p.filter.query.slice(0, 200)
  }
  s.filter = f
  if (p.sort && SORT_COLS.includes(p.sort.col) && (p.sort.dir === 'asc' || p.sort.dir === 'desc')) s.sort = { col: p.sort.col, dir: p.sort.dir }
  if (p.widths && typeof p.widths === 'object') {
    const w = { ...DEFAULT_WIDTHS }
    for (const k of Object.keys(w) as ColumnId[]) {
      const v = p.widths[k]
      if (typeof v === 'number' && Number.isFinite(v)) w[k] = Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, Math.round(v)))
    }
    s.widths = w
  }
  if (typeof p.dir === 'string') s.dir = p.dir
  if (Array.isArray(p.expanded)) s.expanded = ['', ...p.expanded.filter((x): x is string => typeof x === 'string' && x !== '')]
}

/** The preferences document (≤ 8 KB: the expanded folders are dropped first if needed). Exported for tests. */
export function prefsJson(s: RepoExplorer): string {
  const doc: StoredPrefs = {
    v: 1,
    filter: { states: { ...s.filter.states }, groups: s.filter.groups ? [...s.filter.groups] : null, exts: s.filter.exts ? [...s.filter.exts] : null, query: s.filter.query },
    sort: { ...s.sort },
    widths: { ...s.widths },
    dir: s.dir,
    expanded: s.expanded.filter((x) => x !== '').slice(0, 100),
  }
  // The backend limits UTF-8 bytes (Vietnamese names take 2–3 bytes a letter): drop expanded
  // folders (the last ones first), then the extension filter, then the name filter, until it fits.
  let json = JSON.stringify(doc)
  while (utf8Length(json) > PREFS_MAX_BYTES && doc.expanded!.length) {
    doc.expanded = doc.expanded!.slice(0, -1)
    json = JSON.stringify(doc)
  }
  if (utf8Length(json) > PREFS_MAX_BYTES && doc.filter) {
    doc.filter.exts = null
    json = JSON.stringify(doc)
  }
  if (utf8Length(json) > PREFS_MAX_BYTES) {
    doc.dir = ''
    if (doc.filter) doc.filter.query = ''
    json = JSON.stringify(doc)
  }
  return json
}

/** The backend's limit of the preferences document (SetExplorerPrefs, in UTF-8 bytes). */
export const PREFS_MAX_BYTES = 8192
const encoder = new TextEncoder()
export const utf8Length = (s: string) => encoder.encode(s).length

let prefsErrorShown = false
/** Saves the preferences; a failure is reported once per session (later ones only in the console). */
function savePrefs(id: string, s: RepoExplorer) {
  void api.setExplorerPrefs(id, prefsJson(s)).catch((e) => {
    console.warn('explorer prefs not saved', id, e)
    if (prefsErrorShown) return
    prefsErrorShown = true
    toast('error', t('explorer.prefsFailed'), translateError(errText(e)))
  })
}

async function loadPrefs(id: string, s: RepoExplorer) {
  if (s.prefsLoaded) return
  s.prefsLoaded = true
  try {
    const raw = await api.explorerPrefs(id)
    if (explorers[id] !== s) return
    applyPrefs(s, raw)
  } catch {
    /* defaults */
  }
}

/** Saves the repo's preferences soon (debounced). */
export function schedulePrefs(id: string) {
  const s = explorers[id]
  if (!s?.prefsLoaded) return
  const t = prefTimers.get(id)
  if (t) clearTimeout(t)
  prefTimers.set(
    id,
    setTimeout(() => {
      prefTimers.delete(id)
      if (explorers[id] !== s) return
      savePrefs(id, s)
    }, PREFS_SAVE_DELAY),
  )
}

export function setFilter(id: string, fn: (f: ExplorerFilter) => void) {
  const s = stateOf(id)
  fn(s.filter)
  schedulePrefs(id)
}

export function setSort(id: string, col: SortCol) {
  const s = stateOf(id)
  s.sort = s.sort.col === col ? { col, dir: s.sort.dir === 'asc' ? 'desc' : 'asc' } : { col, dir: 'asc' }
  schedulePrefs(id)
}

export function setWidth(id: string, col: ColumnId, w: number, save = true) {
  const s = stateOf(id)
  s.widths = { ...s.widths, [col]: Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, Math.round(w))) }
  if (save) schedulePrefs(id)
}

export { STATE_BUTTONS }

/** Drops the repo's explorer (tab closed). A preferences save still pending is written now. */
export function forgetExplorer(id: string) {
  const s = explorers[id]
  const t = prefTimers.get(id)
  if (t) {
    clearTimeout(t)
    prefTimers.delete(id)
    if (s) savePrefs(id, s)
  }
  cancelRemote(id)
  delete explorers[id]
  visible.delete(id)
  lru = lru.filter((x) => x !== id)
  loads.delete(id)
  const p = lastPending.get(id)
  if (p?.timer) clearTimeout(p.timer)
  lastPending.delete(id)
  lastAsked.delete(id)
}
