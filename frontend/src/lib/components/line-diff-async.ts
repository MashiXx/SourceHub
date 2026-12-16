// Runs computeDiff in a Web Worker with a time budget, so large diffs never block the UI.
// CodeMirror's diffConfig.override is synchronous, so the editor is built only after the
// result arrives, with an override that returns the precomputed changes (cachedOverride).
import type { Change } from '@codemirror/merge'
import { boundedSyncDiff, coarseDiff, isTrivialDiff, toChanges, type DiffResult } from './line-diff'
import type { Hunk } from './line-select'
import type { DiffRequestMsg, DiffResponseMsg, HunksRequestMsg, HunksResponseMsg } from './line-diff.worker'

/** Time the worker may spend before falling back to a coarse block. */
export const WORKER_BUDGET_MS = 1500
/** Extra wait for the worker's answer (startup, transfer) before it is killed. */
const WORKER_SLACK_MS = 1000

/** CodeMirror documents use "\n" (its default line separator splits \r\n, \r and \n). */
export function normalizeEol(s: string): string {
  return s.indexOf('\r') < 0 ? s : s.replace(/\r\n?/g, '\n')
}

let worker: Worker | null = null
let nextId = 0
/** Pending requests; called with null when the worker died or was killed. */
const waiting = new Map<number, (r: any) => void>()

function getWorker(): Worker {
  if (!worker) {
    worker = new Worker(new URL('./line-diff.worker.ts', import.meta.url), { type: 'module' })
    worker.onmessage = (e: MessageEvent<DiffResponseMsg | HunksResponseMsg>) => {
      const cb = waiting.get(e.data.id)
      waiting.delete(e.data.id)
      cb?.(e.data)
    }
    worker.onerror = () => killWorker()
  }
  return worker
}

/** Terminates the worker; every waiting request settles with the coarse fallback. */
function killWorker() {
  worker?.terminate()
  worker = null
  const cbs = [...waiting.values()]
  waiting.clear()
  for (const cb of cbs) cb(null)
}

export interface DiffJob {
  promise: Promise<DiffResult>
  /** The result is no longer needed (a newer diff is shown). */
  cancel(): void
}

/**
 * Diffs `a` and `b` (already EOL-normalized) without blocking the UI: only trivially small
 * inputs (isTrivialDiff: ≤ 200 lines and 20,000 characters in total) are diffed on the UI thread
 * (≤ 50 ms); everything else goes to the worker. Without workers, larger inputs get the linear
 * coarse block instead of a precise diff.
 */
export function diffAsync(a: string, b: string, budgetMs = WORKER_BUDGET_MS): DiffJob {
  if (isTrivialDiff(a, b) || typeof Worker === 'undefined') {
    return { promise: Promise.resolve(boundedSyncDiff(a, b)), cancel: () => {} }
  }
  const id = ++nextId
  let timer: ReturnType<typeof setTimeout> | undefined
  const promise = new Promise<DiffResult>((resolve) => {
    let w: Worker
    try {
      w = getWorker()
    } catch {
      resolve(coarseDiff(a, b))
      return
    }
    waiting.set(id, (r: DiffResponseMsg | null) => {
      clearTimeout(timer)
      resolve(r ? { changes: r.changes, coarse: r.coarse, added: r.added, deleted: r.deleted } : coarseDiff(a, b))
    })
    // The worker checks its own deadline; this guards against it hanging (e.g. a huge
    // inner character diff) — kill it and fall back.
    timer = setTimeout(() => {
      if (waiting.has(id)) killWorker()
    }, budgetMs + WORKER_SLACK_MS)
    w.postMessage({ id, a, b, budgetMs } satisfies DiffRequestMsg)
  })
  return {
    promise,
    cancel: () => {
      clearTimeout(timer)
      // Stop a superseded job instead of letting newer ones queue behind it.
      if (waiting.delete(id) && waiting.size === 0) killWorker()
    },
  }
}

/**
 * A `diffConfig.override` that returns the precomputed changes for exactly (a, b), and for
 * anything else (CodeMirror re-diffing other text, which a read-only view shouldn't do) a
 * bounded synchronous diff: precise only for trivial inputs, else the linear coarse block.
 */
export function cachedOverride(a: string, b: string, r: DiffResult): (x: string, y: string) => readonly Change[] {
  const changes = toChanges(r.changes)
  return (x, y) => (x === a && y === b ? changes : toChanges(boundedSyncDiff(x, y).changes))
}

export interface HunksJob {
  /** The hunks, or null when line selection is not available (budget exceeded, no worker, worker died). */
  promise: Promise<Hunk[] | null>
  cancel(): void
}

/**
 * Hunks (line-selection regions) of the raw texts, computed in the diff worker so a big file
 * never blocks the UI thread. Without workers nothing is computed (selection unavailable).
 */
export function hunksAsync(a: string, b: string, budgetMs = 1000): HunksJob {
  if (typeof Worker === 'undefined') return { promise: Promise.resolve(null), cancel: () => {} }
  const id = ++nextId
  let timer: ReturnType<typeof setTimeout> | undefined
  const promise = new Promise<Hunk[] | null>((resolve) => {
    let w: Worker
    try {
      w = getWorker()
    } catch {
      resolve(null)
      return
    }
    waiting.set(id, (r: HunksResponseMsg | null) => {
      clearTimeout(timer)
      resolve(r?.hunks ?? null)
    })
    timer = setTimeout(() => {
      if (waiting.has(id)) killWorker()
    }, budgetMs + WORKER_SLACK_MS)
    w.postMessage({ id, a, b, budgetMs, kind: 'hunks' } satisfies HunksRequestMsg)
  })
  return {
    promise,
    cancel: () => {
      clearTimeout(timer)
      if (waiting.delete(id) && waiting.size === 0) killWorker()
    },
  }
}
