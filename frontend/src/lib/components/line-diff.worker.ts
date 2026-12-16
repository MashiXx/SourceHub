// Computes line diffs off the UI thread (see line-diff-async.ts).
import { computeDiff } from './line-diff'
import { hunks, type Hunk } from './line-select'

export interface DiffRequestMsg { id: number; a: string; b: string; budgetMs: number; kind?: 'diff' }
export interface DiffResponseMsg { id: number; changes: number[]; coarse: boolean; added: number; deleted: number }
/** Hunks (line-selection regions) of raw texts; `hunks: null` = the budget was exceeded. */
export interface HunksRequestMsg { id: number; a: string; b: string; budgetMs: number; kind: 'hunks' }
export interface HunksResponseMsg { id: number; kind: 'hunks'; hunks: Hunk[] | null }

self.onmessage = (e: MessageEvent<DiffRequestMsg | HunksRequestMsg>) => {
  const { id, a, b, budgetMs } = e.data
  if (e.data.kind === 'hunks') {
    ;(self as unknown as Worker).postMessage({ id, kind: 'hunks', hunks: hunks(a, b, { deadline: performance.now() + budgetMs }) } satisfies HunksResponseMsg)
    return
  }
  const r = computeDiff(a, b, { deadline: performance.now() + budgetMs })
  ;(self as unknown as Worker).postMessage({ id, changes: r.changes, coarse: r.coarse, added: r.added, deleted: r.deleted } satisfies DiffResponseMsg)
}
