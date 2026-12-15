import { describe, expect, it } from 'vitest'
import { PendingEvents } from './pending-events'

describe('PendingEvents', () => {
  it('replays an event that arrived before registration exactly once', () => {
    const p = new PendingEvents<string>()
    p.put('r', 'watch failed')
    expect(p.take('r')).toBe('watch failed')
    expect(p.take('r')).toBeUndefined()
  })

  it('keeps the latest value per repo and isolates repos', () => {
    const p = new PendingEvents<string>()
    p.put('a', '1')
    p.put('a', '2')
    p.put('b', 'x')
    expect(p.take('a')).toBe('2')
    expect(p.take('b')).toBe('x')
  })

  it('expires old entries and supports drop', () => {
    let t = 0
    const p = new PendingEvents<string>({ now: () => t, ttlMs: 100 })
    p.put('a', 'old')
    p.put('b', 'b')
    t = 150
    expect(p.take('a')).toBeUndefined()
    p.put('c', 'c')
    p.drop('c')
    expect(p.size).toBe(0)
  })
})
