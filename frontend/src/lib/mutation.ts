// One local mutation per repo at a time (stage/unstage/discard/commit/resolve/cleanup/refs/lines/
// stash/history: merge, rebase, cherry-pick, revert, reset, continue/skip/abort).
// Every entry point — row actions, header buttons, keyboard, context menus, command
// registry/menu bar/shortcuts — reserves the repo synchronously before calling the
// backend and releases it only after the follow-up status refresh finished, so repeated
// clicks or keys while a slow action runs are refused instead of queued or overlapped.

export type MutationKind = 'staging' | 'unstaging' | 'discarding' | 'committing' | 'resolving' | 'cleanup' | 'refs' | 'lines' | 'stash' | 'history' | 'fileops'

export interface Reservation {
  readonly repoId: string
  readonly kind: MutationKind
}

export class MutationGate {
  private held = new Map<string, Reservation>()

  /** `onChange(repoId, kind | undefined)` mirrors the state (e.g. into ui.mutation). */
  constructor(private onChange: (repoId: string, kind: MutationKind | undefined) => void = () => {}) {}

  /** Current mutation of a repo, if any. */
  get(repoId: string): MutationKind | undefined {
    return this.held.get(repoId)?.kind
  }

  /** Reserve the repo; null when another mutation of it is running. */
  reserve(repoId: string, kind: MutationKind): Reservation | null {
    if (this.held.has(repoId)) return null
    const r: Reservation = { repoId, kind }
    this.held.set(repoId, r)
    this.onChange(repoId, kind)
    return r
  }

  /** Release a reservation; a stale one (repo closed and reserved again since) is ignored. */
  release(r: Reservation) {
    if (this.held.get(r.repoId) !== r) return
    this.held.delete(r.repoId)
    this.onChange(r.repoId, undefined)
  }

  /** Tab closed: drop its reservation (the running call's release then is a no-op). */
  forget(repoId: string) {
    if (this.held.delete(repoId)) this.onChange(repoId, undefined)
  }

  /**
   * Run `fn` under a reservation and then `after` (the status refresh) before releasing.
   * Returns `{ ran: false }` when the repo was busy (fn not called). Errors of fn propagate
   * (after `after` ran and the reservation was released).
   */
  async run<T>(
    repoId: string,
    kind: MutationKind,
    fn: () => Promise<T>,
    after: () => Promise<unknown> = async () => {},
  ): Promise<{ ran: false } | { ran: true; value: T }> {
    const r = this.reserve(repoId, kind)
    if (!r) return { ran: false }
    try {
      return { ran: true, value: await fn() }
    } finally {
      try {
        await after()
      } catch {
        /* the refresh reports its own errors */
      }
      this.release(r)
    }
  }
}
