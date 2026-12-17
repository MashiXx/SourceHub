// Pure helpers for the History view's incremental reload.

export interface HasHash { hash: string }

/**
 * Merges a freshly loaded first page of history with the list already shown.
 *
 * Only the first page is re-fetched on a refs change. The already-loaded tail is kept only
 * when continuity is proven: the fresh page must END with exactly the old list's first k+1
 * commits, in order (i.e. new commits were only added on top, as after a commit or a
 * fast-forward), and none of the kept tail may reappear in the fresh page. Anything else
 * — rewritten history (amend/rebase/reset), a merge that interleaves commits, reordering —
 * resets paging to the fresh page (done = false), so later pages are fetched again.
 *
 * `done` is true when the fresh page was short (history ended within it); null keeps the
 * previous done state (the old tail and its paging position are still valid).
 */
export function mergeFirstPage<T extends HasHash>(old: readonly T[], fresh: readonly T[], pageSize: number): { list: T[]; done: boolean | null } {
  if (fresh.length < pageSize) return { list: [...fresh], done: true }
  const reset = { list: [...fresh], done: false }
  const last = fresh[fresh.length - 1]?.hash
  const k = last ? old.findIndex((c) => c.hash === last) : -1
  if (k < 0) return reset
  // old[0..k] must equal the last k+1 commits of the fresh page, commit by commit.
  const offset = fresh.length - (k + 1)
  if (offset < 0) return reset
  for (let i = 0; i <= k; i++) if (old[i].hash !== fresh[offset + i].hash) return reset
  const tail = old.slice(k + 1)
  const seen = new Set(fresh.map((c) => c.hash))
  if (tail.some((c) => seen.has(c.hash))) return reset
  return { list: [...fresh, ...tail], done: null }
}

/** Appends a page, skipping commits already listed (protects against shifted offsets). */
export function appendPage<T extends HasHash>(list: readonly T[], page: readonly T[]): T[] {
  const seen = new Set(list.map((c) => c.hash))
  return [...list, ...page.filter((c) => !seen.has(c.hash))]
}

export type HistoryRow<T> = { kind: 'worktree'; count: number } | { kind: 'commit'; commit: T; unpushed: boolean }

/**
 * The History list's rows: a leading "Working Tree" row while there are uncommitted changes, then the
 * commits, those whose hash is in `unpushed` marked as such. (`behind` is accepted for the incoming
 * marks, which are detected separately.)
 */
export function historyRows<T extends HasHash>(
  commits: readonly T[],
  opts: { dirty: number; unpushed: ReadonlySet<string>; behind: number },
): HistoryRow<T>[] {
  const rows: HistoryRow<T>[] = []
  if (opts.dirty > 0) rows.push({ kind: 'worktree', count: opts.dirty })
  for (const commit of commits) rows.push({ kind: 'commit', commit, unpushed: opts.unpushed.has(commit.hash) })
  return rows
}
