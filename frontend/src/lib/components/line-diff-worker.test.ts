import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { hunks } from './line-select'
import type { HunksRequestMsg, HunksResponseMsg } from './line-diff.worker'

// Loads the real worker module with a stand-in `self`, then checks that the hunks it posts back
// are exactly what the synchronous hunks() computes for the same texts.
type Self = { onmessage: ((e: MessageEvent) => void) | null; postMessage: (m: unknown) => void }
const posted: unknown[] = []
const fake: Self = { onmessage: null, postMessage: (m) => posted.push(m) }
const had = 'self' in globalThis
const prev = (globalThis as { self?: unknown }).self

beforeAll(async () => {
  ;(globalThis as { self?: unknown }).self = fake
  await import('./line-diff.worker')
})
afterAll(() => {
  if (had) (globalThis as { self?: unknown }).self = prev
  else delete (globalThis as { self?: unknown }).self
})

function workerHunks(a: string, b: string, id: number): HunksResponseMsg {
  posted.length = 0
  fake.onmessage!({ data: { id, a, b, budgetMs: 5_000, kind: 'hunks' } satisfies HunksRequestMsg } as MessageEvent)
  expect(posted).toHaveLength(1)
  return posted[0] as HunksResponseMsg
}

const lines = (n: number, f: (i: number) => string) => Array.from({ length: n }, (_, i) => f(i)).join('\n') + '\n'

const samples: [string, string, string][] = [
  ['one changed line', 'a\nb\nc\n', 'a\nB\nc\n'],
  ['pure insertion', 'a\nc\n', 'a\nb1\nb2\nc\n'],
  ['pure deletion', 'a\nb\nc\nd\n', 'a\nd\n'],
  ['new file', '', 'x\ny\n'],
  ['deleted file', 'x\ny\n', ''],
  ['no trailing newline', 'a\nb', 'a\nb\nc'],
  ['identical', 'same\n', 'same\n'],
  ['several hunks far apart', lines(120, (i) => `line ${i}`), lines(120, (i) => (i % 37 === 5 ? `edited ${i}` : `line ${i}`))],
  ['moved block', lines(40, (i) => `r${i}`), lines(40, (i) => `r${(i + 10) % 40}`)],
]

describe('diff worker hunks', () => {
  samples.forEach(([name, a, b], i) => {
    it(`match the synchronous hunks(): ${name}`, () => {
      const r = workerHunks(a, b, i + 1)
      expect(r.id).toBe(i + 1)
      expect(r.kind).toBe('hunks')
      expect(r.hunks).not.toBeNull()
      expect(r.hunks).toEqual(hunks(a, b))
    })
  })
})
