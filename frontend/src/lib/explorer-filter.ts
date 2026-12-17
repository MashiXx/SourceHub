// Pure logic of the project explorer: the folder tree with counts, the recursive file rows of a
// folder, the state / type / name filters, the toggle-button counts and sorting.
import { fileExt, fileGroup, type FileGroup } from './filetypes'

/** vcs.ExplorerEntry (Local: see LocalState). */
export interface Entry {
  path: string
  dir: boolean
  local: string
  lastRev: string
  author: string
  lockOwner: string
  size: number
}
/** vcs.ExplorerRemote: what the next update / pull changes. */
export interface RemoteEntry {
  path: string
  state: string
  rev: string
}

export type LocalState = 'unchanged' | 'modified' | 'added' | 'deleted' | 'missing' | 'renamed' | 'untracked' | 'ignored' | 'conflicted' | 'replaced'

/** The state toggle buttons, in toolbar order. One button covers several states (see buttonOf). */
export const STATE_BUTTONS = ['unchanged', 'modified', 'added', 'untracked', 'ignored', 'missing', 'conflicted', 'remote'] as const
export type StateButton = (typeof STATE_BUTTONS)[number]

export type ExplorerFilter = {
  /** Shown states. A row shows when its local state is on, or it changed on the server and `remote` is on. */
  states: Record<LocalState | 'remote', boolean>
  /** null = every group. */
  groups: FileGroup[] | null
  /** null = every extension. */
  exts: string[] | null
  /** Name filter: a substring, or a wildcard pattern (* ?) matched against the whole name; case-insensitive. */
  query: string
}

export function defaultFilter(): ExplorerFilter {
  return {
    states: {
      unchanged: true, modified: true, added: true, deleted: true, missing: true, renamed: true,
      untracked: true, ignored: false, conflicted: true, replaced: true, remote: true,
    },
    groups: null,
    exts: null,
    query: '',
  }
}

/** The toggle button a local state belongs to ("" = only on the server). */
export function buttonOf(local: string): StateButton {
  switch (local) {
    case 'renamed':
    case 'replaced':
    case 'modified':
      return 'modified'
    case 'deleted':
    case 'missing':
      return 'missing'
    case 'added':
    case 'untracked':
    case 'ignored':
    case 'conflicted':
    case 'unchanged':
      return local
    default:
      return local ? 'modified' : 'remote'
  }
}

/** Sets one toggle button: every state it covers. */
export function setButton(f: ExplorerFilter, b: StateButton, on: boolean) {
  const states: (LocalState | 'remote')[] =
    b === 'modified' ? ['modified', 'renamed', 'replaced'] : b === 'missing' ? ['missing', 'deleted'] : [b]
  for (const s of states) f.states[s] = on
}

export function buttonOn(f: ExplorerFilter, b: StateButton): boolean {
  return b === 'modified' ? f.states.modified : b === 'missing' ? f.states.missing : f.states[b]
}

// ---------------------------------------------------------------- folder tree

export interface DirNode {
  name: string
  /** "" for the root. */
  path: string
  /** Files below, recursive (ignored ones are not counted: they are hidden by default). */
  count: number
  /** Some entry below has a local change (anything but unchanged / ignored). */
  changed: boolean
  children: DirNode[]
}

const isChange = (local: string) => local !== 'unchanged' && local !== 'ignored' && local !== ''

/**
 * Entries that are rows of the file table: files, and folders the snapshot does not expand
 * (Git's ignored folder, a submodule, an empty folder). Folders with entries below are tree nodes.
 */
export function leafSet(entries: readonly Entry[]): Set<string> {
  const parents = new Set<string>()
  for (const e of entries) {
    const i = e.path.lastIndexOf('/')
    if (i > 0) parents.add(e.path.slice(0, i))
  }
  const leaves = new Set<string>()
  for (const e of entries) if (!e.dir || !parents.has(e.path)) leaves.add(e.path)
  return leaves
}

export function dirTree(entries: readonly Entry[]): DirNode {
  const root: DirNode = { name: '', path: '', count: 0, changed: false, children: [] }
  const nodes = new Map<string, DirNode>([['', root]])
  const leaves = leafSet(entries)
  const node = (path: string): DirNode => {
    let n = nodes.get(path)
    if (n) return n
    const i = path.lastIndexOf('/')
    const parent = node(i < 0 ? '' : path.slice(0, i))
    n = { name: path.slice(i + 1), path, count: 0, changed: false, children: [] }
    parent.children.push(n)
    nodes.set(path, n)
    return n
  }
  for (const e of entries) {
    const leaf = leaves.has(e.path)
    if (e.dir && !leaf) {
      node(e.path)
      if (isChange(e.local)) node(e.path).changed = true
      continue
    }
    if (e.dir && e.local === 'ignored') continue // an ignored folder: a row, not a node
    if (e.dir && leaf && e.local !== 'ignored') node(e.path) // submodule / empty folder: also a node
    const i = e.path.lastIndexOf('/')
    const parentPath = i < 0 ? '' : e.path.slice(0, i)
    // Walk up once per entry: O(entries × depth).
    const counted = e.local !== 'ignored' && !e.dir
    const changed = isChange(e.local)
    if (!counted && !changed) {
      node(parentPath)
      continue
    }
    for (let p: string | null = parentPath; p !== null; p = p === '' ? null : p.slice(0, Math.max(0, p.lastIndexOf('/')))) {
      const n = node(p)
      if (counted) n.count++
      if (changed) n.changed = true
    }
  }
  const sortRec = (n: DirNode) => {
    n.children.sort((a, b) => cmpName(a.name, b.name))
    n.children.forEach(sortRec)
  }
  sortRec(root)
  return root
}

