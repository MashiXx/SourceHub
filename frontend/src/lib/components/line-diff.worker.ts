// Computes line diffs off the UI thread (see line-diff-async.ts).
import { computeDiff } from './line-diff'

export interface DiffRequestMsg { id: number; a: string; b: string; budgetMs: number }
export interface DiffResponseMsg { id: number; changes: number[]; coarse: boolean }

self.onmessage = (e: MessageEvent<DiffRequestMsg>) => {
  const { id, a, b, budgetMs } = e.data
  const r = computeDiff(a, b, { deadline: performance.now() + budgetMs })
  ;(self as unknown as Worker).postMessage({ id, changes: r.changes, coarse: r.coarse } satisfies DiffResponseMsg)
}
