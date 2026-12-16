// Pure layout of the revision graph: lanes are columns, the revisions that carry a node are rows
// (newest on top), copies and merges are connectors between lanes.
import type { vcs } from '../../../wailsjs/go/models'

export type Graph = Pick<vcs.RevGraph, 'lanes' | 'nodes' | 'truncated' | 'scanned' | 'oldest'>

export const COL_W = 132
export const ROW_H = 30
export const HEAD_H = 56
export const PAD_X = 24
export const PAD_B = 24

export interface LaneLayout {
  id: string
  kind: string
  label: string
  x: number
  /** Vertical extent of the lane line (rows of its first and last node); null when it has no node. */
  y1: number | null
  y2: number | null
}

export interface NodeLayout {
  key: string
  rev: number
  lane: string
  kind: string
  x: number
  y: number
  head: boolean
  author: string
  time: number
  message: string
  from: string
  fromRev: number
  revs: string
}

export interface EdgeLayout {
  kind: 'copy' | 'merge'
  key: string
  fromLane: string
  toLane: string
  x1: number
  x2: number
  y: number
  rev: number
}

export interface GraphLayout {
  lanes: LaneLayout[]
  nodes: NodeLayout[]
  edges: EdgeLayout[]
  width: number
  height: number
}

/** Short lane caption: "trunk", the branch name, "tags/v1"; project folders are prefixed ("proj: x"). */
export function laneLabel(l: { kind: string; name: string; base: string }): string {
  const n = l.kind === 'tag' ? `tags/${l.name}` : l.name
  return l.base ? `${l.base.replace(/^\//, '')}: ${n}` : n
}

export function layoutGraph(g: Graph | null): GraphLayout {
  const lanes = g?.lanes ?? []
  const nodes = g?.nodes ?? []
  const col = new Map<string, number>()
  lanes.forEach((l, i) => col.set(l.id, i))
  const revs = [...new Set(nodes.map((n) => n.rev))].sort((a, b) => b - a)
  const row = new Map<number, number>()
  revs.forEach((r, i) => row.set(r, i))
  const xOf = (id: string) => PAD_X + (col.get(id) ?? 0) * COL_W + COL_W / 2 - PAD_X / 2
  const yOf = (rev: number) => HEAD_H + (row.get(rev) ?? 0) * ROW_H + ROW_H / 2

  const outNodes: NodeLayout[] = nodes.map((n, i) => ({
    key: `${n.rev}:${n.lane}:${n.kind}:${i}`,
    rev: n.rev, lane: n.lane, kind: n.kind, x: xOf(n.lane), y: yOf(n.rev), head: n.head,
    author: n.author, time: n.time, message: n.message, from: n.from, fromRev: n.fromRev, revs: n.revs,
  }))
  const outLanes: LaneLayout[] = lanes.map((l) => {
    const ys = outNodes.filter((n) => n.lane === l.id).map((n) => n.y)
    return { id: l.id, kind: l.kind, label: laneLabel(l), x: xOf(l.id), y1: ys.length ? Math.min(...ys) : null, y2: ys.length ? Math.max(...ys) : null }
  })
  const edges: EdgeLayout[] = []
  for (const n of outNodes) {
    if ((n.kind === 'copy' || n.kind === 'merge') && col.has(n.from)) {
      edges.push({ kind: n.kind, key: `e${n.key}`, fromLane: n.from, toLane: n.lane, x1: xOf(n.from), x2: n.x, y: n.y, rev: n.rev })
    }
  }
  const width = Math.max(lanes.length * COL_W + PAD_X, 240)
  return { lanes: outLanes, nodes: outNodes, edges, width, height: HEAD_H + revs.length * ROW_H + PAD_B }
}

/** Lane colors cycle through the theme's accent tokens (CSS variables; no hard-coded colors). */
export const LANE_COLORS = ['var(--accent)', 'var(--added)', 'var(--modified)', 'var(--deleted)', 'var(--syn-keyword)', 'var(--syn-function)']
export const laneColor = (i: number) => LANE_COLORS[i % LANE_COLORS.length]
