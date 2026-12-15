/** Rows [start, end) to render for a fixed-row-height virtual list. */
export function visibleRange(
  scrollTop: number, viewport: number, rowH: number, count: number, overscan = 8,
): { start: number; end: number } {
  if (count <= 0 || rowH <= 0) return { start: 0, end: 0 }
  const first = Math.floor(scrollTop / rowH)
  const visible = Math.ceil(viewport / rowH)
  const start = Math.max(0, first - overscan)
  const end = Math.min(count, first + visible + overscan)
  return { start, end }
}
