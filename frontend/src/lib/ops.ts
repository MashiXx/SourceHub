// Pure helpers for remote operations and history ref labels.

export interface Progress { phase: string; percent: number | null }

const progressRe = /^(.*?):\s+(\d{1,3})%/

/**
 * Parses a git progress line ("Receiving objects:  45% (450/1000)") into
 * phase + percent. Non-progress text yields `{ phase: line.trim(), percent: null }`.
 */
export function lastProgress(line: string): Progress {
  // git rewrites progress in place with \r; keep only the latest segment.
  const parts = line.split(/[\r\n]+/).map((s) => s.trim()).filter(Boolean)
  const last = parts[parts.length - 1] ?? ''
  const m = progressRe.exec(last)
  if (m) return { phase: m[1].trim(), percent: Math.min(100, Number(m[2])) }
  return { phase: last, percent: null }
}

export type RefKind = 'head' | 'branch' | 'remote' | 'tag'
export interface RefChip { label: string; kind: RefKind }

/** Classifies one entry of `git log --format=%D` (refs are comma-split by the backend). */
export function refChip(ref: string, remotes: string[] = ['origin', 'upstream']): RefChip {
  const r = ref.trim()
  if (r.startsWith('HEAD -> ')) return { label: r.slice(8), kind: 'head' }
  if (r === 'HEAD') return { label: 'HEAD', kind: 'head' }
  if (r.startsWith('tag: ')) return { label: r.slice(5), kind: 'tag' }
  if (r.startsWith('refs/remotes/')) return { label: r.slice(13), kind: 'remote' }
  const slash = r.indexOf('/')
  if (slash > 0 && remotes.includes(r.slice(0, slash))) return { label: r, kind: 'remote' }
  return { label: r, kind: 'branch' }
}
