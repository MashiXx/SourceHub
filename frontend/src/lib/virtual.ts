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

/**
 * Indices to render: the visible range plus `pin` (the active option) when it lies outside
 * it, so an `aria-activedescendant` reference never points at an unmounted row after the
 * user scrolled the active row out of view. Sorted ascending.
 */
export function renderedIndices(range: { start: number; end: number }, pin: number, count: number): number[] {
  const out: number[] = []
  const pinned = pin >= 0 && pin < count && (pin < range.start || pin >= range.end)
  if (pinned && pin < range.start) out.push(pin)
  for (let i = range.start; i < range.end; i++) out.push(i)
  if (pinned && pin >= range.end) out.push(pin)
  return out
}
