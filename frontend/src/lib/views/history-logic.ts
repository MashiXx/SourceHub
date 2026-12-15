// Pure helpers for the History view's incremental reload.

export interface HasHash { hash: string }

/**
 * Merges a freshly loaded first page of history with the list already shown.
 *
 * Only the first page is re-fetched on a refs change. If the last commit of the fresh page
 * is also in the old list, the history below it is unchanged (git log order is
 * deterministic for the same graph), so the already-loaded tail is kept instead of being
 * re-fetched. Otherwise the list restarts from the fresh page and paging continues.
 *
 * `done` is true when the fresh page was short (history ended within it).
 */
export function mergeFirstPage<T extends HasHash>(old: readonly T[], fresh: readonly T[], pageSize: number): { list: T[]; done: boolean | null } {
  if (fresh.length < pageSize) return { list: [...fresh], done: true }
  const last = fresh[fresh.length - 1]?.hash
  const k = last ? old.findIndex((c) => c.hash === last) : -1
  if (k < 0 || k === old.length - 1) return { list: [...fresh], done: k < 0 ? false : null }
  const seen = new Set(fresh.map((c) => c.hash))
  const tail = old.slice(k + 1).filter((c) => !seen.has(c.hash))
  return { list: [...fresh, ...tail], done: null }
}

/** Appends a page, skipping commits already listed (protects against shifted offsets). */
export function appendPage<T extends HasHash>(list: readonly T[], page: readonly T[]): T[] {
  const seen = new Set(list.map((c) => c.hash))
  return [...list, ...page.filter((c) => !seen.has(c.hash))]
}
