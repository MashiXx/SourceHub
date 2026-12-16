import { describe, expect, it } from 'vitest'
import { docPositions, regionsOf, replaceRegionSpec, resultState, unresolvedCount } from './merge-cm'
import { chunkText, conflictIndexes, eolOf, merge3, renderRanges } from './merge3'

function setup(base: string, ours: string, theirs: string) {
  const chunks = merge3(base, ours, theirs)
  const eol = eolOf(ours)
  const { text, ranges } = renderRanges(chunks, {}, { ours: 'o', theirs: 't', eol })
  const regions = ranges.map((r) => ({ ...r, initial: text.slice(r.from, r.to) }))
  return { chunks, eol, text, state: resultState(text, regions, 'result', null, eol) }
}

describe('docPositions', () => {
  it('counts CRLF as one position', () => {
    const p = docPositions('a\r\nb\r\nc', '\r\n')
    expect([0, 1, 3, 4, 6].map(p)).toEqual([0, 1, 2, 3, 4])
    expect(docPositions('a\nb', '\n')(2)).toBe(2)
  })
})

describe('result pane state', () => {
  it('keeps CRLF line endings byte for byte', () => {
    const { state, text } = setup('a\r\nb\r\nc\r\n', 'a\r\nO\r\nc\r\n', 'a\r\nT\r\nc\r\n')
    expect(state.sliceDoc()).toBe(text)
    expect(text).toContain('<<<<<<< o\r\n')
  })

  it('keeps a lone LF inside a CRLF file and a lone CR inside an LF file', () => {
    const crlf = setup('a\r\nb\nx\r\n', 'a\r\nb\nX\r\n', 'a\r\nb\nx\r\n')
    expect(crlf.state.sliceDoc()).toBe('a\r\nb\nX\r\n')
    const lf = setup('a\nb\rc\n', 'a\nb\rc\nd\n', 'a\nb\rc\n')
    expect(lf.state.sliceDoc()).toBe('a\nb\rc\nd\n')
  })

  it('tracks regions through edits and choices (CRLF)', () => {
    const { chunks, eol, state } = setup('a\r\nb\r\nc\r\nd\r\n', 'a\r\nO\r\nc\r\nX\r\n', 'a\r\nT\r\nc\r\nY\r\n')
    expect(unresolvedCount(state)).toBe(2)
    // The user types at the top: the regions move with the text.
    let s = state.update({ changes: { from: 0, insert: 'top\r\n' } }).state
    const idx = conflictIndexes(chunks)
    s = s.update(replaceRegionSpec(s, 1, chunkText(chunks[idx[1]], 'theirs', { eol }))).state
    expect(unresolvedCount(s)).toBe(1)
    s = s.update(replaceRegionSpec(s, 0, chunkText(chunks[idx[0]], 'ours-theirs', { eol }))).state
    expect(unresolvedCount(s)).toBe(0)
    expect(s.sliceDoc()).toBe('top\r\na\r\nO\r\nT\r\nc\r\nY\r\n')
    expect(regionsOf(s).length).toBe(2)
  })

  it('a region emptied by a choice is still tracked and can be replaced again', () => {
    const { chunks, state } = setup('a\nb\nc\n', 'a\nc\n', 'a\nB\nc\n')
    const i = conflictIndexes(chunks)[0]
    let s = state.update(replaceRegionSpec(state, 0, chunkText(chunks[i], 'ours'))).state
    expect(s.sliceDoc()).toBe('a\nc\n')
    s = s.update(replaceRegionSpec(s, 0, chunkText(chunks[i], 'theirs'))).state
    expect(s.sliceDoc()).toBe('a\nB\nc\n')
  })
})
