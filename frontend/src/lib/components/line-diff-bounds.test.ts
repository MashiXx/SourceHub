// Near-limit inputs (the backend refuses diffs over 2 MB): the UI-thread part of opening a diff
// must stay bounded, whatever the content. Timings are the synchronous time of the main-thread
// entry points (diffAsync's call, cachedOverride's fallback); the precise diff runs in the worker.
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { boundedSyncDiff, coarseDiff, computeDiff, countLines, isTrivialDiff, UI_SYNC_BUDGET_MS } from './line-diff'
import { cachedOverride, diffAsync, WORKER_BUDGET_MS } from './line-diff-async'

const MB2 = 2 * 1024 * 1024 - 1024

/** ~2 MB of nearly identical lines; every 97th line differs between the two sides. */
function repetitive(changed: boolean): string {
  const out: string[] = []
  let size = 0
  for (let i = 0; size < MB2 / 2; i++) {
    const l = changed && i % 97 === 0 ? `  value = compute(${i}) // edited\n` : '  value = compute(x) + 1;\n'
    out.push(l)
    size += l.length
  }
  return out.join('')
}

/** ~1 MB per side where no line is shared between the sides. */
function different(side: 'a' | 'b'): string {
  const out: string[] = []
  let size = 0
  for (let i = 0; size < MB2 / 2; i++) {
    const l = `${side}${i.toString(36)} ${(i * 2654435761 % 1e9).toString(16)} lorem ipsum dolor\n`
    out.push(l)
    size += l.length
  }
  return out.join('')
}

function applyFlat(a: string, b: string, flat: number[]): string {
  let out = ''
  let pos = 0
  for (let i = 0; i < flat.length; i += 4) {
    out += a.slice(pos, flat[i]) + b.slice(flat[i + 2], flat[i + 3])
    pos = flat[i + 1]
  }
  return out + a.slice(pos)
}

function time<T>(f: () => T): [T, number] {
  // Best of 3 (the first run includes JIT warm-up).
  let best = Infinity
  let r!: T
  for (let i = 0; i < 3; i++) {
    const t0 = performance.now()
    r = f()
    best = Math.min(best, performance.now() - t0)
  }
  return [r, best]
}

/** Stand-in Worker: records requests, never answers (the test only measures the UI thread). */
class FakeWorker {
  static posted = 0
  onmessage: ((e: MessageEvent) => void) | null = null
  onerror: (() => void) | null = null
  postMessage() {
    FakeWorker.posted++
  }
  terminate() {}
}

const cases: [string, string, string][] = [
  ['2 MB repetitive', repetitive(false), repetitive(true)],
  ['2 MB wholly different', different('a'), different('b')],
]

describe('near-limit diffs: bounded UI-thread work', () => {
  const g = globalThis as any
  let saved: unknown
  beforeAll(() => {
    saved = g.Worker
    g.Worker = FakeWorker
  })
  afterAll(() => {
    g.Worker = saved
  })

  for (const [name, a, b] of cases) {
    it(`${name}: diffAsync hands off to the worker in well under 50 ms`, () => {
      expect(a.length + b.length).toBeGreaterThan(MB2 * 0.95)
      const before = FakeWorker.posted
      const [jobs, ms] = time(() => diffAsync(a, b))
      jobs.cancel()
      expect(FakeWorker.posted).toBeGreaterThan(before)
      console.log(`[bench] ${name}: diffAsync sync part ${ms.toFixed(2)} ms`)
      expect(ms).toBeLessThan(50)
    })

    it(`${name}: cachedOverride's fallback stays within the UI budget and is correct`, () => {
      const r = coarseDiff(a, b)
      const override = cachedOverride('other', 'text', r)
      const [changes, ms] = time(() => override(a, b))
      console.log(`[bench] ${name}: cachedOverride fallback ${ms.toFixed(2)} ms`)
      expect(ms).toBeLessThan(UI_SYNC_BUDGET_MS)
      const flat = changes.flatMap((c) => [c.fromA, c.toA, c.fromB, c.toB])
      expect(applyFlat(a, b, flat)).toBe(b)
    })

    it(`${name}: the worker's computeDiff ends within its budget`, () => {
      const t0 = performance.now()
      const r = computeDiff(a, b, { deadline: performance.now() + WORKER_BUDGET_MS })
      const ms = performance.now() - t0
      console.log(`[bench] ${name}: worker computeDiff ${ms.toFixed(0)} ms, coarse=${r.coarse}, +${r.added} -${r.deleted}`)
      expect(ms).toBeLessThan(WORKER_BUDGET_MS + 500)
      expect(applyFlat(a, b, r.changes)).toBe(b)
    })

    it(`${name}: boundedSyncDiff (worker unavailable / killed) is coarse, linear and correct`, () => {
      const [r, ms] = time(() => boundedSyncDiff(a, b))
      console.log(`[bench] ${name}: boundedSyncDiff ${ms.toFixed(2)} ms`)
      expect(ms).toBeLessThan(UI_SYNC_BUDGET_MS)
      expect(r.coarse).toBe(true)
      expect(applyFlat(a, b, r.changes)).toBe(b)
    })
  }
})

describe('isTrivialDiff', () => {
  it('accepts only small inputs', () => {
    expect(isTrivialDiff('a\n'.repeat(100), 'b\n'.repeat(100))).toBe(true)
    expect(isTrivialDiff('a\n'.repeat(150), 'b\n'.repeat(60))).toBe(false)
    expect(isTrivialDiff('x'.repeat(15_000), 'y'.repeat(6_000))).toBe(false)
  })
})

describe('line counts', () => {
  it('countLines counts a trailing line without newline', () => {
    expect(countLines('a\nb\nc', 0, 5)).toBe(3)
    expect(countLines('a\nb\n', 0, 4)).toBe(2)
    expect(countLines('a\nb\n', 2, 2)).toBe(0)
  })
  it('computeDiff and coarseDiff report added / deleted lines', () => {
    const a = 'head\nx1\nx2\nx3\ntail\n'
    const b = 'head\ny1\ny2\ntail\nnew\n'
    const r = computeDiff(a, b, { deadline: performance.now() + 1000 })
    expect([r.added, r.deleted]).toEqual([3, 3])
    const c = coarseDiff(a, b)
    expect(c.coarse).toBe(true)
    expect(applyFlat(a, b, c.changes)).toBe(b)
    expect([c.added, c.deleted]).toEqual([4, 4]) // y1 y2 tail new / x1 x2 x3 tail
  })
  it('coarseDiff keeps line boundaries on both sides', () => {
    for (const [a, b] of [
      ['x\ny', 'x\nzy'],
      ['x\nA\ny\n', 'x\nB\ny\n'],
      ['ab', 'abc'],
      ['ab\n', 'ab\ncd\n'],
      ['', 'q'],
      ['q', ''],
    ]) {
      const r = coarseDiff(a, b)
      expect(applyFlat(a, b, r.changes)).toBe(b)
      const [fa, ta, fb, tb] = r.changes
      const lineStart = (s: string, i: number) => i === 0 || s[i - 1] === '\n'
      expect(lineStart(a, fa) && lineStart(b, fb)).toBe(true)
      expect(ta === a.length || lineStart(a, ta)).toBe(true)
      expect(tb === b.length || lineStart(b, tb)).toBe(true)
    }
  })
})
