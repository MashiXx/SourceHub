import { describe, expect, it } from 'vitest'
import { Chunk } from '@codemirror/merge'
import { Text } from '@codemirror/state'
import { fastDiff, lineRegions } from './line-diff'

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
