// Fast diff for the diff viewer: Myers on lines, then a character diff inside each changed block.
// @codemirror/merge's own character diff either gives up (scanLimit) on files of a few hundred
// lines with repetitive content, or takes ~1 s on a few thousand lines; diffing lines first keeps
// it in the low milliseconds while still highlighting changed characters.
import { Change, diff as charDiff } from '@codemirror/merge'

export interface DiffBudget {
  /** Give up when the edit distance (in lines) exceeds this. */
  maxD?: number
  /** Give up when the Myers trace would hold more than this many Int32 cells (memory cap). */
  maxCells?: number
  /** Absolute time (per `now`) after which to give up. */
  deadline?: number
  now?: () => number
}

/** Defaults: ~16 MB of trace at most; edit distance ≤ 2000 lines. */
export const DEFAULT_MAX_D = 2000
export const DEFAULT_MAX_CELLS = 4_000_000

/**
 * Line-level regions [fromA, toA, fromB, toB) (line indexes) where a and b differ; null when
 * the budget (edit distance, trace memory or deadline) is exceeded.
 */
export function lineRegions(
  a: readonly number[],
  b: readonly number[],
  budget: number | DiffBudget = {},
): [number, number, number, number][] | null {
  const bud: DiffBudget = typeof budget === 'number' ? { maxD: budget } : budget
  const maxD = bud.maxD ?? DEFAULT_MAX_D
  const maxCells = bud.maxCells ?? DEFAULT_MAX_CELLS
  const now = bud.now ?? (() => performance.now())
  const deadline = bud.deadline
  // Trim common prefix/suffix.
  let pre = 0
  while (pre < a.length && pre < b.length && a[pre] === b[pre]) pre++
  let suf = 0
  while (suf < a.length - pre && suf < b.length - pre && a[a.length - 1 - suf] === b[b.length - 1 - suf]) suf++
  const n = a.length - pre - suf
  const m = b.length - pre - suf
  if (n === 0 && m === 0) return []
  if (n === 0 || m === 0) return [[pre, pre + n, pre, pre + m]]
  const A = (i: number) => a[pre + i]
  const B = (i: number) => b[pre + i]

  const max = n + m
  const off = max + 1
  const v = new Int32Array(2 * max + 3)
  const trace: Int32Array[] = []
  let D = -1
  let cells = 0
  outer: for (let d = 0; d <= Math.min(max, maxD); d++) {
    cells += 2 * d + 1
    if (cells > maxCells) return null
    // Checking the clock every 64 rounds keeps the overhead negligible.
    if (deadline !== undefined && (d & 63) === 0 && now() > deadline) return null
    trace.push(v.slice(off - d, off + d + 1))
    for (let k = -d; k <= d; k += 2) {
      let x = k === -d || (k !== d && v[off + k - 1] < v[off + k + 1]) ? v[off + k + 1] : v[off + k - 1] + 1
      let y = x - k
      while (x < n && y < m && A(x) === B(y)) {
        x++
        y++
      }
      v[off + k] = x
      if (x >= n && y >= m) {
        D = d
        break outer
      }
    }
  }
  if (D < 0) return null

  // Backtrack: collect single-line edits (in reverse), then merge contiguous ones.
  const edits: [number, number, boolean][] = [] // [x, y, isInsert]
  let x = n
  let y = m
  for (let d = D; d > 0; d--) {
    const vp = trace[d]
    const get = (k: number) => vp[k + d]
    const k = x - y
    const down = k === -d || (k !== d && get(k - 1) < get(k + 1))
    const pk = down ? k + 1 : k - 1
    const px = get(pk)
    const py = px - pk
    edits.push([px, py, down])
    x = px
    y = py
  }
  edits.reverse()
  const out: [number, number, number, number][] = []
  for (const [ex, ey, ins] of edits) {
    const last = out[out.length - 1]
    const r: [number, number, number, number] = ins ? [ex, ex, ey, ey + 1] : [ex, ex + 1, ey, ey]
    if (last && last[1] === r[0] && last[3] === r[2]) {
      last[1] = r[1]
      last[3] = r[3]
    } else out.push(r)
  }
  return out.map(([fa, ta, fb, tb]) => [fa + pre, ta + pre, fb + pre, tb + pre])
}

