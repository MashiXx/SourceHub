// One-list Changes panel (IntelliJ-style): each changed path is one row with a checkbox. Ticked =
// staged (Git) / marked for commit (SVN); a Git file with staged and unstaged parts is "mixed".
// Pure helpers, unit-tested (changes-rows.test.ts).
import type { FileChange } from '../api'

export type Check = 'on' | 'off' | 'mixed'

export interface ChangeRow {
  /** What the row shows (path, kind, rename, changelist, lock): the index's view, a conflict first. */
  file: FileChange
  check: Check
  unstaged?: FileChange
  staged?: FileChange
  /** 'changes' | 'new' | 'cl:<changelist>' */
  group: string
}

const isNew = (k: string) => k === 'untracked' || k === 'added'

function groupOf(file: FileChange): string {
  if (file.changelist) return `cl:${file.changelist}`
  return isNew(file.kind) ? 'new' : 'changes'
}

/** Group order: changes, then changelists by name, then new files. */
function groupRank(g: string): [number, string] {
  if (g === 'changes') return [0, '']
  if (g === 'new') return [2, '']
  return [1, g.slice(3).toLowerCase()]
}

const cmp = (a: string, b: string) => {
  const x = a.toLowerCase()
  const y = b.toLowerCase()
  return x < y ? -1 : x > y ? 1 : a < b ? -1 : a > b ? 1 : 0
}
const baseOf = (p: string) => p.slice(p.lastIndexOf('/') + 1)
/** By file name (what the row shows first), then by path. */
const byPath = (a: string, b: string) => cmp(baseOf(a), baseOf(b)) || cmp(a, b)

/** Merges the status' two lists into rows, grouped and sorted by file name (then path) within a group. */
export function changeRows(unstaged: FileChange[], staged: FileChange[]): ChangeRow[] {
  const byKey = new Map<string, { unstaged?: FileChange; staged?: FileChange }>()
  for (const s of staged) byKey.set(s.path, { ...byKey.get(s.path), staged: s })
  for (const u of unstaged) byKey.set(u.path, { ...byKey.get(u.path), unstaged: u })
  const rows: ChangeRow[] = []
  for (const parts of byKey.values()) {
    const { unstaged: u, staged: s } = parts
    const base = s ?? u!
    const conflict = u?.kind === 'conflicted' ? u : s?.kind === 'conflicted' ? s : undefined
    const file: FileChange = { ...base, kind: conflict ? 'conflicted' : base.kind, changelist: u?.changelist ?? s?.changelist } as FileChange
    const check: Check = s && u ? 'mixed' : s ? 'on' : 'off'
    rows.push({ file, check, unstaged: u, staged: s, group: groupOf(file) })
  }
  return rows.sort((a, b) => {
    const [ra, na] = groupRank(a.group)
    const [rb, nb] = groupRank(b.group)
    return ra - rb || (na < nb ? -1 : na > nb ? 1 : 0) || byPath(a.file.path, b.file.path)
  })
}

/** A group's (or any set of rows') checkbox: on when all are on, off when none has a staged part. */
export function groupCheck(rows: ChangeRow[]): Check {
  if (!rows.length) return 'off'
  if (rows.every((r) => r.check === 'on')) return 'on'
  if (rows.every((r) => r.check === 'off')) return 'off'
  return 'mixed'
}

/**
 * What ticking `rows` does: when every row is already on, unstage them (their staged parts); else
 * stage the unstaged parts of the rows that are not fully on.
 */
export function toggleTargets(rows: ChangeRow[]): { action: 'stage' | 'unstage'; files: FileChange[] } {
  if (rows.length && rows.every((r) => r.check === 'on')) return { action: 'unstage', files: rows.map((r) => r.staged!) }
  return { action: 'stage', files: rows.filter((r) => r.check !== 'on' && r.unstaged).map((r) => r.unstaged!) }
}
