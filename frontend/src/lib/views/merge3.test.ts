import { describe, expect, it } from 'vitest'
import { conflictIndexes, eolOf, merge3, parseMarkers, render, renderRanges, sideMarks, splitLines, type Chunk } from './merge3'

const kinds = (cs: Chunk[]) => cs.map((c) => c.kind)

describe('splitLines', () => {
  it('keeps terminators and a last line without one', () => {
    expect(splitLines('a\nb\r\nc')).toEqual(['a\n', 'b\r\n', 'c'])
    expect(splitLines('')).toEqual([])
    expect(splitLines('a\n')).toEqual(['a\n'])
  })
})

describe('merge3', () => {
  it('auto-merges non-overlapping edits', () => {
    const base = 'a\nb\nc\nd\ne\n'
    const ours = 'A\nb\nc\nd\ne\n'
    const theirs = 'a\nb\nc\nd\nE\n'
    const cs = merge3(base, ours, theirs)
    expect(kinds(cs)).toEqual(['ours', 'same', 'theirs'])
    expect(conflictIndexes(cs)).toEqual([])
    expect(render(cs, {})).toBe('A\nb\nc\nd\nE\n')
  })

  it('takes the same edit made on both sides once', () => {
    const cs = merge3('a\nb\nc\n', 'a\nX\nc\n', 'a\nX\nc\n')
    expect(kinds(cs)).toEqual(['same', 'both-same', 'same'])
    expect(render(cs, {})).toBe('a\nX\nc\n')
  })

  it('reports a true conflict and renders each choice', () => {
    const cs = merge3('a\nb\nc\n', 'a\nO\nc\n', 'a\nT\nc\n')
    expect(kinds(cs)).toEqual(['same', 'conflict', 'same'])
    const [i] = conflictIndexes(cs)
    expect(cs[i]).toMatchObject({ base: 'b\n', ours: 'O\n', theirs: 'T\n' })
    expect(render(cs, { [i]: 'ours' })).toBe('a\nO\nc\n')
    expect(render(cs, { [i]: 'theirs' })).toBe('a\nT\nc\n')
    expect(render(cs, { [i]: 'ours-theirs' })).toBe('a\nO\nT\nc\n')
    expect(render(cs, { [i]: 'theirs-ours' })).toBe('a\nT\nO\nc\n')
    expect(render(cs, { [i]: 'base' })).toBe('a\nb\nc\n')
    expect(render(cs, {}, { ours: 'HEAD', theirs: 'feature' })).toBe('a\n<<<<<<< HEAD\nO\n=======\nT\n>>>>>>> feature\nc\n')
  })

  it('handles insertion at EOF (one side, and both sides differently)', () => {
    const one = merge3('a\n', 'a\nb\n', 'a\n')
    expect(conflictIndexes(one)).toEqual([])
    expect(render(one, {})).toBe('a\nb\n')
    const both = merge3('a\n', 'a\nO\n', 'a\nT\n')
    expect(kinds(both)).toEqual(['same', 'conflict'])
    expect(render(both, { 1: 'theirs-ours' })).toBe('a\nT\nO\n')
  })

  it('handles a last line without newline when combining both', () => {
    const cs = merge3('a\nb', 'a\nO', 'a\nT')
    const [i] = conflictIndexes(cs)
    expect(render(cs, { [i]: 'ours-theirs' })).toBe('a\nO\nT')
    expect(render(cs, {}, { ours: 'o', theirs: 't' })).toBe('a\n<<<<<<< o\nO\n=======\nT\n>>>>>>> t\n')
  })

  it('treats an empty base (add/add) as a conflict unless both added the same', () => {
    const cs = merge3('', 'x\ny\n', 'x\nz\n')
    expect(conflictIndexes(cs).length).toBe(1)
    // Whatever the grouping, taking theirs everywhere yields theirs.
    const all = Object.fromEntries(conflictIndexes(cs).map((i) => [i, 'theirs' as const]))
    expect(render(cs, all)).toBe('x\nz\n')
    const same = merge3('', 'x\n', 'x\n')
    expect(kinds(same)).toEqual(['both-same'])
    expect(render(same, {})).toBe('x\n')
  })

  it('one side deleting lines the other kept merges cleanly', () => {
    const cs = merge3('a\nb\nc\nd\n', 'a\nc\nd\n', 'a\nb\nc\nD\n')
    expect(conflictIndexes(cs)).toEqual([])
    expect(render(cs, {})).toBe('a\nc\nD\n')
  })

  it('adjacent edits on different sides conflict (like git)', () => {
    const cs = merge3('a\nb\nc\n', 'a\nB\nc\n', 'a\nb\nC\n')
    expect(conflictIndexes(cs).length).toBe(1)
  })

  it('uses CRLF markers for CRLF files', () => {
    const cs = merge3('a\r\nb\r\n', 'a\r\nO\r\n', 'a\r\nT\r\n')
    expect(eolOf('a\r\nb\r\n')).toBe('\r\n')
    expect(render(cs, {}, { ours: 'o', theirs: 't', eol: '\r\n' })).toBe('a\r\n<<<<<<< o\r\nO\r\n=======\r\nT\r\n>>>>>>> t\r\n')
  })

  it('renderRanges locates each conflict in the rendered text', () => {
    const cs = merge3('a\nb\nc\nd\n', 'a\nO\nc\nX\n', 'a\nT\nc\nY\n')
    const idx = conflictIndexes(cs)
    expect(idx.length).toBe(2)
    const r = renderRanges(cs, { [idx[1]]: 'ours' }, { ours: 'o', theirs: 't' })
    expect(r.text).toBe(render(cs, { [idx[1]]: 'ours' }, { ours: 'o', theirs: 't' }))
    expect(r.ranges.map((x) => x.chunk)).toEqual(idx)
    expect(r.text.slice(r.ranges[0].from, r.ranges[0].to)).toBe('<<<<<<< o\nO\n=======\nT\n>>>>>>> t\n')
    expect(r.text.slice(r.ranges[1].from, r.ranges[1].to)).toBe('X\n')
  })

  it('falls back to one whole-file conflict when the diff budget is exceeded', () => {
    const base = Array.from({ length: 50 }, (_, i) => `b${i}\n`).join('')
    const ours = Array.from({ length: 50 }, (_, i) => `o${i}\n`).join('')
    const theirs = Array.from({ length: 50 }, (_, i) => `t${i}\n`).join('')
    const cs = merge3(base, ours, theirs, { maxD: 3 })
    expect(cs).toEqual([{ kind: 'conflict', base, ours, theirs }])
  })
})

