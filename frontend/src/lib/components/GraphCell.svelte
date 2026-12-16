<script lang="ts">
  // One row of the commit graph as SVG, aligned to the 28 px history row (see graph-layout.ts for
  // the line geometry). Decorative: the row's accessible name comes from the commit itself.
  import { GRAPH_LANE_W as LANE_W, visibleLane, type GraphRow } from '../views/graph-layout'

  let { row, lanes, merge = false, height = 28 }: { row: GraphRow; lanes: number; merge?: boolean; height?: number } = $props()

  // Lanes past the visible columns collapse onto the last one so nodes and lines never leave the SVG.
  const x = (lane: number) => visibleLane(lane, lanes) * LANE_W + LANE_W / 2
  const col = (c: number) => `var(--graph-${c % 8})`
  const mid = $derived(height / 2)
  const width = $derived(lanes * LANE_W)

  /** Straight when the lane doesn't change, else an S-curve between the two edges. */
  function path(l: { from: number; to: number; kind: string }): string {
    const x0 = x(l.from)
    const x1 = x(l.to)
    // 'fork' ends at the node (center), 'merge' starts there, 'pass' spans the whole row.
    const y0 = l.kind === 'merge' ? mid : 0
    const y1 = l.kind === 'fork' ? mid : height
    if (x0 === x1) return `M${x0} ${y0}V${y1}`
    const ym = (y0 + y1) / 2
    return `M${x0} ${y0}C${x0} ${ym} ${x1} ${ym} ${x1} ${y1}`
  }
</script>

<svg data-graph {width} {height} viewBox="0 0 {width} {height}" aria-hidden="true" focusable="false" class="block shrink-0">
  {#each row.lines as l, i (i)}
    <path d={path(l)} stroke={col(l.color)} stroke-width="1.75" fill="none" stroke-linecap="round" />
  {/each}
  <circle
    cx={x(row.lane)}
    cy={mid}
    r={merge ? 3.5 : 4}
    fill={merge ? 'var(--surface-1)' : col(row.color)}
    stroke={col(row.color)}
    stroke-width={merge ? 2 : 0}
  />
</svg>