function splitLines(s: string): { lines: string[]; starts: number[] } {
  const lines: string[] = []
  const starts: number[] = [0]
  let pos = 0
  while (pos < s.length) {
    const nl = s.indexOf('\n', pos)
    const end = nl < 0 ? s.length : nl + 1
    lines.push(s.slice(pos, end))
    pos = end
    starts.push(pos)
  }
  return { lines, starts }
}

/** Above this many characters in one changed block, skip the inner character diff. */
const INNER_LIMIT = 20000

/** Flat change list: [fromA, toA, fromB, toB, …] (character offsets); cheap to post between threads. */
export type FlatChanges = number[]

export interface DiffResult {
  changes: FlatChanges
  /** True when the budget was exceeded and the result is one coarse changed block. */
  coarse: boolean
}

/**
 * Coarse fallback: everything between the common leading and trailing lines is one
 * changed block. Linear time and memory.
 */
export function coarseDiff(a: string, b: string): DiffResult {
  if (a === b) return { changes: [], coarse: true }
  const la = splitLines(a)
  const lb = splitLines(b)
  let pre = 0
  while (pre < la.lines.length && pre < lb.lines.length && la.lines[pre] === lb.lines[pre]) pre++
  let suf = 0
  while (
    suf < la.lines.length - pre &&
    suf < lb.lines.length - pre &&
    la.lines[la.lines.length - 1 - suf] === lb.lines[lb.lines.length - 1 - suf]
  )
    suf++
  return {
    changes: [la.starts[pre], la.starts[la.lines.length - suf], lb.starts[pre], lb.starts[lb.lines.length - suf]],
    coarse: true,
  }
}

/**
 * Line diff + inner character diff within `budget` (time and memory). Falls back to
 * coarseDiff when the line diff exceeds it; once the deadline passes, remaining blocks
 * skip the character diff.
 */
export function computeDiff(a: string, b: string, budget: DiffBudget = {}): DiffResult {
  const now = budget.now ?? (() => performance.now())
  const la = splitLines(a)
  const lb = splitLines(b)
  const ids = new Map<string, number>()
  const intern = (l: string) => {
    let id = ids.get(l)
    if (id === undefined) ids.set(l, (id = ids.size))
    return id
  }
  const regions = lineRegions(la.lines.map(intern), lb.lines.map(intern), { ...budget, now })
  if (!regions) return coarseDiff(a, b)
  const out: FlatChanges = []
  for (const [fa, ta, fb, tb] of regions) {
    const fromA = la.starts[fa]
    const toA = la.starts[ta]
    const fromB = lb.starts[fb]
    const toB = lb.starts[tb]
    const late = budget.deadline !== undefined && now() > budget.deadline
    if (late || fromA === toA || fromB === toB || toA - fromA + (toB - fromB) > INNER_LIMIT) {
      out.push(fromA, toA, fromB, toB)
      continue
    }
    for (const c of charDiff(a.slice(fromA, toA), b.slice(fromB, toB), { scanLimit: 2000, timeout: 50 }))
      out.push(c.fromA + fromA, c.toA + fromA, c.fromB + fromB, c.toB + fromB)
  }
  return { changes: out, coarse: false }
}

export function toChanges(flat: FlatChanges): Change[] {
  const out: Change[] = []
  for (let i = 0; i + 3 < flat.length; i += 4) out.push(new Change(flat[i], flat[i + 1], flat[i + 2], flat[i + 3]))
  return out
}

/** Synchronous budget for diffs computed on the UI thread. */
export const SYNC_BUDGET_MS = 300

/** Drop-in `diffConfig.override` for @codemirror/merge (synchronous, time-budgeted). */
export function fastDiff(a: string, b: string): readonly Change[] {
  return toChanges(computeDiff(a, b, { deadline: performance.now() + SYNC_BUDGET_MS }).changes)
}
