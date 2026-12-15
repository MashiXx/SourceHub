// Pure helpers for the repository tab strip (roving tabs) and for limiting how many repo
// views stay mounted (hidden tabs are unmounted beyond the most recently used few).

/** DOM-safe ids for a repo's tab and its tab panel (repo ids contain ':' '/' '\\'). */
export function tabDomIds(repoId: string): { tab: string; panel: string } {
  let h = 0
  for (let i = 0; i < repoId.length; i++) h = (Math.imul(h, 31) + repoId.charCodeAt(i)) | 0
  const key = `${(h >>> 0).toString(36)}-${repoId.replace(/[^A-Za-z0-9_-]/g, '_')}`
  return { tab: `sh-tab-${key}`, panel: `sh-tabpanel-${key}` }
}

/**
 * Index of the tab to move to for a key in a horizontal tablist (wrapping arrows,
 * Home/End), or null when the key is not a tab navigation key.
 */
export function tabKeyTarget(key: string, count: number, cur: number): number | null {
  if (count <= 0) return null
  const from = cur < 0 ? 0 : cur
  switch (key) {
    case 'ArrowRight':
      return (from + 1) % count
    case 'ArrowLeft':
      return (from - 1 + count) % count
    case 'Home':
      return 0
    case 'End':
      return count - 1
    default:
      return null
  }
}

/** Most-recently-used list: `id` moved to the front, capped at `max` entries. */
export function mruTouch(list: readonly string[], id: string, max: number): string[] {
  return [id, ...list.filter((x) => x !== id)].slice(0, Math.max(1, max))
}
