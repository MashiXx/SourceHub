// Pure helpers of the Blame view: consecutive lines of one commit form a group (the gutter shows
// the commit once, on the group's first line).
import type { BlameLine } from '../api'

export interface BlameGroup {
  /** 0-based index of the group's first line in the file. */
  start: number
  count: number
  hash: string
  author: string
  time: number
  summary: string
  uncommitted: boolean
}

/** Groups consecutive lines that share a commit (or all being uncommitted). */
export function groupBlame(lines: readonly BlameLine[]): BlameGroup[] {
  const groups: BlameGroup[] = []
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i]
    const last = groups[groups.length - 1]
    if (last && last.uncommitted === l.uncommitted && last.hash === l.hash) {
      last.count++
      continue
    }
    groups.push({ start: i, count: 1, hash: l.hash, author: l.author, time: l.time, summary: l.summary, uncommitted: l.uncommitted })
  }
  return groups
}

/** Short display form of a commit id: 8 hex digits of a Git hash, "r123" for an SVN revision. */
export function shortId(hash: string): string {
  return /^\d+$/.test(hash) ? 'r' + hash : hash.slice(0, 8)
}

/** Stable hue (0-359) per commit, so lines of the same commit share a colour stripe. */
export function commitHue(hash: string): number {
  let h = 0
  for (let i = 0; i < hash.length; i++) h = (h * 31 + hash.charCodeAt(i)) >>> 0
  return h % 360
}

/** Index of the group holding 0-based line `line` (binary search; groups are ordered and contiguous). */
export function groupAt(groups: readonly BlameGroup[], line: number): number {
  let lo = 0
  let hi = groups.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    const g = groups[mid]
    if (line < g.start) hi = mid - 1
    else if (line >= g.start + g.count) lo = mid + 1
    else return mid
  }
  return -1
}