describe('sideMarks', () => {
  it('marks each side’s changed and conflicting text', () => {
    const cs = merge3('a\nb\nc\nd\n', 'A\nb\nO\nd\n', 'a\nb\nT\nd\n')
    expect(sideMarks(cs, 'ours')).toEqual([
      { from: 0, to: 2, conflict: false },
      { from: 4, to: 6, conflict: true },
    ])
    expect(sideMarks(cs, 'theirs')).toEqual([{ from: 4, to: 6, conflict: true }])
  })
})

describe('parseMarkers (result seeded from the working file)', () => {
  it('keeps edits made outside and resolutions made before (partly resolved externally)', () => {
    // Conflict 1 was resolved by hand elsewhere, a line outside conflicts was edited too;
    // only conflict 2 still has markers.
    const working = 'HEADER edited\nalpha MANUAL\nkeep\n<<<<<<< HEAD\nbeta OURS\n=======\nbeta THEIRS\n>>>>>>> feature\ntail\n'
    const cs = parseMarkers(working)!
    expect(cs).not.toBeNull()
    expect(conflictIndexes(cs).length).toBe(1)
    // Rendering without choices gives the working file back exactly.
    expect(render(cs, {})).toBe(working)
    const i = conflictIndexes(cs)[0]
    expect(cs[i]).toMatchObject({ ours: 'beta OURS\n', theirs: 'beta THEIRS\n' })
    expect(render(cs, { [i]: 'theirs' })).toBe('HEADER edited\nalpha MANUAL\nkeep\nbeta THEIRS\ntail\n')
    const r = renderRanges(cs, {})
    expect(working.slice(r.ranges[0].from, r.ranges[0].to)).toBe('<<<<<<< HEAD\nbeta OURS\n=======\nbeta THEIRS\n>>>>>>> feature\n')
  })

  it('reads diff3-style blocks (base section), SVN labels and CRLF', () => {
    const w = 'a\r\n<<<<<<< .mine\r\nO\r\n||||||| .r2\r\nb\r\n=======\r\nT\r\n>>>>>>> .r3\r\nc\r\n'
    const cs = parseMarkers(w)!
    const i = conflictIndexes(cs)[0]
    expect(cs[i]).toMatchObject({ base: 'b\r\n', ours: 'O\r\n', theirs: 'T\r\n' })
    expect(render(cs, {})).toBe(w)
    expect(render(cs, { [i]: 'ours-theirs' }, { eol: '\r\n' })).toBe('a\r\nO\r\nT\r\nc\r\n')
  })

  it('returns null without markers or with unbalanced ones', () => {
    expect(parseMarkers('a\nb\n')).toBeNull()
    expect(parseMarkers('a\n<<<<<<< x\nb\n=======\nc\n')).toBeNull()
    expect(parseMarkers('a\n=======\nb\n')).toBeNull()
  })
})
