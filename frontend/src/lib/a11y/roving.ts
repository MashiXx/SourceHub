// Roving focus helpers shared by the menu bar, dropdown menus and the file-list context menu.

/**
 * Next enabled index moving `dir` from `from` in a wrapping list of `count` items.
 * `from < 0` means "nothing active": moving forward lands on the first enabled item, backward on the last.
 * Returns -1 when no item is enabled.
 */
export function rovingStep(count: number, from: number, dir: 1 | -1, enabled: (i: number) => boolean = () => true): number {
  if (count <= 0) return -1
  const start = from < 0 ? (dir > 0 ? -1 : count) : from
  for (let k = 1; k <= count; k++) {
    const i = (((start + dir * k) % count) + count) % count
    if (enabled(i)) return i
  }
  return -1
}

export const rovingFirst = (count: number, enabled?: (i: number) => boolean) => rovingStep(count, -1, 1, enabled)
export const rovingLast = (count: number, enabled?: (i: number) => boolean) => rovingStep(count, -1, -1, enabled)

/**
 * Maps a vertical-menu navigation key to the new active index, or null when the key isn't a navigation key.
 */
export function menuKeyIndex(key: string, count: number, cur: number, enabled?: (i: number) => boolean): number | null {
  switch (key) {
    case 'ArrowDown':
      return rovingStep(count, cur, 1, enabled)
    case 'ArrowUp':
      return rovingStep(count, cur, -1, enabled)
    case 'Home':
      return rovingFirst(count, enabled)
    case 'End':
      return rovingLast(count, enabled)
    default:
      return null
  }
}