export function findDir(root: DirNode, path: string): DirNode | undefined {
  if (path === '') return root
  let cur: DirNode | undefined = root
  let acc = ''
  for (const seg of path.split('/')) {
    acc = acc ? `${acc}/${seg}` : seg
    cur = cur.children.find((c) => c.path === acc)
    if (!cur) return undefined
  }
  return cur
}

export interface DirRow {
  node: DirNode
  depth: number
  expanded: boolean
  hasChildren: boolean
}

/** Rows of the folder tree: the root, then depth first the children of every expanded folder. */
export function flattenDirs(root: DirNode, expanded: ReadonlySet<string>): DirRow[] {
  const rows: DirRow[] = []
  const walk = (n: DirNode, depth: number) => {
    const open = expanded.has(n.path) && n.children.length > 0
    rows.push({ node: n, depth, expanded: open, hasChildren: n.children.length > 0 })
    if (open) for (const c of n.children) walk(c, depth + 1)
  }
  walk(root, 0)
  return rows
}

/** Folder paths from the root down to `path`'s parent (to expand so `path` is visible). */
export function ancestors(path: string): string[] {
  const out = ['']
  const segs = path.split('/').filter(Boolean)
  for (let i = 1; i < segs.length; i++) out.push(segs.slice(0, i).join('/'))
  return out
}

// ---------------------------------------------------------------- file rows

export interface Row extends Entry {
  name: string
  /** Folder of the row relative to the selected folder ("" = directly in it). */
  relDir: string
  ext: string
  group: FileGroup
  remote?: RemoteEntry
  /** Commit time of the last revision (Git, from ExplorerLastCommits): sorts the Last Rev column. */
  revTime?: number
}

const under = (path: string, dir: string) => dir === '' || path.startsWith(dir + '/')
const nameOf = (p: string) => p.slice(p.lastIndexOf('/') + 1)

function toRow(e: Entry, dir: string, remote: RemoteEntry | undefined): Row {
  const name = nameOf(e.path)
  const rel = dir === '' ? e.path : e.path.slice(dir.length + 1)
  const j = rel.lastIndexOf('/')
  return { ...e, name, relDir: j < 0 ? '' : rel.slice(0, j), ext: e.dir ? '' : fileExt(name), group: e.dir ? 'other' : fileGroup(name), remote }
}

