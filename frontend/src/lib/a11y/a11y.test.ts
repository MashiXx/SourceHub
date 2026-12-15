import { describe, expect, it } from 'vitest'
import { nextTrapIndex } from './focus-trap'
import { menuKeyIndex, rovingFirst, rovingLast, rovingStep } from './roving'
import { clampSize, splitterKey } from './splitter'

describe('nextTrapIndex', () => {
  it('cycles forward and wraps from last to first', () => {
    expect(nextTrapIndex(3, 0, false)).toBe(1)
    expect(nextTrapIndex(3, 2, false)).toBe(0)
  })
  it('cycles backward and wraps from first to last', () => {
    expect(nextTrapIndex(3, 1, true)).toBe(0)
    expect(nextTrapIndex(3, 0, true)).toBe(2)
  })
  it('enters from the container', () => {
    expect(nextTrapIndex(3, -1, false)).toBe(0)
    expect(nextTrapIndex(3, -1, true)).toBe(2)
  })
  it('single element stays put; empty has no target', () => {
    expect(nextTrapIndex(1, 0, false)).toBe(0)
    expect(nextTrapIndex(1, 0, true)).toBe(0)
    expect(nextTrapIndex(0, -1, false)).toBe(-1)
  })
})

describe('roving', () => {
  const enabled = (i: number) => i !== 1 && i !== 3 // items 1 and 3 are separators/disabled
  it('steps over disabled items and wraps', () => {
    expect(rovingStep(5, 0, 1, enabled)).toBe(2)
    expect(rovingStep(5, 4, 1, enabled)).toBe(0)
    expect(rovingStep(5, 0, -1, enabled)).toBe(4)
    expect(rovingStep(5, 2, -1, enabled)).toBe(0)
  })
  it('from nothing goes to first/last', () => {
    expect(rovingStep(5, -1, 1, enabled)).toBe(0)
    expect(rovingStep(5, -1, -1, enabled)).toBe(4)
    expect(rovingFirst(4, (i) => i > 1)).toBe(2)
    expect(rovingLast(4, (i) => i < 2)).toBe(1)
  })
  it('returns -1 when nothing is enabled', () => {
    expect(rovingStep(3, 0, 1, () => false)).toBe(-1)
    expect(rovingStep(0, -1, 1)).toBe(-1)
  })
  it('maps menu keys', () => {
    expect(menuKeyIndex('ArrowDown', 3, 2)).toBe(0)
    expect(menuKeyIndex('ArrowUp', 3, 0)).toBe(2)
    expect(menuKeyIndex('Home', 3, 2)).toBe(0)
    expect(menuKeyIndex('End', 3, 0)).toBe(2)
    expect(menuKeyIndex('a', 3, 0)).toBeNull()
  })
})

describe('splitterKey', () => {
  it('arrows resize by 16px, Shift by 64px, along the right axis', () => {
    expect(splitterKey('ArrowRight', false, 'h', 300, 100, 800)).toBe(316)
    expect(splitterKey('ArrowLeft', true, 'h', 300, 100, 800)).toBe(236)
    expect(splitterKey('ArrowDown', false, 'v', 300, 100, 800)).toBe(316)
    expect(splitterKey('ArrowUp', true, 'v', 300, 100, 800)).toBe(236)
  })
  it('ignores cross-axis arrows and other keys', () => {
    expect(splitterKey('ArrowUp', false, 'h', 300, 100, 800)).toBeNull()
    expect(splitterKey('ArrowLeft', false, 'v', 300, 100, 800)).toBeNull()
    expect(splitterKey('Enter', false, 'h', 300, 100, 800)).toBeNull()
  })
  it('clamps and handles Home/End', () => {
    expect(splitterKey('ArrowLeft', true, 'h', 120, 100, 800)).toBe(100)
    expect(splitterKey('ArrowRight', true, 'h', 790, 100, 800)).toBe(800)
    expect(splitterKey('Home', false, 'h', 300, 100, 800)).toBe(100)
    expect(splitterKey('End', false, 'v', 300, 100, 800)).toBe(800)
  })
  it('min wins when the container is too small', () => {
    expect(clampSize(50, 100, 80)).toBe(100)
  })
})
