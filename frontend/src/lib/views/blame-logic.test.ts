import { describe, expect, it } from 'vitest'
import type { BlameLine } from '../api'
import { commitHue, groupAt, groupBlame, shortId } from './blame-logic'

const l = (line: number, hash: string, extra: Partial<BlameLine> = {}): BlameLine =>
  ({ line, text: 't' + line, hash, author: 'A', time: 1, summary: 's', uncommitted: false, ...extra }) as BlameLine

describe('groupBlame', () => {
  it('groups consecutive lines of one commit', () => {
    const g = groupBlame([l(1, 'a'), l(2, 'a'), l(3, 'b'), l(4, 'a'), l(5, 'a'), l(6, 'a')])
    expect(g.map((x) => [x.hash, x.start, x.count])).toEqual([['a', 0, 2], ['b', 2, 1], ['a', 3, 3]])
  })
  it('is empty for no lines', () => {
    expect(groupBlame([])).toEqual([])
  })
  it('keeps uncommitted lines together and apart from commits', () => {
    const z = '0'.repeat(40)
    const g = groupBlame([l(1, 'a'), l(2, z, { uncommitted: true }), l(3, z, { uncommitted: true }), l(4, 'a')])
    expect(g.map((x) => [x.uncommitted, x.count])).toEqual([[false, 1], [true, 2], [false, 1]])
  })
  it('handles 5000 lines quickly', () => {
    const lines = Array.from({ length: 5000 }, (_, i) => l(i + 1, 'c' + Math.floor(i / 7)))
    const t0 = performance.now()
    const g = groupBlame(lines)
    expect(g.length).toBe(Math.ceil(5000 / 7))
    expect(performance.now() - t0).toBeLessThan(200)
  })
})

describe('groupAt', () => {
  const g = groupBlame([l(1, 'a'), l(2, 'a'), l(3, 'b'), l(4, 'c'), l(5, 'c')])
  it('finds the group of a line', () => {
    expect([0, 1, 2, 3, 4].map((i) => groupAt(g, i))).toEqual([0, 0, 1, 2, 2])
    expect(groupAt(g, 5)).toBe(-1)
    expect(groupAt(g, -1)).toBe(-1)
  })
})

describe('shortId / commitHue', () => {
  it('shortens a git hash and prefixes an svn revision', () => {
    expect(shortId('0123456789abcdef0123456789abcdef01234567')).toBe('01234567')
    expect(shortId('1234')).toBe('r1234')
  })
  it('hue is stable and in range', () => {
    expect(commitHue('abc')).toBe(commitHue('abc'))
    for (const h of ['a', 'zzz', '1234']) expect(commitHue(h)).toBeGreaterThanOrEqual(0), expect(commitHue(h)).toBeLessThan(360)
  })
})
