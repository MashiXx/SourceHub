// Per-key reload scheduler with a dirty flag: at most one load per key is in flight, and a
// request that arrives while one is running schedules exactly one more load after it, so
// the last result always reflects the latest change notification.

export interface RefresherHooks<T> {
  /** Called when a load chain starts (data is now of unknown freshness). */
  start?(key: string): void
  /** A load succeeded. `final` is false when another load is already queued. */
  ok(key: string, value: T, final: boolean): void
  /** A load failed. `final` as for ok. */
  error(key: string, err: unknown, final: boolean): void
}

interface Chain {
  dirty: boolean
  done: Promise<void>
}

export class Refresher<T> {
  private chains = new Map<string, Chain>()

  constructor(
    private load: (key: string) => Promise<T>,
    private hooks: RefresherHooks<T>,
  ) {}

  /** True while a load for `key` is running. */
  busy(key: string): boolean {
    return this.chains.has(key)
  }

  /**
   * Request a reload. Resolves after the load chain that will include this request ends
   * (i.e. once data at least as new as this call has been delivered or failed).
   */
  request(key: string): Promise<void> {
    const cur = this.chains.get(key)
    if (cur) {
      cur.dirty = true
      return cur.done
    }
    const chain: Chain = { dirty: false, done: Promise.resolve() }
    this.chains.set(key, chain)
    this.hooks.start?.(key)
    chain.done = this.run(key, chain)
    return chain.done
  }

  /** Forget a key (e.g. tab closed): results of its in-flight load are dropped. */
  forget(key: string) {
    this.chains.delete(key)
  }

  private async run(key: string, chain: Chain): Promise<void> {
    try {
      do {
        chain.dirty = false
        let value: T
        try {
          value = await this.load(key)
        } catch (e) {
          if (this.chains.get(key) !== chain) return
          this.hooks.error(key, e, !chain.dirty)
          continue
        }
        if (this.chains.get(key) !== chain) return
        this.hooks.ok(key, value, !chain.dirty)
      } while (chain.dirty)
    } finally {
      if (this.chains.get(key) === chain) this.chains.delete(key)
    }
  }
}
