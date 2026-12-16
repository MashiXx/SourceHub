// Pure logic of the SVN repository browser: URL display, the flattened tree rows and the revision field.
import type { vcs } from '../../../wailsjs/go/models'

export type RemoteEntry = Pick<vcs.RemoteEntry, 'name' | 'kind' | 'size' | 'rev' | 'author' | 'time' | 'lock' | 'url'>

/** Loaded state of one folder. `entries` is null until the first listing arrived. */
export interface DirState {
  entries: RemoteEntry[] | null
  loading: boolean
  error: string
}

export type TreeRow =
  | { type: 'entry'; url: string; name: string; depth: number; isDir: boolean; expanded: boolean; entry: RemoteEntry | null }
  | { type: 'loading'; url: string; depth: number }
  | { type: 'error'; url: string; depth: number; error: string }
  | { type: 'empty'; url: string; depth: number }

/** Repository path of `url` below `root` ("/trunk/a b.txt"; "/" for the root), percent-decoded for display. */
export function repoPath(root: string, url: string): string {
  const r = root.replace(/\/+$/, '')
  let rest = url.startsWith(r) ? url.slice(r.length) : url
  rest = rest.replace(/\/+$/, '')
  try {
    rest = decodeURIComponent(rest)
  } catch {
    /* keep the escaped form */
  }
  return rest === '' ? '/' : rest
}

/** Breadcrumb of `url`: the root, then one entry per path segment. */
export function crumbs(root: string, url: string): { label: string; url: string }[] {
  const r = root.replace(/\/+$/, '')
  const res = [{ label: '/', url: r }]
  const rest = url.startsWith(r) ? url.slice(r.length).replace(/^\/+|\/+$/g, '') : ''
  if (!rest) return res
  let cur = r
  for (const seg of rest.split('/')) {
    cur += '/' + seg
    let label = seg
    try {
      label = decodeURIComponent(seg)
    } catch {
      /* keep */
    }
    res.push({ label, url: cur })
  }
  return res
}

/**
 * The rows of the tree: the root, then — depth first — the listed entries of every expanded folder
 * (a folder that is loading or failed gets a status row under it).
 */
export function flatten(root: string, dirs: Record<string, DirState | undefined>, expanded: ReadonlySet<string>): TreeRow[] {
  const rows: TreeRow[] = []
  const walk = (url: string, depth: number) => {
    const d = dirs[url]
    if (!d) return
    if (d.error) rows.push({ type: 'error', url, depth, error: d.error })
    else if (d.loading && !d.entries) rows.push({ type: 'loading', url, depth })
    if (!d.entries) return
    if (!d.entries.length && !d.loading) rows.push({ type: 'empty', url, depth })
    for (const e of d.entries) {
      const isDir = e.kind === 'dir'
      const open = isDir && expanded.has(e.url)
      rows.push({ type: 'entry', url: e.url, name: e.name, depth, isDir, expanded: open, entry: e })
      if (open) walk(e.url, depth + 1)
    }
  }
  rows.push({ type: 'entry', url: root, name: '/', depth: 0, isDir: true, expanded: expanded.has(root), entry: null })
  if (expanded.has(root)) walk(root, 1)
  return rows
}

/**
 * Revision field of the browser: "" and HEAD (any case) mean the newest revision (returned as ""), a number may carry
 * an "r" prefix. null when the text is neither (the backend refuses it too).
 */
export function normalizeRev(input: string): string | null {
  const v = input.trim()
  if (!v || v.toLowerCase() === 'head') return ''
  const m = /^r?(\d{1,18})$/i.exec(v)
  return m ? m[1] : null
}

/** The new selection after moving by `delta` rows (Arrow keys), clamped; -1 when there are no rows. */
export function moveIndex(cur: number, delta: number, count: number): number {
  if (count <= 0) return -1
  if (cur < 0) return delta >= 0 ? 0 : count - 1
  return Math.min(count - 1, Math.max(0, cur + delta))
}
