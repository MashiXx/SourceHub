import { describe, expect, it } from 'vitest'
import { DEFAULT_MS, MAX_MS, dialogT, dur, parseTime, popT, resolveDuration } from './motion'

describe('parseTime', () => {
  it('parses ms and s', () => {
    expect(parseTime('120ms')).toBe(120)
    expect(parseTime(' 0.2s ')).toBe(200)
    expect(parseTime('90 MS')).toBe(90)
  })
  it('rejects junk', () => {
    expect(parseTime('')).toBeNaN()
    expect(parseTime(undefined)).toBeNaN()
    expect(parseTime('fast')).toBeNaN()
  })
})

describe('resolveDuration', () => {
  it('is 0 under reduced motion', () => {
    expect(resolveDuration('base', '180ms', true)).toBe(0)
    expect(resolveDuration('slow', '', true)).toBe(0)
  })
  it('uses the token value', () => {
    expect(resolveDuration('fast', '100ms', false)).toBe(100)
  })
  it('falls back to defaults when the token is missing', () => {
    expect(resolveDuration('fast', '', false)).toBe(DEFAULT_MS.fast)
    expect(resolveDuration('slow', 'nope', false)).toBe(DEFAULT_MS.slow)
  })
  it('never exceeds the cap or goes negative', () => {
    expect(resolveDuration('slow', '2s', false)).toBe(MAX_MS)
    expect(resolveDuration('fast', '-5ms', false)).toBe(0)
  })
})

describe('transitions (no DOM)', () => {
  it('fall back to default durations outside the browser', () => {
    expect(dur('base')).toBe(DEFAULT_MS.base)
    const node = {} as Element
    expect(popT(node).duration).toBe(DEFAULT_MS.fast)
    expect(dialogT(node).duration).toBe(DEFAULT_MS.base)
  })
  it('end at identity', () => {
    const css = dialogT({} as Element).css!(1, 0)
    expect(css).toContain('opacity:1')
    expect(css).toContain('scale(1)')
  })
})
