import { describe, expect, it } from 'vitest'
import { renderedIndices, visibleRange } from './virtual'

describe('visibleRange', () => {
  it('top', () => expect(visibleRange(0, 280, 28, 1000)).toEqual({ start: 0, end: 18 }))
  it('middle', () => expect(visibleRange(2800, 280, 28, 1000)).toEqual({ start: 92, end: 118 }))
  it('clamps end', () => expect(visibleRange(28 * 995, 280, 28, 1000).end).toBe(1000))
  it('empty', () => expect(visibleRange(0, 280, 28, 0)).toEqual({ start: 0, end: 0 }))
})

describe('renderedIndices', () => {
  const r = { start: 10, end: 14 }
  it('visible range only when the active row is inside it or none', () => {
    expect(renderedIndices(r, 12, 100)).toEqual([10, 11, 12, 13])
    expect(renderedIndices(r, -1, 100)).toEqual([10, 11, 12, 13])
  })
  it('keeps an active row scrolled out above or below mounted', () => {
    expect(renderedIndices(r, 2, 100)).toEqual([2, 10, 11, 12, 13])
    expect(renderedIndices(r, 50, 100)).toEqual([10, 11, 12, 13, 50])
  })
  it('ignores an out-of-bounds pin', () => {
    expect(renderedIndices(r, 100, 100)).toEqual([10, 11, 12, 13])
  })
})
