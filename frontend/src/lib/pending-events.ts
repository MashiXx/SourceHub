// Holds per-repo events that arrived before the repo was registered as a tab (e.g. a
// watcher failing while OpenRepo is still returning). The latest value per repo wins;
// entries expire after `ttlMs` so a never-registered repo does not leak.
export class PendingEvents<T> {
  private items = new Map<string, { value: T; at: number }>()
  private now: () => number
  private ttlMs: number

  constructor(opts: { now?: () => number; ttlMs?: number } = {}) {
    this.now = opts.now ?? (() => Date.now())
    this.ttlMs = opts.ttlMs ?? 30_000
  }

  /** Remember `value` for `repoId` until it is taken or expires. */
  put(repoId: string, value: T) {
    this.prune()
    this.items.set(repoId, { value, at: this.now() })
  }

  /** Remove and return the repo's pending value (undefined when none or expired). */
  take(repoId: string): T | undefined {
    this.prune()
    const e = this.items.get(repoId)
    this.items.delete(repoId)
    return e?.value
  }

  /** Drop the repo's pending value (tab closed). */
  drop(repoId: string) {
    this.items.delete(repoId)
  }

  get size(): number {
    this.prune()
    return this.items.size
  }

  private prune() {
    const limit = this.now() - this.ttlMs
    for (const [k, e] of this.items) if (e.at < limit) this.items.delete(k)
  }
}
