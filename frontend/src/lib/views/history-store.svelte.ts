// Per-repo history state, kept outside the History component so a remount (hidden tabs are
// unmounted, see App.svelte) is cheap: loaded rows, paging position and selection survive.
import { errText } from '../api'
import { appendPage, mergeFirstPage, type HasHash } from './history-logic'
import { extendGraph, type GraphCache, type GraphCommit } from './graph-layout'

export type SearchKind = 'all' | 'message' | 'author' | 'hash'
export interface HistoryQuery { search: string; kind: SearchKind }
export type PageFetcher<T> = (skip: number, limit: number, q: HistoryQuery) => Promise<T[] | null | undefined>

export class HistoryPager<T extends HasHash & { parents?: string[] }> {
  commits = $state<T[]>([])
  loading = $state(false)
  /** A first page has been attempted (successfully or not). */
  loaded = $state(false)
  /** No more pages to fetch. */
  done = $state(false)
  /** Last refresh (first page) failure; loaded rows are kept and shown as stale. */
  error = $state('')
  /** Last "load more" failure; paging pauses until retryMore(). */
  moreError = $state('')
  selectedHash = $state<string | null>(null)
  /** Time base for relative dates (seconds), updated on every successful refresh. */
  now = $state(Date.now() / 1000)
  remotes = $state<string[]>(['origin', 'upstream'])
  /** refsVersion the rows were last requested for (-1: never). */
  refsVersion = -1

  /** Active search ("" = the full graph). */
  query = $state<HistoryQuery>({ search: '', kind: 'all' })
  private graphCache: GraphCache | null = null

  /** Lane layout of the loaded rows (extended per page; recomputed when the head of the list changed). */
  get graph(): GraphCache {
    const list: GraphCommit[] = this.commits.map((c) => ({ hash: c.hash, parents: c.parents ?? [] }))
    return (this.graphCache = extendGraph(this.graphCache, list))
  }

  /** Bumped on every refresh so late responses from an older load are dropped. */
  private gen = 0

  constructor(
    private fetchPage: PageFetcher<T>,
    readonly pageSize = 500,
  ) {}

  /** Re-fetch the first page; keeps the loaded tail only when continuity is proven. */
  async reload(): Promise<void> {
    const g = ++this.gen
    this.loading = true
    try {
      const page = (await this.fetchPage(0, this.pageSize, this.query)) ?? []
      if (g !== this.gen) return
      this.now = Date.now() / 1000
      const merged = mergeFirstPage(this.commits, page, this.pageSize)
      this.commits = merged.list
      if (merged.done !== null) this.done = merged.done
      this.error = ''
      this.moreError = ''
      // Keep the selected commit (and so the scroll anchor) when it still exists.
      const sel = this.selectedHash
      if (!sel || !this.commits.some((c) => c.hash === sel)) this.selectedHash = this.commits[0]?.hash ?? null
    } catch (e) {
      if (g !== this.gen) return
      // Keep what is shown: the view marks it stale and offers Retry.
      this.error = errText(e)
      if (!this.commits.length) this.done = true
    } finally {
      if (g === this.gen) {
        this.loading = false
        this.loaded = true
      }
    }
  }

  /** Applies a search (or clears it with an empty term): the list is replaced by the matching commits. */
  async setQuery(q: HistoryQuery): Promise<void> {
    const search = q.search.trim()
    if (search === this.query.search && q.kind === this.query.kind) return
    this.query = { search, kind: q.kind }
    this.gen++ // drop responses of the previous query
    this.commits = []
    this.done = false
    this.error = ''
    this.moreError = ''
    this.selectedHash = null
    this.loading = false
    await this.reload()
  }

  /** Fetch the next page (no-op while loading, finished, or paused by a page error). */
  async loadMore(): Promise<void> {
    if (this.loading || this.done || !this.loaded || this.moreError || !this.commits.length) return
    const g = this.gen
    this.loading = true
    try {
      const page = (await this.fetchPage(this.commits.length, this.pageSize, this.query)) ?? []
      if (g !== this.gen) return
      this.commits = appendPage(this.commits, page)
      this.done = page.length < this.pageSize
    } catch (e) {
      if (g !== this.gen) return
      this.moreError = errText(e)
    } finally {
      if (g === this.gen) this.loading = false
    }
  }

  /** Retry the page that failed. */
  retryMore(): Promise<void> {
    this.moreError = ''
    return this.loadMore()
  }
}

const pagers = new Map<string, HistoryPager<any>>()

/** The repo's history state (created on first use). */
export function historyPager<T extends HasHash & { parents?: string[] }>(repoId: string, fetchPage: PageFetcher<T>): HistoryPager<T> {
  let p = pagers.get(repoId)
  if (!p) {
    p = new HistoryPager<T>(fetchPage)
    pagers.set(repoId, p)
  }
  return p
}

/** Drop the repo's history state (tab closed). */
export function forgetHistory(repoId: string) {
  pagers.delete(repoId)
}
