import { describe, expect, it } from 'vitest'
import { applySelection, changeIndex, changeLines, hunkIds, hunks, lineSelectable, rangeIds, type Hunk } from './line-select'
import { computeDiff } from './line-diff'
import { normalizeEol } from './line-diff-async'

const all = (o: string, n: string) => new Set(changeLines(hunks(o, n)!).map((_, i) => i))

describe('hunks', () => {
  it('splits separated changes into hunks', () => {
    const o = 'a\nb\nc\nd\ne\n'
    const n = 'a\nB\nc\nd\nE\nf\n'
    expect(hunks(o, n)).toEqual<Hunk[]>([
      { oldStart: 1, oldEnd: 2, newStart: 1, newEnd: 2 },
      { oldStart: 4, oldEnd: 5, newStart: 4, newEnd: 6 },
    ])
  })
  it('matches the line regions the diff view shows (EOL-normalized)', () => {
    const o = 'x\r\ny\r\nz\r\n'
    const n = 'x\r\nY\r\nz\r\nw'
    const view = computeDiff(normalizeEol(o), normalizeEol(n))
    expect(view.added).toBe(2)
    expect(view.deleted).toBe(1)
    expect(hunks(o, n)).toEqual<Hunk[]>([
      { oldStart: 1, oldEnd: 2, newStart: 1, newEnd: 2 },
      { oldStart: 3, oldEnd: 3, newStart: 3, newEnd: 4 },
    ])
  })
  it('gives up (null) beyond the budget', () => {
    expect(hunks('a\nb\n', 'c\nd\n', { maxD: 1 })).toBeNull()
    expect(hunks('a\n', 'b\n', { deadline: 0, now: () => 1 })).toBeNull()
    expect(hunks('a\n', 'a\n', { maxD: 0 })).toEqual([])
  })
  it('numbers change lines hunk by hunk, deletions before additions', () => {
    const hs = hunks('a\nb\nc\n', 'a\nB\nC\nc\n')!
    expect(changeLines(hs)).toEqual([
      { hunk: 0, side: 'old', line: 1 },
      { hunk: 0, side: 'new', line: 1 },
      { hunk: 0, side: 'new', line: 2 },
    ])
    expect(changeIndex(hs, 'old', 1)).toBe(0)
    expect(changeIndex(hs, 'new', 2)).toBe(2)
    expect(changeIndex(hs, 'new', 0)).toBe(-1)
    expect(changeIndex(hs, 'old', 2)).toBe(-1)
    expect(hunkIds(hs, 0)).toEqual([0, 1, 2])
  })
  it('gives ranges in visual order, filtered by side', () => {
    const hs = hunks('a\nb\nc\nd\n', 'A\nb\nC\nd\n')!
    // ids: 0 old a, 1 new A, 2 old c, 3 new C
    expect(rangeIds(hs, 0, 3, 'unified')).toEqual([0, 1, 2, 3])
    expect(rangeIds(hs, 3, 1, 'new')).toEqual([1, 3])
    expect(rangeIds(hs, 0, 2, 'old')).toEqual([0, 2])
  })
})