function nameMatcher(query: string): (name: string) => boolean {
  const q = query.trim().toLowerCase()
  if (!q) return () => true
  if (/[*?]/.test(q)) {
    const re = new RegExp('^' + q.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*').replace(/\?/g, '.') + '$')
    return (n) => re.test(n.toLowerCase())
  }
  return (n) => n.toLowerCase().includes(q)
}

/** Type and name filters (not the state toggles). */
function typeAndName(f: ExplorerFilter): (r: Row) => boolean {
  const byName = nameMatcher(f.query)
  const groups = f.groups ? new Set(f.groups) : null
  const exts = f.exts ? new Set(f.exts) : null
  return (r) => (!groups || groups.has(r.group)) && (!exts || exts.has(r.ext)) && byName(r.name)
}

export function stateShown(f: ExplorerFilter, r: Row): boolean {
  if (r.remote && f.states.remote) return true
  // The button decides: "missing" also covers deleted, "modified" also renamed and replaced.
  return !!r.local && buttonOn(f, buttonOf(r.local))
}

/**
 * Every row below `dir` (recursive), with its remote state, before any filter. `leaves` (leafSet of
 * the snapshot) can be passed in: it only changes with the snapshot.
 */
export function rowsUnder(entries: readonly Entry[], dir: string, remote: ReadonlyMap<string, RemoteEntry>, leaves: ReadonlySet<string> = leafSet(entries)): Row[] {
  const out: Row[] = []
  const seen = new Set<string>()
  for (const e of entries) {
    if (!leaves.has(e.path) || !under(e.path, dir) || e.path === dir) continue
    seen.add(e.path)
    out.push(toRow(e, dir, remote.get(e.path)))
  }
  // Files that exist only on the server (added there).
  for (const [p, r] of remote) {
    if (seen.has(p) || !under(p, dir) || p === dir) continue
    out.push(toRow({ path: p, dir: false, local: '', lastRev: '', author: '', lockOwner: '', size: 0 }, dir, r))
  }
  return out
}

/** The rows that pass every filter (keeps their order). */
export function applyFilter(rows: readonly Row[], f: ExplorerFilter): Row[] {
  const keep = typeAndName(f)
  return rows.filter((r) => keep(r) && stateShown(f, r))
}

/** Changed rows (modified, added, deleted, untracked, conflicted...) the state, type or name filter hides. */
export function hiddenChanged(rows: readonly Row[], f: ExplorerFilter): number {
  const keep = typeAndName(f)
  let n = 0
  for (const r of rows) if (isChange(r.local) && !(keep(r) && stateShown(f, r))) n++
  return n
}

/** Minimal change that shows every hidden changed row: its state buttons on, name and type filters cleared if they hide one. */
export function revealHidden(rows: readonly Row[], f: ExplorerFilter) {
  const keep = typeAndName(f)
  let byType = false
  for (const r of rows) {
    if (!isChange(r.local) || (keep(r) && stateShown(f, r))) continue
    if (!keep(r)) byType = true
    setButton(f, buttonOf(r.local), true)
  }
  if (byType) {
    f.query = ''
    f.groups = null
    f.exts = null
  }
}

/** Rows each toggle button would show, after the type and name filters (not the toggles). */
export function countStates(rows: readonly Row[], f: ExplorerFilter): Record<StateButton, number> {
  const c = Object.fromEntries(STATE_BUTTONS.map((b) => [b, 0])) as Record<StateButton, number>
  const keep = typeAndName(f)
  for (const r of rows) {
    if (!keep(r)) continue
    if (r.local) c[buttonOf(r.local)]++
    if (r.remote) c.remote++
  }
  return c
}

/** The rows of the file table for folder `dir` (recursive) after every filter. */
export function filesUnder(entries: readonly Entry[], dir: string, f: ExplorerFilter, remote: ReadonlyMap<string, RemoteEntry>): Row[] {
  return applyFilter(rowsUnder(entries, dir, remote), f)
}

/** Rows each toggle button would show under `dir`, after the type and name filters. */
export function stateCounts(entries: readonly Entry[], dir: string, f: ExplorerFilter, remote: ReadonlyMap<string, RemoteEntry>): Record<StateButton, number> {
  return countStates(rowsUnder(entries, dir, remote), f)
}

/** Whether the type and name filters let the row through (state toggles aside). */
export function typeNameShown(f: ExplorerFilter, r: Row): boolean {
  return typeAndName(f)(r)
}

/** Extensions of the snapshot's files, most frequent first (ties alphabetical). */
export function extsPresent(entries: readonly Entry[]): string[] {
  const n = new Map<string, number>()
  for (const e of entries) {
    if (e.dir) continue
    const x = fileExt(e.path)
    if (x) n.set(x, (n.get(x) ?? 0) + 1)
  }
  return [...n.entries()].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0)).map(([x]) => x)
}

// ---------------------------------------------------------------- sorting

export type SortCol = 'name' | 'local' | 'remote' | 'rev' | 'relDir' | 'author' | 'lock'
export type SortDir = 'asc' | 'desc'

const STATE_RANK: Record<string, number> = {
  conflicted: 0, modified: 1, renamed: 2, replaced: 3, added: 4, deleted: 5, missing: 6, untracked: 7, unchanged: 8, ignored: 9, '': 10,
}
const REMOTE_RANK: Record<string, number> = { modified: 0, added: 1, deleted: 2 }

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
function cmpName(a: string, b: string): number {
  return collator.compare(a, b) || (a < b ? -1 : a > b ? 1 : 0)
}

function revKey(r: Row): number {
  if (r.revTime !== undefined) return r.revTime
  const n = Number(r.lastRev)
  return r.lastRev && Number.isFinite(n) ? n : -1
}

function primary(col: SortCol, a: Row, b: Row): number {
  switch (col) {
    case 'name': return cmpName(a.name, b.name)
    case 'local': return (STATE_RANK[a.local] ?? 1) - (STATE_RANK[b.local] ?? 1)
    case 'remote': return (a.remote ? REMOTE_RANK[a.remote.state] ?? 3 : 9) - (b.remote ? REMOTE_RANK[b.remote.state] ?? 3 : 9)
    case 'rev': {
      const x = revKey(a), y = revKey(b)
      return x !== y ? x - y : cmpName(a.lastRev, b.lastRev)
    }
    case 'relDir': return cmpName(a.relDir, b.relDir)
    case 'author': return cmpName(a.author, b.author)
    case 'lock': return cmpName(a.lockOwner, b.lockOwner)
  }
}

/** A sorted copy: by `col` in `dir`, ties by name then path (always ascending). */
export function sortRows(rows: readonly Row[], col: SortCol, dir: SortDir): Row[] {
  const sign = dir === 'asc' ? 1 : -1
  return [...rows].sort((a, b) => sign * primary(col, a, b) || cmpName(a.name, b.name) || cmpName(a.path, b.path))
}
