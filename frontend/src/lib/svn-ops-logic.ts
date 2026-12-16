// Pure helpers of the SVN branch/tag, switch, merge, lock and changelist dialogs (the backend validates again).

export type NameProblem = 'empty' | 'segment' | 'chars'

/** Why `name` can't be a branch/tag folder name below branches/ or tags/ ("release/1.0" is fine), or null. */
export function refNameProblem(name: string): NameProblem | null {
  const n = name.trim()
  if (!n) return 'empty'
  if (/[\\\u0000-\u001f\u007f]/.test(n)) return 'chars'
  const segs = n.split('/')
  if (segs.some((s) => s === '' || s === '.' || s === '..' || s.trim() !== s)) return 'segment'
  return null
}

/** URL of `name` below the branches/tags folder `base` (each segment percent-encoded). */
export function refUrl(base: string, name: string): string {
  return `${base.replace(/\/+$/, '')}/${name.trim().split('/').map(encodeURIComponent).join('/')}`
}

/** `url@rev` source of a copy; no peg when rev is empty (the newest revision). */
export function copySource(url: string, rev: string): string {
  const r = rev.trim().replace(/^r/i, '')
  if (r) return `${url}@${r}`
  // A last segment holding a literal "@" would be read as a peg: end the URL with an empty one.
  return /@[^/]*$/.test(url) ? `${url}@` : url
}

export type RevProblem = 'empty' | 'invalid' | 'order'
export type MergeMode = 'auto' | 'range' | 'changes'

/** "100:120" range or "105,107" list of revisions typed for a manual merge; null when valid. */
export function mergeRevProblem(mode: MergeMode, text: string): RevProblem | null {
  if (mode === 'auto') return null
  const v = text.trim()
  if (!v) return 'empty'
  if (mode === 'range') {
    const m = /^r?(\d+):r?(\d+)$/.exec(v)
    return m ? null : 'invalid'
  }
  return /^-?r?\d+(\s*,\s*-?r?\d+)*$/.test(v) ? null : 'invalid'
}

/** The `revs` argument of the backend for a manual merge: "100:120" or "-c 105,107". */
export function mergeRevsArg(mode: MergeMode, text: string): string {
  const v = text.trim().replace(/\s+/g, '').replace(/r/gi, '')
  return mode === 'range' ? v : `-c ${v}`
}

/** A URL a user can paste (scheme://…) or a repository-relative "^/…" path. */
export function urlProblem(u: string): 'empty' | 'invalid' | null {
  const v = u.trim()
  if (!v) return 'empty'
  return /^([a-z][a-z0-9+.-]*:\/\/\S+|\^\/\S*)$/i.test(v) ? null : 'invalid'
}

export interface ChangelistGroup<T> { name: string; files: T[] }

/**
 * Splits files into groups for the Local Changes list: files in no changelist first (name ""),
 * then one group per changelist in name order. With no changelist at all there is one unnamed group.
 */
export function groupByChangelist<T extends { changelist?: string }>(files: T[]): ChangelistGroup<T>[] {
  const by = new Map<string, T[]>()
  for (const f of files) {
    const k = f.changelist ?? ''
    if (!by.has(k)) by.set(k, [])
    by.get(k)!.push(f)
  }
  return [...by.entries()]
    .sort(([a], [b]) => (a === b ? 0 : a === '' ? -1 : b === '' ? 1 : a.localeCompare(b)))
    .map(([name, fs]) => ({ name, files: fs }))
}

/** Files ordered group by group (see groupByChangelist). */
export function orderByChangelist<T extends { changelist?: string }>(files: T[]): T[] {
  return groupByChangelist(files).flatMap((g) => g.files)
}

/** Distinct changelist names of a status (for suggestions). */
export function changelistNames(lists: { changelist?: string }[][]): string[] {
  const s = new Set<string>()
  for (const l of lists) for (const f of l) if (f.changelist) s.add(f.changelist)
  return [...s].sort((a, b) => a.localeCompare(b))
}

export interface PropPreset { name: string; kind: 'text' | 'multiline' | 'choice' | 'flag'; choices?: string[] }

/** Properties the dialog offers directly. svn:needs-lock takes any non-empty value ("*" by convention). */
export const PROP_PRESETS: PropPreset[] = [
  { name: 'svn:ignore', kind: 'multiline' },
  { name: 'svn:externals', kind: 'multiline' },
  { name: 'svn:eol-style', kind: 'choice', choices: ['native', 'LF', 'CRLF', 'CR'] },
  { name: 'svn:mime-type', kind: 'text' },
  { name: 'svn:needs-lock', kind: 'flag' },
]

/** Property names svn accepts: letters, digits, "_", ":", ".", "-", not starting with a digit/dash/dot. */
export function propNameProblem(name: string): 'empty' | 'invalid' | null {
  if (!name) return 'empty'
  return /^[A-Za-z_:][A-Za-z0-9_:.-]*$/.test(name) ? null : 'invalid'
}
