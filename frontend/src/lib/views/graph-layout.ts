// Commit-graph lane layout, computed incrementally from `hash` + `parents` (newest first, children
// before parents — the order both backends return). Pure; the History view renders the rows as SVG.
//
// Line geometry inside a row (x = lane, y = 0 top edge … node center … bottom edge):
//   'pass'  : top edge lane `from` -> bottom edge lane `to`   (a lane that goes by this commit)
//   'fork'  : top edge lane `from` -> the node               (a child's line arriving; several = branches meet here)
//   'merge' : the node -> bottom edge lane `to`              (a line to a parent; several = merge commit)

export interface GraphCommit { hash: string; parents: string[] }
export type LineKind = 'pass' | 'merge' | 'fork'
export interface GraphLine { from: number; to: number; color: number; kind: LineKind }
export interface GraphRow { lane: number; color: number; lines: GraphLine[] }
export interface GraphState {
  /** Per lane: the hash it is waiting for (the parent its line leads to), or null when free. */
  lanes: (string | null)[]
  colors: number[]
  nextColor: number
  /** Widest the graph has been so far (number of lanes). */
  maxLanes: number
}

/** Horizontal pitch of a lane in px (the SVG cell and its column width use it). */
export const GRAPH_LANE_W = 14

/** Lane index to draw at when only `lanes` columns are visible: lanes beyond the last column share it. */
export const visibleLane = (lane: number, lanes: number) => Math.min(lane, Math.max(0, lanes - 1))

export const emptyGraphState = (): GraphState => ({ lanes: [], colors: [], nextColor: 0, maxLanes: 1 })

/** Lays out `commits`, continuing from `prev` (the state after the previous page). `prev` is not modified. */
export function layoutGraph(commits: readonly GraphCommit[], prev?: GraphState): { rows: GraphRow[]; state: GraphState } {
  const lanes = prev ? [...prev.lanes] : []
  const colors = prev ? [...prev.colors] : []
  let nextColor = prev?.nextColor ?? 0
  let maxLanes = prev?.maxLanes ?? 1
  const rows: GraphRow[] = new Array(commits.length)

  for (let n = 0; n < commits.length; n++) {
    const { hash, parents } = commits[n]
    const waiting: number[] = [] // lanes whose line arrives at this commit
    let firstFree = -1
    for (let i = 0; i < lanes.length; i++) {
      if (lanes[i] === hash) waiting.push(i)
      else if (lanes[i] === null && firstFree < 0) firstFree = i
    }
    const freeAtStart = new Set<number>()
    for (let i = 0; i < lanes.length; i++) if (lanes[i] === null) freeAtStart.add(i)

    let lane: number
    let color: number
    if (waiting.length) {
      lane = waiting[0]
      color = colors[lane]
    } else {
      lane = firstFree >= 0 ? firstFree : lanes.length
      color = nextColor++
      lanes[lane] = null // reserve (tip: nothing arrives)
      colors[lane] = color
    }

    const lines: GraphLine[] = []
    for (let i = 0; i < lanes.length; i++) {
      if (lanes[i] !== null && !waiting.includes(i)) lines.push({ from: i, to: i, color: colors[i], kind: 'pass' })
    }
    for (const w of waiting) lines.push({ from: w, to: lane, color: colors[w], kind: 'fork' })
    for (const w of waiting) if (w !== lane) lanes[w] = null
    lanes[lane] = null

    for (let p = 0; p < parents.length; p++) {
      const ph = parents[p]
      let target = lanes.indexOf(ph) // already expected in a lane: join it
      if (target < 0) {
        if (p === 0) target = lane
        else {
          target = -1
          for (let i = 0; i < lanes.length; i++) if (lanes[i] === null && freeAtStart.has(i) && i !== lane) { target = i; break }
          if (target < 0) target = lanes.length
        }
        lanes[target] = ph
        colors[target] = p === 0 ? color : nextColor++
      }
      lines.push({ from: lane, to: target, color: colors[target], kind: 'merge' })
    }

    while (lanes.length && lanes[lanes.length - 1] === null) {
      lanes.pop()
      colors.pop()
    }
    maxLanes = Math.max(maxLanes, lanes.length, lane + 1)
    for (const l of lines) maxLanes = Math.max(maxLanes, l.from + 1, l.to + 1)
    rows[n] = { lane, color, lines }
  }
  return { rows, state: { lanes, colors, nextColor, maxLanes } }
}

/** Cached layout of a growing list: `hashes` is the list it was computed for. */
export interface GraphCache { rows: GraphRow[]; state: GraphState; hashes: string[] }

/**
 * Brings a cached layout up to date with `commits`. When the cache's list is a prefix of
 * `commits` (another page appended) only the new commits are laid out; otherwise (reload with
 * rewritten or newer history) everything is recomputed.
 */
export function extendGraph(cache: GraphCache | null, commits: readonly GraphCommit[]): GraphCache {
  const k = cache?.hashes.length ?? 0
  // Every cached hash must still be at its place (cheap string compares), else the rows are stale.
  let prefixOk = !!cache && k <= commits.length
  for (let i = 0; prefixOk && i < k; i++) if (commits[i].hash !== cache!.hashes[i]) prefixOk = false
  if (cache && prefixOk && k === commits.length) return cache
  if (cache && prefixOk && k > 0) {
    const more = layoutGraph(commits.slice(k), cache.state)
    return { rows: cache.rows.concat(more.rows), state: more.state, hashes: cache.hashes.concat(commits.slice(k).map((c) => c.hash)) }
  }
  const full = layoutGraph(commits)
  return { rows: full.rows, state: full.state, hashes: commits.map((c) => c.hash) }
}
