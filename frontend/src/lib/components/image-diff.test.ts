import { describe, expect, it } from 'vitest'
import { availableCompares, dataUrlBytes, effectiveCompare, formatBytes } from './image-diff'

describe('dataUrlBytes', () => {
  it('decodes the payload length, accounting for padding', () => {
    expect(dataUrlBytes('data:image/png;base64,aGk=')).toBe(2) // "hi"
    expect(dataUrlBytes('data:image/png;base64,aGkh')).toBe(3) // "hi!"
    expect(dataUrlBytes('data:image/png;base64,YQ==')).toBe(1) // "a"
  })
  it('is 0 for anything that is not a base64 data URL', () => {
    expect(dataUrlBytes('')).toBe(0)
    expect(dataUrlBytes('data:text/plain,hello')).toBe(0)
  })
})

describe('formatBytes', () => {
  it('scales units', () => {
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(3 * 1024 * 1024)).toBe('3.0 MB')
  })
})

describe('compare modes', () => {
  it('needs both sides for swipe / onion skin', () => {
    expect(availableCompares(true, true)).toEqual(['side', 'swipe', 'onion'])
    expect(availableCompares(false, true)).toEqual(['side'])
    expect(effectiveCompare('swipe', true, false)).toBe('side')
    expect(effectiveCompare('onion', true, true)).toBe('onion')
  })
})
