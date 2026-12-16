import { describe, expect, it } from 'vitest'
import { COL_W, HEAD_H, ROW_H, laneLabel, layoutGraph, type Graph } from './rev-graph-logic'

const node = (rev: number, lane: string, kind: string, extra: object = {}) => ({
  rev, lane, kind, author: 'u', time: 1, message: 'm', from: '', fromRev: 0, revs: '', head: false, ...extra,
})
const g: Graph = {
  lanes: [
    { id: '/trunk', kind: 'trunk', name: 'trunk', base: '' },
    { id: '/branches/b1', kind: 'branch', name: 'b1', base: '' },
    { id: '/tags/v1', kind: 'tag', name: 'v1', base: '' },
  ],
  nodes: [
    node(1, '/trunk', 'create'),
    node(3, '/branches/b1', 'copy', { from: '/trunk', fromRev: 2 }),
    node(4, '/branches/b1', 'head', { head: true }),
    node(6, '/tags/v1', 'copy', { from: '/trunk', head: true }),
    node(7, '/trunk', 'merge', { from: '/branches/b1', revs: '3-4', head: true }),
  ],
  truncated: false, scanned: 7, oldest: 1,
}

describe('layoutGraph', () => {
  const l = layoutGraph(g)
  it('puts the newest revision on top and one column per lane', () => {
    const y = (rev: number) => l.nodes.find((n) => n.rev === rev)!.y
    expect(y(7)).toBeLessThan(y(6))
    expect(y(6)).toBeLessThan(y(1))
    expect(y(7)).toBe(HEAD_H + ROW_H / 2)
    const xs = l.lanes.map((x) => x.x)
    expect(xs[1] - xs[0]).toBe(COL_W)
    expect(xs[2] - xs[1]).toBe(COL_W)
  })
  it('extends a lane line between its first and last node', () => {
    const t = l.lanes[0]
    expect(t.y2! - t.y1!).toBeGreaterThan(0)
    expect(t.y1).toBe(l.nodes.find((n) => n.rev === 7)!.y)
  })
  it('connects copies and merges to their source lane', () => {
    expect(l.edges.map((e) => `${e.kind}:${e.rev}`).sort()).toEqual(['copy:3', 'copy:6', 'merge:7'])
    const m = l.edges.find((e) => e.kind === 'merge')!
    expect(m.x1).toBe(l.lanes[1].x)
    expect(m.x2).toBe(l.lanes[0].x)
  })
  it('skips connectors whose source is not a lane and handles an empty graph', () => {
    const l2 = layoutGraph({ ...g, nodes: [node(3, '/branches/b1', 'copy', { from: '/elsewhere/dir' })] })
    expect(l2.edges).toEqual([])
    const e = layoutGraph(null)
    expect(e.nodes).toEqual([])
    expect(e.width).toBeGreaterThan(0)
  })
})

describe('laneLabel', () => {
  it('prefixes tags and project folders', () => {
    expect(laneLabel({ kind: 'trunk', name: 'trunk', base: '' })).toBe('trunk')
    expect(laneLabel({ kind: 'tag', name: 'v1', base: '' })).toBe('tags/v1')
    expect(laneLabel({ kind: 'branch', name: 'x', base: '/proj' })).toBe('proj: x')
  })
})
