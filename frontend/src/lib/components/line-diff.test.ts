import { describe, expect, it } from 'vitest'
import { Chunk } from '@codemirror/merge'
import { Text } from '@codemirror/state'
import { coarseDiff, computeDiff, fastDiff, lineRegions } from './line-diff'

/** Apply changes from a to b and check the result equals b. */
function apply(a: string, b: string): string {
  let out = ''
  let pos = 0
  for (const c of fastDiff(a, b)) {
    out += a.slice(pos, c.fromA) + b.slice(c.fromB, c.toB)
    pos = c.toA
  }
  return out + a.slice(pos)
}

describe('lineRegions', () => {
  it('finds no regions for equal input', () => {
    expect(lineRegions([1, 2, 3], [1, 2, 3])).toEqual([])
  })
  it('finds a replaced line', () => {
    expect(lineRegions([1, 2, 3], [1, 9, 3])).toEqual([[1, 2, 1, 2]])
  })
  it('finds insertions and deletions', () => {
    expect(lineRegions([1, 2, 3, 4], [1, 3, 4, 5])).toEqual([
      [1, 2, 1, 1],
      [4, 4, 3, 4],
    ])
    expect(lineRegions([], [1, 2])).toEqual([[0, 0, 0, 2]])
    expect(lineRegions([1, 2], [])).toEqual([[0, 2, 0, 0]])
  })
  it('gives up beyond maxD', () => {
    expect(lineRegions([1, 2, 3, 4], [5, 6, 7, 8], 2)).toBeNull()
  })
})

function gen(n: number, variant: boolean): string {
  const out: string[] = []
  for (let i = 0; i < n; i++) {
    if (variant && i % 37 === 3) out.push(`  const v${i} = await api.status(id) // updated ${i}`)
    else if (variant && i % 53 === 5) out.push(`  // new ${i}`, `  if (v${i} > 42) return ${i}`)
    else out.push(`  const v${i} = ${i % 3 ? i * 2 : `'t ${i}'`} // line ${i}`)
  }
  return out.join('\n') + '\n'
}

describe('fastDiff', () => {
  it('produces changes that transform a into b', () => {
    const cases: [string, string][] = [
      ['', 'x\n'],
      ['a\nb\nc', 'a\nB\nc'],
      ['a\nb\n', 'a\nb\nc\n'],
      ['same\n', 'same\n'],
      [gen(300, false), gen(300, true)],
      ['tệp\nmới\n', 'tệp\ncũ\nmới\n'],
    ]
    for (const [a, b] of cases) expect(apply(a, b)).toBe(b)
  })
  it('keeps chunks small and is fast on thousands of lines', () => {
    const a = gen(5000, false)
    const b = gen(5000, true)
    const t0 = performance.now()
    const chunks = Chunk.build(Text.of(a.split('\n')), Text.of(b.split('\n')), { override: fastDiff })
    const ms = performance.now() - t0
    expect(chunks.length).toBeGreaterThan(150)
    expect(ms).toBeLessThan(300)
    expect(apply(a, b)).toBe(b)
  })
})

describe('budgets and the coarse fallback', () => {
  it('lineRegions gives up when the trace memory cap is exceeded', () => {
    const a = Array.from({ length: 200 }, (_, i) => i)
    const b = Array.from({ length: 200 }, (_, i) => 1000 + i)
    expect(lineRegions(a, b, { maxCells: 100 })).toBeNull()
    expect(lineRegions(a, b, { maxCells: 1e7, maxD: 1e6 })).not.toBeNull()
  })
  it('lineRegions gives up when the deadline has passed (injected clock)', () => {
    let t = 0
    const now = () => (t += 10)
    const a = [1, 2, 3, 4]
    const b = [5, 6, 7, 8]
    expect(lineRegions(a, b, { deadline: 5, now })).toBeNull()
    expect(lineRegions(a, b, { deadline: 1e9, now })).not.toBeNull()
  })
  it('computeDiff falls back to one coarse block between common prefix/suffix lines', () => {
    const a = 'head\nx1\nx2\nx3\ntail\n'
    const b = 'head\ny1\ny2\ntail\n'
    const r = computeDiff(a, b, { deadline: -1, now: () => 0 })
    expect(r.coarse).toBe(true)
    expect(r.changes).toEqual([5, 14, 5, 11])
    expect(applyFlat(a, b, r.changes)).toBe(b)
  })
  it('coarseDiff is exact enough to transform a into b', () => {
    const cases: [string, string][] = [
      ['', 'x\n'],
      ['a\n', ''],
      ['same\n', 'same\n'],
      ['a\nb\nc', 'a\nB\nc'],
      [gen(300, false), gen(300, true)],
    ]
    for (const [a, b] of cases) expect(applyFlat(a, b, coarseDiff(a, b).changes)).toBe(b)
    expect(coarseDiff('same\n', 'same\n').changes).toEqual([])
  })
  it('computeDiff within budget is precise', () => {
    const r = computeDiff(gen(300, false), gen(300, true), { deadline: performance.now() + 5000 })
    expect(r.coarse).toBe(false)
    expect(applyFlat(gen(300, false), gen(300, true), r.changes)).toBe(gen(300, true))
  })
  it('adversarial input (everything differs) stays bounded and falls back', () => {
    const a = Array.from({ length: 6000 }, (_, i) => `a${i}`).join('\n')
    const b = Array.from({ length: 6000 }, (_, i) => `b${i}`).join('\n')
    const t0 = performance.now()
    const r = computeDiff(a, b, { deadline: performance.now() + 1500 })
    expect(performance.now() - t0).toBeLessThan(1500)
    expect(r.coarse).toBe(true)
    expect(applyFlat(a, b, r.changes)).toBe(b)
  })
})

function applyFlat(a: string, b: string, flat: number[]): string {
  let out = ''
  let pos = 0
  for (let i = 0; i < flat.length; i += 4) {
    out += a.slice(pos, flat[i]) + b.slice(flat[i + 2], flat[i + 3])
    pos = flat[i + 1]
  }
  return out + a.slice(pos)
}
