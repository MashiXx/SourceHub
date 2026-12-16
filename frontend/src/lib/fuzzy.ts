// Fuzzy subsequence matching for the command palette. Case- and diacritic-insensitive
// ("dong bo" finds "Đồng bộ"), rewards consecutive runs, word starts and early matches.

/** Folds one character: lower case, no combining marks, đ → d. Always one UTF-16 unit when possible. */
function foldChar(ch: string): string {
  const f = ch.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replace(/\u0111/g, 'd')
  return f.length ? f : ch.toLowerCase()
}

/** One folded unit per original character, so match positions index the original text. */
function fold(s: string): string[] {
  return Array.from(s, foldChar)
}

export interface FuzzyMatch {
  /** Higher is better. */
  score: number
  /** Indices (into Array.from(text)) of the matched characters, ascending. */
  positions: number[]
}

const isSep = (c: string) => c === ' ' || c === '-' || c === '_' || c === '/' || c === '.' || c === ':' || c === '…'

/**
 * Best subsequence match of `query` in `text`, or null when the query's characters don't all
 * appear in order. Whitespace in the query is ignored. An empty query matches with score 0.
 */
export function fuzzyMatch(query: string, text: string): FuzzyMatch | null {
  const q = fold(query).join('').replace(/\s+/g, '')
  if (!q) return { score: 0, positions: [] }
  const chars = Array.from(text)
  const f = fold(text)
  const n = f.length
  // Quick reject: all characters must occur in order.
  {
    let i = 0
    for (const c of f) if (i < q.length && c === q[i]) i++
    if (i < q.length) return null
  }
  const bonus = (j: number) => {
    if (j === 0) return 8
    const prev = chars[j - 1]
    if (isSep(prev)) return 6
    if (prev === prev.toLowerCase() && chars[j] !== chars[j].toLowerCase()) return 4 // camelCase hump
    return 0
  }
  // DP over (query index, text index): best score ending with q[i] matched at text[j].
  const NEG = -1e9
  const m = q.length
  const score: number[][] = Array.from({ length: m }, () => new Array(n).fill(NEG))
  const from: number[][] = Array.from({ length: m }, () => new Array(n).fill(-1))
  for (let j = 0; j < n; j++) if (f[j] === q[0]) score[0][j] = 10 + bonus(j) - Math.min(j, 10) * 0.5
  for (let i = 1; i < m; i++) {
    let bestPrev = NEG
    let bestPrevJ = -1
    for (let j = i; j < n; j++) {
      // best over k < j-1 of score[i-1][k] - gap penalty (k+1 .. j-1 skipped)
      const k = j - 2
      if (k >= 0 && score[i - 1][k] > NEG) {
        const cand = score[i - 1][k] + k * 0.2 // normalised below: penalty grows with distance j
        if (cand > bestPrev) {
          bestPrev = cand
          bestPrevJ = k
        }
      }
      if (f[j] !== q[i]) continue
      let best = NEG
      let bj = -1
      if (score[i - 1][j - 1] > NEG) {
        best = score[i - 1][j - 1] + 10 + 15 + bonus(j) // consecutive run
        bj = j - 1
      }
      if (bestPrevJ >= 0) {
        const gapScore = bestPrev - (j - 1) * 0.2 + 10 + bonus(j) - 3
        if (gapScore > best) {
          best = gapScore
          bj = bestPrevJ
        }
      }
      if (bj >= 0) {
        score[i][j] = best
        from[i][j] = bj
      }
    }
  }
  let bestJ = -1
  let best = NEG
  for (let j = 0; j < n; j++) {
    if (score[m - 1][j] > best) {
      best = score[m - 1][j]
      bestJ = j
    }
  }
  if (bestJ < 0) return null
  const positions = new Array<number>(m)
  for (let i = m - 1, j = bestJ; i >= 0; i--) {
    positions[i] = j
    j = from[i][j]
  }
  // Shorter texts rank above longer ones with the same match; an exact/prefix hit gets a lift.
  let total = best - n * 0.05
  if (f.join('') === q) total += 40
  else if (f.join('').startsWith(q)) total += 20
  return { score: total, positions }
}

export interface RankedItem<T> {
  item: T
  score: number
  positions: number[]
}

/**
 * Filters and orders `items` by fuzzy score of `label(item)`. With an empty query every item is
 * kept and ordered by `recentRank` (lower = more recent; items without one keep their order).
 * With a query, a recent item gets a small boost so ties resolve to recently used.
 */
export function rank<T>(items: T[], query: string, label: (t: T) => string, recentRank: (t: T) => number = () => -1): RankedItem<T>[] {
  const q = query.trim()
  const out: (RankedItem<T> & { idx: number })[] = []
  items.forEach((item, idx) => {
    const m = fuzzyMatch(q, label(item))
    if (!m) return
    const r = recentRank(item)
    const boost = q && r >= 0 ? Math.max(0, 12 - r * 2) : 0
    out.push({ item, score: m.score + boost, positions: m.positions, idx })
  })
  if (!q) {
    out.sort((a, b) => {
      const ra = recentRank(a.item)
      const rb = recentRank(b.item)
      if (ra >= 0 && rb >= 0) return ra - rb
      if (ra >= 0) return -1
      if (rb >= 0) return 1
      return a.idx - b.idx
    })
  } else {
    out.sort((a, b) => b.score - a.score || a.idx - b.idx)
  }
  return out.map(({ item, score, positions }) => ({ item, score, positions }))
}

/** Splits `text` into runs for highlighting: `hit` runs are the matched characters. */
export function highlightSegments(text: string, positions: number[]): { text: string; hit: boolean }[] {
  const hits = new Set(positions)
  const out: { text: string; hit: boolean }[] = []
  Array.from(text).forEach((ch, i) => {
    const hit = hits.has(i)
    const last = out[out.length - 1]
    if (last && last.hit === hit) last.text += ch
    else out.push({ text: ch, hit })
  })
  return out
}
