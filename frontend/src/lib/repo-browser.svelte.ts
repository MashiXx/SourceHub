// State of the SVN repository browser (one per repo tab): the lazily loaded folder tree at one
// revision, the selected entry and its file preview. Reads go to the backend with a token so a
// newer request (another folder, another revision, leaving the view) cancels the older one.
import { api, errText, type FileDiff, type RepoInfo } from './api'
import { withAuthRetry } from './auth.svelte'
import { errorCode } from './i18n/index.svelte'
import { loadLayout, svnLayouts } from './svn-ops.svelte'
import { normalizeRev, type DirState, type RemoteEntry } from './views/repo-browser-logic'

export interface BrowserState {
  /** Repository root URL ("" until the layout is known). */
  root: string
  /** Browsed revision: "" = HEAD, else a number. */
  rev: string
  dirs: Record<string, DirState | undefined>
  expanded: string[]
  /** URL of the selected row. */
  selected: string
  selectedEntry: RemoteEntry | null
  preview: { url: string; diff: FileDiff | null; loading: boolean; error: string } | null
  /** Error of the layout lookup (root unknown). */
  error: string
}

export const browsers = $state<Record<string, BrowserState | undefined>>({})

let seq = 0
const tokens: Record<string, { dirs: Record<string, string>; preview: string } | undefined> = {}
const gens: Record<string, number | undefined> = {}

const fresh = (): BrowserState => ({ root: '', rev: '', dirs: {}, expanded: [], selected: '', selectedEntry: null, preview: null, error: '' })
const tok = (id: string) => (tokens[id] ??= { dirs: {}, preview: '' })
const isCanceled = (e: unknown) => {
  const m = errText(e)
  return m === 'canceled' || errorCode(m) === 'canceled'
}

function cancel(token: string | undefined) {
  if (token) void api.svnBrowseCancel(token).catch(() => {})
}

/** Opens (once) the browser of a repo at its root. */
export async function openBrowser(repo: RepoInfo) {
  const id = repo.id
  if (browsers[id]?.root) {
    ensureDirs(repo)
    return
  }
  browsers[id] ??= fresh()
  const s = browsers[id]
  let l = svnLayouts[id]
  if (!l) l = await loadLayout(id)
  const st = browsers[id]
  if (!st || st !== s) return
  if (!l?.repoRoot) {
    st.error = 'svn_layout_unavailable'
    return
  }
  st.error = ''
  st.root = l.repoRoot.replace(/\/+$/, '')
  st.expanded = [st.root]
  void loadDir(repo, st.root)
}

/** Lists the expanded folders that have nothing to show (a read cancelled when the view was left). */
export function ensureDirs(repo: RepoInfo) {
  const st = browsers[repo.id]
  if (!st?.root) return
  for (const url of st.expanded) {
    const d = st.dirs[url]
    if (!d || (!d.entries && !d.loading && !d.error)) void loadDir(repo, url)
  }
}

/** (Re)lists a folder; a listing already shown stays on screen while the new one loads. */
export async function loadDir(repo: RepoInfo, url: string) {
  const id = repo.id
  const st = browsers[id]
  if (!st) return
  const gen = gens[id] ?? 0
  const prev = st.dirs[url]
  const token = `browse-${id}-${++seq}`
  cancel(tok(id).dirs[url])
  tok(id).dirs[url] = token
  st.dirs[url] = { entries: prev?.entries ?? null, loading: true, error: '' }
  const rev = st.rev
  try {
    const list = (await withAuthRetry(id, () => api.svnList(id, url, rev, token))) ?? []
    if (browsers[id] !== st || (gens[id] ?? 0) !== gen || tok(id).dirs[url] !== token) return
    st.dirs[url] = { entries: list, loading: false, error: '' }
  } catch (e) {
    if (browsers[id] !== st || (gens[id] ?? 0) !== gen || tok(id).dirs[url] !== token) return
    st.dirs[url] = isCanceled(e) ? { entries: prev?.entries ?? null, loading: false, error: '' } : { entries: prev?.entries ?? null, loading: false, error: errText(e) }
  }
}

export function toggleDir(repo: RepoInfo, url: string) {
  const st = browsers[repo.id]
  if (!st) return
  if (st.expanded.includes(url)) {
    st.expanded = st.expanded.filter((u) => u !== url)
    return
  }
  st.expanded = [...st.expanded, url]
  const d = st.dirs[url]
  if (!d || (!d.entries && !d.loading)) void loadDir(repo, url)
}

export function expandDir(repo: RepoInfo, url: string) {
  const st = browsers[repo.id]
  if (st && !st.expanded.includes(url)) toggleDir(repo, url)
}

export function collapseDir(repo: RepoInfo, url: string) {
  const st = browsers[repo.id]
  if (st?.expanded.includes(url)) st.expanded = st.expanded.filter((u) => u !== url)
}

/** Selects a row; a file is previewed (cancelling the preview still loading). */
export async function selectEntry(repo: RepoInfo, url: string, entry: RemoteEntry | null) {
  const id = repo.id
  const st = browsers[id]
  if (!st) return
  st.selected = url
  st.selectedEntry = entry
  cancel(tok(id).preview)
  tok(id).preview = ''
  if (!entry || entry.kind !== 'file') {
    st.preview = null
    return
  }
  await loadPreview(repo, entry)
}

export async function loadPreview(repo: RepoInfo, entry: RemoteEntry) {
  const id = repo.id
  const st = browsers[id]
  if (!st) return
  const token = `cat-${id}-${++seq}`
  cancel(tok(id).preview)
  tok(id).preview = token
  const gen = gens[id] ?? 0
  const rev = st.rev
  st.preview = { url: entry.url, diff: null, loading: true, error: '' }
  try {
    const diff = await withAuthRetry(id, () => api.svnCat(id, entry.url, rev, token))
    if (browsers[id] !== st || (gens[id] ?? 0) !== gen || tok(id).preview !== token) return
    st.preview = { url: entry.url, diff, loading: false, error: '' }
  } catch (e) {
    if (browsers[id] !== st || (gens[id] ?? 0) !== gen || tok(id).preview !== token) return
    st.preview = isCanceled(e) ? null : { url: entry.url, diff: null, loading: false, error: errText(e) }
  }
}

/** Browses another revision ("" / HEAD / number); false when the text is not a revision. Reloads the open folders. */
export function setBrowseRev(repo: RepoInfo, input: string): boolean {
  const id = repo.id
  const st = browsers[id]
  const r = normalizeRev(input)
  if (!st || r === null) return false
  if (r === st.rev) return true
  st.rev = r
  reloadBrowser(repo)
  return true
}

/** Reloads every expanded folder and the preview at the current revision. */
export function reloadBrowser(repo: RepoInfo) {
  const id = repo.id
  const st = browsers[id]
  if (!st?.root) return
  gens[id] = (gens[id] ?? 0) + 1
  for (const t of Object.values(tok(id).dirs)) cancel(t)
  cancel(tok(id).preview)
  tokens[id] = undefined
  st.dirs = {}
  for (const url of st.expanded) void loadDir(repo, url)
  if (st.selectedEntry?.kind === 'file') void loadPreview(repo, st.selectedEntry)
  else st.preview = null
}

/** Stops everything in flight (view left or tab closed). */
export function cancelBrowser(repoId: string) {
  const t = tokens[repoId]
  if (!t) return
  for (const x of Object.values(t.dirs)) cancel(x)
  cancel(t.preview)
}

export function forgetBrowser(repoId: string) {
  cancelBrowser(repoId)
  delete browsers[repoId]
  delete tokens[repoId]
  delete gens[repoId]
}
