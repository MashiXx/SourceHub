// Line-based three-way merge (diff3) for the merge editor. Pure: no Svelte, no i18n.
//
// The base is diffed against each side (Myers, see line-diff.ts); changes of the two sides
// whose base ranges overlap or touch are grouped. A group changed on one side only takes that
// side; changed identically on both is taken once; otherwise it is a conflict the user decides.
import { lineRegions, type DiffBudget } from '../components/line-diff'

export type ChunkKind = 'same' | 'ours' | 'theirs' | 'both-same' | 'conflict'

/** One stretch of the merge. Texts are whole lines with their terminators. */
export interface Chunk {
  kind: ChunkKind
  base: string
  ours: string
  theirs: string
  /** A conflict read from the working file (parseMarkers): its marker block as written there,
   *  rendered unchanged until a choice is made. */
  raw?: string
}

/** Resolution of a conflict chunk; 'ours-theirs' = both, ours first. */
export type Choice = 'ours' | 'theirs' | 'ours-theirs' | 'theirs-ours' | 'base'

/** Choices keyed by chunk index; a conflict without one renders as conflict markers. */
export type Choices = Partial<Record<number, Choice>>

export interface RenderOptions {
  /** Marker labels (`<<<<<<< ours` / `>>>>>>> theirs`). */
  ours?: string
  theirs?: string
  /** Line terminator of the marker lines (see eolOf). */
  eol?: string
}

/** Lines with their terminators ("\n" or "\r\n"); the last one may have none. */
export function splitLines(s: string): string[] {
  const out: string[] = []
  let at = 0
  while (at < s.length) {
    const nl = s.indexOf('\n', at)
    const end = nl < 0 ? s.length : nl + 1
    out.push(s.slice(at, end))
    at = end
  }
  return out
}

/** "\r\n" when most line breaks of s are CRLF, else "\n". */
export function eolOf(s: string): string {
  const all = (s.match(/\n/g) ?? []).length
  const crlf = (s.match(/\r\n/g) ?? []).length
  return all > 0 && crlf * 2 > all ? '\r\n' : '\n'
}

interface Hunk {
  a0: number
  a1: number
  b0: number
  b1: number
}

/** Three-way merge of base, ours and theirs. When a diff exceeds the budget the whole file is one conflict. */
export function merge3(base: string, ours: string, theirs: string, budget: DiffBudget = {}): Chunk[] {
  const B = splitLines(base)
  const O = splitLines(ours)
  const T = splitLines(theirs)
  const ids = new Map<string, number>()
  const id = (l: string) => {
    let v = ids.get(l)
    if (v === undefined) ids.set(l, (v = ids.size))
    return v
  }
  const bi = B.map(id)
  const ro = lineRegions(bi, O.map(id), budget)
  const rt = lineRegions(bi, T.map(id), budget)
  if (!ro || !rt) return [wholeFile(base, ours, theirs)]
  const toHunks = (rs: [number, number, number, number][]): Hunk[] => rs.map(([a0, a1, b0, b1]) => ({ a0, a1, b0, b1 }))
  const ho = toHunks(ro)
  const ht = toHunks(rt)

  const chunks: Chunk[] = []
  const join = (ls: string[], from: number, to: number) => ls.slice(from, to).join('')
  const push = (c: Chunk) => {
    if (!c.base && !c.ours && !c.theirs) return
    const last = chunks[chunks.length - 1]
    if (last && last.kind === 'same' && c.kind === 'same') {
      last.base += c.base
      last.ours += c.ours
      last.theirs += c.theirs
    } else chunks.push(c)
  }

  let pos = 0 // base position
  let dO = 0 // ours index - base index outside hunks
  let dT = 0
  let io = 0
  let it = 0
  while (io < ho.length || it < ht.length) {
    // Start a group with the hunk that begins first, then absorb every hunk of either side
    // that overlaps or touches the group's base range.
    const takeO = it >= ht.length || (io < ho.length && ho[io].a0 <= ht[it].a0)
    const first = takeO ? ho[io] : ht[it]
    const A0 = first.a0
    let A1 = first.a1
    const go: Hunk[] = []
    const gt: Hunk[] = []
    for (;;) {
      if (io < ho.length && ho[io].a0 <= A1) {
        A1 = Math.max(A1, ho[io].a1)
        go.push(ho[io++])
      } else if (it < ht.length && ht[it].a0 <= A1) {
        A1 = Math.max(A1, ht[it].a1)
        gt.push(ht[it++])
      } else break
    }
    push({ kind: 'same', base: join(B, pos, A0), ours: join(B, pos, A0), theirs: join(B, pos, A0) })
    const range = (hs: Hunk[], d: number): [number, number] =>
      hs.length ? [hs[0].b0 - (hs[0].a0 - A0), hs[hs.length - 1].b1 + (A1 - hs[hs.length - 1].a1)] : [A0 + d, A1 + d]
    const [o0, o1] = range(go, dO)
    const [t0, t1] = range(gt, dT)
    const c: Chunk = { kind: 'conflict', base: join(B, A0, A1), ours: join(O, o0, o1), theirs: join(T, t0, t1) }
    if (!gt.length) c.kind = 'ours'
    else if (!go.length) c.kind = 'theirs'
    else if (c.ours === c.theirs) c.kind = 'both-same'
    push(c)
    dO = o1 - A1
    dT = t1 - A1
    pos = A1
  }
  push({ kind: 'same', base: join(B, pos, B.length), ours: join(B, pos, B.length), theirs: join(B, pos, B.length) })
  return chunks
}

