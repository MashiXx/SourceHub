import { describe, expect, it } from 'vitest'
import { fuzzyMatch, highlightSegments, rank } from './fuzzy'

describe('fuzzyMatch', () => {
  it('matches subsequences and reports positions', () => {
    const m = fuzzyMatch('fch', 'Fetch')!
    expect(m.positions).toEqual([0, 3, 4])
  })
  it('rejects when characters are missing or out of order', () => {
    expect(fuzzyMatch('xyz', 'Fetch')).toBeNull()
    expect(fuzzyMatch('hf', 'Fetch')).toBeNull()
  })
  it('is case- and diacritic-insensitive (Vietnamese)', () => {
    expect(fuzzyMatch('dong bo', 'Đồng bộ')).not.toBeNull()
    expect(fuzzyMatch('FETCH', 'fetch')).not.toBeNull()
  })
  it('empty query matches with score 0', () => {
    expect(fuzzyMatch('  ', 'abc')).toEqual({ score: 0, positions: [] })
  })
  it('prefers consecutive runs and word starts over scattered letters', () => {
    const a = fuzzyMatch('pul', 'Pull')!.score
    const b = fuzzyMatch('pul', 'Push upstream locally')!.score
    expect(a).toBeGreaterThan(b)
    const word = fuzzyMatch('nb', 'New Branch')!.score
    const mid = fuzzyMatch('nb', 'Annex bar')!.score
    expect(word).toBeGreaterThan(mid)
  })
})

describe('rank', () => {
  const items = ['Stash changes', 'Stage all', 'Push', 'Pull', 'Fetch']
  const id = (s: string) => s
  it('orders by score; prefix beats scattered', () => {
    const r = rank(items, 'pu', id).map((x) => x.item)
    expect(r.slice(0, 2).sort()).toEqual(['Pull', 'Push'])
    expect(r).not.toContain('Fetch')
  })
  it('exact match first', () => {
    expect(rank(items, 'push', id)[0].item).toBe('Push')
  })
  it('empty query: recent first (by rank), others keep order', () => {
    const recent = (s: string) => ['Fetch', 'Pull'].indexOf(s)
    expect(rank(items, '', id, recent).map((x) => x.item)).toEqual(['Fetch', 'Pull', 'Stash changes', 'Stage all', 'Push'])
  })
  it('query: recency breaks near-ties', () => {
    const recent = (s: string) => (s === 'Stage all' ? 0 : -1)
    expect(rank(['Stash changes', 'Stage all'], 'sta', id, recent)[0].item).toBe('Stage all')
  })
})

describe('highlightSegments', () => {
  it('groups matched and unmatched runs', () => {
    expect(highlightSegments('Fetch', [0, 3, 4])).toEqual([
      { text: 'F', hit: true },
      { text: 'et', hit: false },
      { text: 'ch', hit: true },
    ])
    expect(highlightSegments('ab', [])).toEqual([{ text: 'ab', hit: false }])
  })
})
