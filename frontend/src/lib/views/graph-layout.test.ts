import { describe, expect, it } from 'vitest'
import { extendGraph, layoutGraph, visibleLane } from './graph-layout'

const c = (hash: string, ...parents: string[]) => ({ hash, parents })

describe('layoutGraph', () => {
  it('keeps a linear history in lane 0 with one color', () => {
    const { rows, state } = layoutGraph([c('a', 'b'), c('b', 'c'), c('c')])
    expect(rows.map((r) => r.lane)).toEqual([0, 0, 0])
    expect(new Set(rows.map((r) => r.color)).size).toBe(1)
    expect(state.maxLanes).toBe(1)
    // first row: no incoming line, one outgoing; last row: incoming only
    expect(rows[0].lines).toEqual([{ from: 0, to: 0, color: rows[0].color, kind: 'merge' }])
    expect(rows[2].lines).toEqual([{ from: 0, to: 0, color: rows[2].color, kind: 'fork' }])
    expect(rows[1].lines.map((l) => l.kind).sort()).toEqual(['fork', 'merge'])
  })

  it('draws a simple merge as two lanes that join', () => {
    //  m (merge of a, b) / a (first parent) / b (second parent) / base
    const { rows } = layoutGraph([c('m', 'a', 'b'), c('a', 'base'), c('b', 'base'), c('base')])
    expect(rows.map((r) => r.lane)).toEqual([0, 0, 1, 0])
    // m: goes down to lane 0 (a) and out to lane 1 (b)
    expect(rows[0].lines.filter((l) => l.kind === 'merge').map((l) => l.to).sort()).toEqual([0, 1])
    // a: lane 1 passes by
    expect(rows[1].lines.some((l) => l.kind === 'pass' && l.from === 1 && l.to === 1)).toBe(true)
    // b continues to base in lane 0: its bottom half goes 1 -> 0
    expect(rows[2].lines.some((l) => l.kind === 'merge' && l.from === 1 && l.to === 0)).toBe(true)
    // base receives a fork from lane 0 (a's line) only; b already joined lane 0 line
    expect(rows[3].lines.filter((l) => l.kind === 'fork').map((l) => l.from)).toEqual([0])
    // lanes have distinct colors
    expect(rows[0].lines.find((l) => l.to === 1)!.color).not.toBe(rows[0].color)
  })

  it('joins a second branch tip into the lane already heading to the shared parent', () => {
    const { rows } = layoutGraph([c('x', 'base'), c('y', 'base'), c('base')])
    expect(rows.map((r) => r.lane)).toEqual([0, 1, 0])
    expect(rows[1].lines.some((l) => l.kind === 'merge' && l.from === 1 && l.to === 0)).toBe(true)
    expect(rows[2].lines.filter((l) => l.kind === 'fork').map((l) => l.from)).toEqual([0])
  })

  it('handles an octopus merge with three parents', () => {
    const { rows, state } = layoutGraph([c('o', 'a', 'b', 'd'), c('a'), c('b'), c('d')])
    expect(rows[0].lines.filter((l) => l.kind === 'merge').map((l) => l.to).sort()).toEqual([0, 1, 2])
    expect(rows.map((r) => r.lane)).toEqual([0, 0, 1, 2])
    expect(state.maxLanes).toBe(3)
  })

  it('puts branch tips in new lanes and reuses freed lanes', () => {
    const { rows } = layoutGraph([c('t1', 'p'), c('t2', 'q'), c('p'), c('q'), c('t3')])
    expect(rows.map((r) => r.lane)).toEqual([0, 1, 0, 1, 0])
  })

  it('is incremental: two pages equal one pass', () => {
    const commits = [c('m', 'a', 'b'), c('a', 'c'), c('b', 'c'), c('x', 'y'), c('c', 'y'), c('y', 'z'), c('z')]
    const full = layoutGraph(commits)
    const p1 = layoutGraph(commits.slice(0, 3))
    const p2 = layoutGraph(commits.slice(3), p1.state)
    expect([...p1.rows, ...p2.rows]).toEqual(full.rows)
    expect(p2.state).toEqual(full.state)
    expect(p1.state.lanes).not.toBe(full.state.lanes) // prev state is not mutated
  })

  it('lays out 10,000 commits in under 50 ms', () => {
    const commits = Array.from({ length: 10000 }, (_, i) =>
      i % 10 === 9 ? c('h' + i, 'h' + (i + 1), 'h' + (i + 4)) : c('h' + i, 'h' + (i + 1)))
    layoutGraph(commits.slice(0, 200)) // warm up
    const t0 = performance.now()
    const { rows } = layoutGraph(commits)
    const dt = performance.now() - t0
    expect(rows).toHaveLength(10000)
    expect(dt).toBeLessThan(50)
  })
})

describe('extendGraph', () => {
  const list = [c('a', 'b'), c('b', 'c'), c('c', 'd'), c('d')]
  it('appends a page without recomputing the prefix', () => {
    const g1 = extendGraph(null, list.slice(0, 2))
    const g2 = extendGraph(g1, list)
    expect(g2.rows.slice(0, 2)).toEqual(g1.rows)
    expect(g2.rows).toEqual(layoutGraph(list).rows)
    expect(g2.hashes).toHaveLength(4)
  })
  it('recomputes when the prefix changed', () => {
    const g1 = extendGraph(null, list)
    const changed = [c('n', 'a'), ...list]
    expect(extendGraph(g1, changed).rows).toEqual(layoutGraph(changed).rows)
    expect(extendGraph(g1, list.slice(0, 2)).rows).toEqual(layoutGraph(list.slice(0, 2)).rows)
  })
  it('recomputes when only the middle of the list changed', () => {
    const a = [c('a', 'b'), c('b', 'c'), c('c', 'd'), c('d')]
    const g1 = extendGraph(null, a)
    const b = [c('a', 'b'), c('x', 'c'), c('c', 'd'), c('d')] // same first and last, different middle
    expect(extendGraph(g1, b).rows).toEqual(layoutGraph(b).rows)
    const longer = [...b, c('e')]
    expect(extendGraph(g1, longer).hashes).toEqual(longer.map((x) => x.hash))
  })
})

describe('visibleLane', () => {
  it('keeps visible lanes and clamps the rest to the last column', () => {
    expect(visibleLane(0, 12)).toBe(0)
    expect(visibleLane(11, 12)).toBe(11)
    expect(visibleLane(12, 12)).toBe(11)
    expect(visibleLane(40, 12)).toBe(11)
    expect(visibleLane(3, 2)).toBe(1)
  })
})