function wholeFile(base: string, ours: string, theirs: string): Chunk {
  let kind: ChunkKind = 'conflict'
  if (ours === theirs) kind = base === ours ? 'same' : 'both-same'
  else if (base === ours) kind = 'theirs'
  else if (base === theirs) kind = 'ours'
  return { kind, base, ours, theirs }
}

/** Indexes of the conflict chunks, in order. */
export function conflictIndexes(chunks: readonly Chunk[]): number[] {
  const out: number[] = []
  chunks.forEach((c, i) => {
    if (c.kind === 'conflict') out.push(i)
  })
  return out
}

/** Joins parts so that each one starts on its own line (a part may lack a final newline). */
function lines(parts: string[], eol: string): string {
  let s = ''
  for (const p of parts) {
    if (!p) continue
    if (s && !s.endsWith('\n')) s += eol
    s += p
  }
  return s
}

/** Text of a conflict chunk for a choice; without one, conflict markers. */
export function chunkText(c: Chunk, choice: Choice | undefined, o: RenderOptions = {}): string {
  const eol = o.eol ?? '\n'
  switch (choice) {
    case 'ours':
      return c.ours
    case 'theirs':
      return c.theirs
    case 'base':
      return c.base
    case 'ours-theirs':
      return lines([c.ours, c.theirs], eol)
    case 'theirs-ours':
      return lines([c.theirs, c.ours], eol)
  }
  if (c.raw !== undefined) return c.raw
  const ours = o.ours ? ` ${o.ours}` : ''
  const theirs = o.theirs ? ` ${o.theirs}` : ''
  const end = (s: string) => (s && !s.endsWith('\n') ? s + eol : s)
  return `<<<<<<<${ours}${eol}${end(c.ours)}=======${eol}${end(c.theirs)}>>>>>>>${theirs}${eol}`
}

/** The merged text plus where each conflict chunk landed ([from, to) offsets). */
export function renderRanges(
  chunks: readonly Chunk[],
  choices: Choices,
  o: RenderOptions = {},
): { text: string; ranges: { chunk: number; from: number; to: number }[] } {
  let text = ''
  const ranges: { chunk: number; from: number; to: number }[] = []
  chunks.forEach((c, i) => {
    let part: string
    switch (c.kind) {
      case 'same':
      case 'both-same':
      case 'ours':
        part = c.ours
        break
      case 'theirs':
        part = c.theirs
        break
      default:
        part = chunkText(c, choices[i], o)
    }
    // A previous part without a final newline (only possible at EOF of one side) is kept
    // apart from the next one.
    if (part && text && !text.endsWith('\n')) text += o.eol ?? '\n'
    const from = text.length
    text += part
    if (c.kind === 'conflict') ranges.push({ chunk: i, from, to: text.length })
  })
  return { text, ranges }
}

/** The merged text (see renderRanges). */
export function render(chunks: readonly Chunk[], choices: Choices, o: RenderOptions = {}): string {
  return renderRanges(chunks, choices, o).text
}

/** Offsets of the chunks changed on one side, in that side's text (for marking its pane). */
export function sideMarks(chunks: readonly Chunk[], side: 'ours' | 'theirs'): { from: number; to: number; conflict: boolean }[] {
  const out: { from: number; to: number; conflict: boolean }[] = []
  let at = 0
  for (const c of chunks) {
    const text = c[side]
    const changed = c.kind === 'conflict' || c.kind === 'both-same' || c.kind === side
    if (changed && text) out.push({ from: at, to: at + text.length, conflict: c.kind === 'conflict' })
    at += text.length
  }
  return out
}

const markerKind = (line: string): '<' | '|' | '=' | '>' | '' => {
  const l = line.replace(/\r?\n$/, '')
  if (/^<{7}( |$)/.test(l)) return '<'
  if (/^\|{7}( |$)/.test(l)) return '|'
  if (l === '=======') return '='
  if (/^>{7}( |$)/.test(l)) return '>'
  return ''
}

/**
 * Chunks of a working file that still holds conflict markers (git/svn wrote them; the user may
 * already have resolved other conflicts or edited lines in another editor). Text outside the
 * blocks is kept as written; each block is a conflict whose `raw` is the block itself, so
 * render(chunks, {}) returns the file unchanged. A "|||||||" section is the base (diff3 style).
 * null when there are no markers or they are unbalanced.
 */
export function parseMarkers(text: string): Chunk[] | null {
  const chunks: Chunk[] = []
  let same = ''
  let block: { raw: string; base: string; ours: string; theirs: string; part: 'ours' | 'base' | 'theirs' } | null = null
  for (const line of splitLines(text)) {
    const k = markerKind(line)
    if (!block) {
      if (k === '<') {
        if (same) chunks.push({ kind: 'same', base: same, ours: same, theirs: same })
        same = ''
        block = { raw: line, base: '', ours: '', theirs: '', part: 'ours' }
      } else if (k) return null
      else same += line
      continue
    }
    block.raw += line
    if (k === '<') return null
    if (k === '|' && block.part === 'ours') block.part = 'base'
    else if (k === '=' && block.part !== 'theirs') block.part = 'theirs'
    else if (k === '>' && block.part === 'theirs') {
      chunks.push({ kind: 'conflict', base: block.base, ours: block.ours, theirs: block.theirs, raw: block.raw })
      block = null
    } else if (k) return null
    else block[block.part] += line
  }
  if (block) return null
  if (same) chunks.push({ kind: 'same', base: same, ours: same, theirs: same })
  return chunks.some((c) => c.kind === 'conflict') ? chunks : null
}