describe('applySelection', () => {
  const o = 'one\ntwo\nthree\nfour\nfive\n'
  const n = 'ONE\ntwo\nthree\nfour\nFIVE\nsix\n'

  it('stages one hunk of two', () => {
    const hs = hunks(o, n)!
    const sel = new Set(hunkIds(hs, 1))
    expect(applySelection(o, n, sel, 'stage')).toBe('one\ntwo\nthree\nfour\nFIVE\nsix\n')
  })
  it('stages a single added line', () => {
    const hs = hunks(o, n)!
    const six = changeIndex(hs, 'new', 5)
    expect(applySelection(o, n, new Set([six]), 'stage')).toBe('one\ntwo\nthree\nfour\nfive\nsix\n')
  })
  it('stages a single deleted line', () => {
    const hs = hunks(o, n)!
    const one = changeIndex(hs, 'old', 0)
    expect(applySelection(o, n, new Set([one]), 'stage')).toBe('two\nthree\nfour\nfive\n')
  })
  it('stages nothing / everything', () => {
    expect(applySelection(o, n, new Set(), 'stage')).toBe(o)
    expect(applySelection(o, n, all(o, n), 'stage')).toBe(n)
  })
  it('unstage reverses the selected staged lines', () => {
    // old = HEAD, new = index
    const hs = hunks(o, n)!
    const six = changeIndex(hs, 'new', 5)
    expect(applySelection(o, n, new Set([six]), 'unstage')).toBe('ONE\ntwo\nthree\nfour\nFIVE\n')
    expect(applySelection(o, n, new Set(hunkIds(hs, 0)), 'unstage')).toBe('one\ntwo\nthree\nfour\nFIVE\nsix\n')
    expect(applySelection(o, n, all(o, n), 'unstage')).toBe(o)
    expect(applySelection(o, n, new Set(), 'unstage')).toBe(n)
  })
  it('unstage of a deleted line puts it back', () => {
    const hs = hunks(o, n)!
    const five = changeIndex(hs, 'old', 4)
    expect(applySelection(o, n, new Set([five]), 'unstage')).toBe('ONE\ntwo\nthree\nfour\nfive\nFIVE\nsix\n')
  })
  it('discard reverts the selected working lines', () => {
    // old = index, new = working file
    const hs = hunks(o, n)!
    expect(applySelection(o, n, new Set(hunkIds(hs, 0)), 'discard')).toBe('one\ntwo\nthree\nfour\nFIVE\nsix\n')
    const six = changeIndex(hs, 'new', 5)
    expect(applySelection(o, n, new Set([six]), 'discard')).toBe('ONE\ntwo\nthree\nfour\nFIVE\n')
  })
  it('stage and unstage of the same selection are inverse', () => {
    const hs = hunks(o, n)!
    const sel = new Set([changeIndex(hs, 'old', 4), changeIndex(hs, 'new', 5)])
    const staged = applySelection(o, n, sel, 'stage')
    const back = new Set(changeLines(hunks(o, staged)!).map((_, i) => i))
    expect(applySelection(o, staged, back, 'unstage')).toBe(o)
  })

  describe('no trailing newline', () => {
    it('stages a line appended after a last line without newline', () => {
      const a = 'x\ny'
      const b = 'x\ny\nz'
      const hs = hunks(a, b)!
      // "y" became "y\n": the last line shows as changed, plus the new "z".
      const z = changeIndex(hs, 'new', 2)
      expect(applySelection(a, b, new Set([z]), 'stage')).toBe('x\ny\nz')
      expect(applySelection(a, b, all(a, b), 'stage')).toBe(b)
    })
    it('stages removing the final newline', () => {
      const a = 'x\ny\n'
      const b = 'x\ny'
      expect(applySelection(a, b, all(a, b), 'stage')).toBe(b)
      expect(applySelection(a, b, new Set(), 'stage')).toBe(a)
    })
    it('discards a line added after a last line without newline', () => {
      const a = 'x\ny'
      const b = 'x\ny\nz\n'
      const hs = hunks(a, b)!
      const z = changeIndex(hs, 'new', 2)
      expect(applySelection(a, b, new Set([z]), 'discard')).toBe('x\ny\n')
      expect(applySelection(a, b, all(a, b), 'discard')).toBe(a)
    })
    it('handles empty sides (new and deleted files)', () => {
      expect(applySelection('', 'a\nb\n', new Set([0]), 'stage')).toBe('a\n')
      expect(applySelection('a\nb\n', '', new Set([1]), 'stage')).toBe('a\n')
      expect(applySelection('a\nb\n', '', new Set([1]), 'discard')).toBe('b\n')
    })
  })

  describe('CRLF', () => {
    it('keeps CRLF line endings of both sides', () => {
      const a = 'one\r\ntwo\r\n'
      const b = 'one\r\nTWO\r\nthree\r\n'
      const hs = hunks(a, b)!
      const three = changeIndex(hs, 'new', 2)
      expect(applySelection(a, b, new Set([three]), 'stage')).toBe('one\r\ntwo\r\nthree\r\n')
      expect(applySelection(a, b, new Set([three]), 'discard')).toBe('one\r\nTWO\r\n')
    })
    it('terminates a joined last line with the file’s CRLF', () => {
      const a = 'x\r\ny'
      const b = 'x\r\ny\r\nz'
      const hs = hunks(a, b)!
      const z = changeIndex(hs, 'new', 2)
      expect(applySelection(a, b, new Set([z]), 'stage')).toBe('x\r\ny\r\nz')
    })
    it('keeps unchanged lines from the side being rewritten', () => {
      // An EOL-only difference is invisible in the view and never applied.
      const a = 'x\r\ny\r\n'
      const b = 'x\ny\nz\n'
      const hs = hunks(a, b)!
      expect(hs).toEqual([{ oldStart: 2, oldEnd: 2, newStart: 2, newEnd: 3 }])
      expect(applySelection(a, b, new Set([0]), 'stage')).toBe('x\r\ny\r\nz\n')
      expect(applySelection(a, b, new Set([0]), 'discard')).toBe('x\ny\n')
    })
  })
})

describe('lineSelectable', () => {
  it('refuses text with a lone CR (the view would split lines differently)', () => {
    expect(lineSelectable('a\r\nb\n')).toBe(true)
    expect(lineSelectable('a\rb\n')).toBe(false)
    expect(lineSelectable('a\r')).toBe(false)
  })
})

describe('applySelection invariants (seeded random)', () => {
  let seed = 42
  const rnd = (n: number) => {
    seed = (seed * 1103515245 + 12345) & 0x7fffffff
    return seed % n
  }
  const text = (crlf: boolean) => {
    const n = rnd(8)
    const lines = Array.from({ length: n }, () => 'abcde'[rnd(5)])
    let s = lines.join(crlf ? '\r\n' : '\n')
    if (n && rnd(2)) s += crlf ? '\r\n' : '\n'
    return s
  }
  it('all / none / complement hold for many inputs', () => {
    for (let k = 0; k < 400; k++) {
      const crlf = k % 3 === 0
      const o = text(crlf)
      const n = text(crlf)
      const hs = hunks(o, n)!
      const ids = changeLines(hs).map((_, i) => i)
      const everything = new Set(ids)
      expect(applySelection(o, n, everything, 'stage')).toBe(n)
      expect(applySelection(o, n, new Set(), 'stage')).toBe(o)
      expect(applySelection(o, n, everything, 'discard')).toBe(o)
      expect(applySelection(o, n, new Set(), 'unstage')).toBe(n)
      const s = new Set(ids.filter(() => rnd(2) === 0))
      const rest = new Set(ids.filter((i) => !s.has(i)))
      expect(applySelection(o, n, s, 'stage')).toBe(applySelection(o, n, rest, 'unstage'))
    }
  })
})
