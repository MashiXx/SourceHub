// Hunk and line selection for staging, unstaging and discarding parts of a file.
//
// The UI holds both full sides of a Local Changes diff (old = index or HEAD, new = working
// file or index). Instead of building a patch, it computes the NEW FULL CONTENT of the side
// being rewritten and the backend writes it after checking that side is still what was shown
// (StageLines / DiscardLines, content_changed otherwise):
//   stage   (index → working):  old side with the selected changes applied   → new index
//   unstage (HEAD → index):     new side with the selected changes reverted  → new index
//   discard (index → working):  new side with the selected changes reverted  → new working file
//
// Hunks come from the same line diff the viewer shows (line-diff.ts, on EOL-normalized lines),
// so line numbers in the editor map 1:1 to hunk lines. Content is assembled from the RAW lines
// (their own "\r\n" / "\n" kept), so line endings survive exactly.
import { lineRegions, type DiffBudget } from './line-diff'

/** A changed region: old lines [oldStart, oldEnd) were replaced by new lines [newStart, newEnd) (0-based). */
export interface Hunk {
  oldStart: number
  oldEnd: number
  newStart: number
  newEnd: number
}

/** One selectable changed line: a deleted old line or an added new line. */
export interface ChangeLine {
  hunk: number
  side: 'old' | 'new'
  /** 0-based line index in its side. */
  line: number
}

export type LineAction = 'stage' | 'unstage' | 'discard'

/** Lines with their terminators ("\n" or "\r\n"); the last one may have none. */
function splitRaw(s: string): string[] {
  const out: string[] = []
  let pos = 0
  while (pos < s.length) {
    const nl = s.indexOf('\n', pos)
    const end = nl < 0 ? s.length : nl + 1
    out.push(s.slice(pos, end))
    pos = end
  }
  return out
}

/** A line as the viewer sees it (CodeMirror normalizes "\r\n" to "\n"). */
function viewKey(line: string): string {
  return line.endsWith('\r\n') ? line.slice(0, -2) + '\n' : line
}

/**
 * Text whose lines the viewer splits exactly like splitRaw: a lone "\r" (not followed by "\n")
 * is a line break to CodeMirror but not here, so line selection is refused for such text.
 */
export function lineSelectable(text: string): boolean {
  for (let i = text.indexOf('\r'); i >= 0; i = text.indexOf('\r', i + 1)) if (text.charCodeAt(i + 1) !== 10) return false
  return true
}

/**
 * Hunks between oldText and newText, compared the way the viewer compares them (EOL-normalized
 * lines, the same Myers line diff). Null when `budget` (default: line-diff's edit-distance and
 * memory caps, no deadline) is exceeded. The result is deterministic: whenever the viewer got a
 * precise diff, these are exactly its line regions.
 */
export function hunks(oldText: string, newText: string, budget: DiffBudget = {}): Hunk[] | null {
  const ids = new Map<string, number>()
  const intern = (l: string) => {
    const k = viewKey(l)
    let id = ids.get(k)
    if (id === undefined) ids.set(k, (id = ids.size))
    return id
  }
  const regions = lineRegions(splitRaw(oldText).map(intern), splitRaw(newText).map(intern), budget)
  if (!regions) return null
  return regions.map(([oldStart, oldEnd, newStart, newEnd]) => ({ oldStart, oldEnd, newStart, newEnd }))
}

/** Every change line, numbered hunk by hunk (deletions, then additions) — the selection ids. */
export function changeLines(hs: readonly Hunk[]): ChangeLine[] {
  const out: ChangeLine[] = []
  hs.forEach((h, hunk) => {
    for (let line = h.oldStart; line < h.oldEnd; line++) out.push({ hunk, side: 'old', line })
    for (let line = h.newStart; line < h.newEnd; line++) out.push({ hunk, side: 'new', line })
  })
  return out
}

/** First selection id of each hunk. */
function offsets(hs: readonly Hunk[]): number[] {
  const out: number[] = []
  let n = 0
  for (const h of hs) {
    out.push(n)
    n += h.oldEnd - h.oldStart + (h.newEnd - h.newStart)
  }
  return out
}

/** Selection id of a changed line, or -1 when the line is not a change. */
export function changeIndex(hs: readonly Hunk[], side: 'old' | 'new', line: number): number {
  let n = 0
  for (const h of hs) {
    const dels = h.oldEnd - h.oldStart
    const adds = h.newEnd - h.newStart
    if (side === 'old' && line >= h.oldStart && line < h.oldEnd) return n + line - h.oldStart
    if (side === 'new' && line >= h.newStart && line < h.newEnd) return n + dels + line - h.newStart
    n += dels + adds
  }
  return -1
}

/** All selection ids of hunk h. */
export function hunkIds(hs: readonly Hunk[], h: number): number[] {
  const start = offsets(hs)[h]
  const x = hs[h]
  const n = x.oldEnd - x.oldStart + (x.newEnd - x.newStart)
  return Array.from({ length: n }, (_, i) => start + i)
}

/**
 * Ids between a and b (inclusive) in visual order, limited to what one editor shows: 'old' (left
 * side), 'new' (right side) or 'unified' (both: each hunk's deletions above its additions, which
 * is exactly id order).
 */
export function rangeIds(hs: readonly Hunk[], a: number, b: number, view: 'old' | 'new' | 'unified'): number[] {
  const lo = Math.min(a, b)
  const hi = Math.max(a, b)
  const lines = changeLines(hs)
  const out: number[] = []
  for (let i = lo; i <= hi && i < lines.length; i++) if (view === 'unified' || lines[i].side === view) out.push(i)
  return out
}

/**
 * The full content of the rewritten side after applying the selected change lines (see the top
 * of this file). `selected` holds selection ids (changeLines indexes). Unchanged lines are taken
 * from the side being rewritten; a line without terminator that is no longer last gets the
 * file's line ending.
 */
export function applySelection(
  oldText: string,
  newText: string,
  selected: ReadonlySet<number>,
  direction: LineAction,
  hs: readonly Hunk[] | null = hunks(oldText, newText),
): string {
  if (!hs) throw new Error('diff too large for line selection')
  const a = splitRaw(oldText)
  const b = splitRaw(newText)
  const stage = direction === 'stage'
  const base = stage ? oldText : newText
  const other = stage ? newText : oldText
  const eol = base.includes('\r\n') || (!base.includes('\n') && other.includes('\r\n')) ? '\r\n' : '\n'
  const parts: string[] = []
  let ia = 0
  let ib = 0
  let id = 0
  for (const h of hs) {
    if (stage) for (let i = ia; i < h.oldStart; i++) parts.push(a[i])
    else for (let i = ib; i < h.newStart; i++) parts.push(b[i])
    for (let i = h.oldStart; i < h.oldEnd; i++) {
      const sel = selected.has(id++)
      if (stage ? !sel : sel) parts.push(a[i])
    }
    for (let i = h.newStart; i < h.newEnd; i++) {
      const sel = selected.has(id++)
      if (stage ? sel : !sel) parts.push(b[i])
    }
    ia = h.oldEnd
    ib = h.newEnd
  }
  if (stage) for (let i = ia; i < a.length; i++) parts.push(a[i])
  else for (let i = ib; i < b.length; i++) parts.push(b[i])
  let out = ''
  for (let i = 0; i < parts.length; i++) {
    const p = parts[i]
    out += i < parts.length - 1 && !p.endsWith('\n') ? p + eol : p
  }
  return out
}
