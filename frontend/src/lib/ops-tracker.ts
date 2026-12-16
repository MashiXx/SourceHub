// Pure bookkeeping for remote operations (fetch/pull/push), one per repo.
//
// Races handled here (see docs/reviews/codex-review-1.md item 1):
// - a per-repo reservation is taken synchronously before Start* is called, so a double
//   click cannot start two operations;
// - Start* returning "" means the backend already runs an op for the repo ("busy");
// - op:progress / op:done may arrive before Start* resolves with the op id: events whose
//   op id is unknown are buffered (for `bufferMs`) and replayed when the id arrives;
// - closing a tab drops the repo's op state; late events and late Start* results from the
//   closed instance are ignored, even when the same repo id is opened again.

export type OpKind = 'fetch' | 'pull' | 'push' | 'update' | 'switch' | 'merge' | 'submodule' | 'lfs'

export interface TrackedOp {
  /** "" while Start* has not returned yet (pending). */
  opId: string
  kind: OpKind
  line: string
}

export interface ProgressEvent { opId: string; repoId: string; line: string }
export interface DoneEvent { opId: string; repoId: string; kind: OpKind | string; error: string }

/** Handle for one reservation; pass it back to resolve()/fail(). */
export interface Reservation { repoId: string; gen: number; kind: OpKind }

export type ResolveResult =
  /** Op is running and tracked. `cancel` is true when the user canceled while pending. */
  | { status: 'tracked'; cancel: boolean }
  /** Op already finished (its op:done was buffered and has now been delivered). */
  | { status: 'done' }
  /** Backend refused: another op is running for this repo. */
  | { status: 'busy' }
  /** The tab was closed (or reopened) in the meantime; the op is not tracked. */
  | { status: 'stale' }

export interface TrackerHooks {
  /** Called whenever the visible op of a repo changes (undefined = idle). */
  set(repoId: string, op: TrackedOp | undefined): void
  /** Called once per tracked op when it finishes. */
  done(ev: DoneEvent): void
  now?: () => number
  bufferMs?: number
}

interface Entry {
  gen: number
  op: TrackedOp
  cancelRequested: boolean
}

type Buffered = { at: number; progress: string | null; done: DoneEvent | null }

export class OpsTracker {
  private entries = new Map<string, Entry>()
  private gens = new Map<string, number>()
  private buffer = new Map<string, Buffered>()
  private ignored = new Set<string>()
  private now: () => number
  private bufferMs: number

  constructor(private hooks: TrackerHooks) {
    this.now = hooks.now ?? (() => Date.now())
    this.bufferMs = hooks.bufferMs ?? 10_000
  }

  /** Current op (pending or running) for a repo. */
  get(repoId: string): TrackedOp | undefined {
    return this.entries.get(repoId)?.op
  }

  /** Synchronously reserve the repo for an op; null when one is already pending/running. */
  reserve(repoId: string, kind: OpKind): Reservation | null {
    if (this.entries.has(repoId)) return null
    const gen = this.gens.get(repoId) ?? 0
    const op: TrackedOp = { opId: '', kind, line: '' }
    this.entries.set(repoId, { gen, op, cancelRequested: false })
    this.hooks.set(repoId, { ...op })
    return { repoId, gen, kind }
  }

  /** Start* resolved with `opId` ("" = backend busy). */
  resolve(r: Reservation, opId: string): ResolveResult {
    this.prune()
    const e = this.entries.get(r.repoId)
    const current = e && e.gen === r.gen && e.op.opId === ''
    if (!current) {
      // Closed (or reopened) meanwhile: forget this op entirely.
      if (opId) {
        this.ignored.add(opId)
        this.buffer.delete(opId)
      }
      return { status: 'stale' }
    }
    if (!opId) {
      this.entries.delete(r.repoId)
      this.hooks.set(r.repoId, undefined)
      return { status: 'busy' }
    }
    e.op.opId = opId
    const b = this.buffer.get(opId)
    this.buffer.delete(opId)
    if (b?.done) {
      this.finish(r.repoId, b.done)
      return { status: 'done' }
    }
    if (b?.progress != null) e.op.line = b.progress
    this.hooks.set(r.repoId, { ...e.op })
    return { status: 'tracked', cancel: e.cancelRequested }
  }

  /** Start* threw: release the reservation. */
  fail(r: Reservation) {
    const e = this.entries.get(r.repoId)
    if (e && e.gen === r.gen && e.op.opId === '') {
      this.entries.delete(r.repoId)
      this.hooks.set(r.repoId, undefined)
    }
  }

  /**
   * User asked to cancel the repo's op. Returns the op id to cancel now, or null when the
   * op is still pending (the cancel is then reported by resolve() as `cancel: true`).
   */
  requestCancel(repoId: string): string | null {
    const e = this.entries.get(repoId)
    if (!e) return null
    if (!e.op.opId) {
      e.cancelRequested = true
      return null
    }
    return e.op.opId
  }

  progress(ev: ProgressEvent) {
    this.prune()
    if (this.ignored.has(ev.opId)) return
    const e = this.entries.get(ev.repoId)
    if (e && e.op.opId === ev.opId) {
      e.op.line = ev.line
      this.hooks.set(ev.repoId, { ...e.op })
      return
    }
    const b = this.bufferFor(ev.opId)
    if (!b.done) b.progress = ev.line
  }

  done(ev: DoneEvent) {
    this.prune()
    if (this.ignored.has(ev.opId)) {
      this.ignored.delete(ev.opId) // an op finishes once
      return
    }
    const e = this.entries.get(ev.repoId)
    if (e && e.op.opId === ev.opId) {
      this.finish(ev.repoId, ev)
      return
    }
    this.bufferFor(ev.opId).done = ev
  }

  /**
   * Tab closed: drop the repo's op state. Returns the op id that should be canceled (the
   * backend cancels a closed repo's ops itself; callers may still ask, best-effort).
   */
  close(repoId: string): string | null {
    this.gens.set(repoId, (this.gens.get(repoId) ?? 0) + 1)
    const e = this.entries.get(repoId)
    if (!e) return null
    this.entries.delete(repoId)
    this.hooks.set(repoId, undefined)
    if (e.op.opId) {
      this.ignored.add(e.op.opId)
      this.buffer.delete(e.op.opId)
      return e.op.opId
    }
    return null
  }

  /** Number of buffered unknown-op entries (for tests). */
  get buffered(): number {
    this.prune()
    return this.buffer.size
  }

  private finish(repoId: string, ev: DoneEvent) {
    this.entries.delete(repoId)
    this.hooks.set(repoId, undefined)
    this.hooks.done(ev)
  }

  private bufferFor(opId: string): Buffered {
    let b = this.buffer.get(opId)
    if (!b) {
      b = { at: this.now(), progress: null, done: null }
      this.buffer.set(opId, b)
    }
    return b
  }

  private prune() {
    const limit = this.now() - this.bufferMs
    for (const [id, b] of this.buffer) if (b.at < limit) this.buffer.delete(id)
  }
}
