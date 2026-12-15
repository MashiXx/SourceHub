import { describe, expect, it } from 'vitest'
import { visibleRange } from './virtual'

describe('visibleRange', () => {
  it('top', () => expect(visibleRange(0, 280, 28, 1000)).toEqual({ start: 0, end: 18 }))
  it('middle', () => expect(visibleRange(2800, 280, 28, 1000)).toEqual({ start: 92, end: 118 }))
  it('clamps end', () => expect(visibleRange(28 * 995, 280, 28, 1000).end).toBe(1000))
  it('empty', () => expect(visibleRange(0, 280, 28, 0)).toEqual({ start: 0, end: 0 }))
})
