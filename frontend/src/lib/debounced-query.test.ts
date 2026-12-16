import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DebouncedQuery } from './debounced-query.svelte'

describe('DebouncedQuery', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('applies the last text 100 ms after typing stops', () => {
    const apply = vi.fn()
    const q = new DebouncedQuery(apply)
    q.input('a')
    vi.advanceTimersByTime(60)
    q.input('ab')
    vi.advanceTimersByTime(99)
    expect(apply).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(apply).toHaveBeenCalledExactlyOnceWith('ab')
  })

  it('does not let the stored value overwrite a pending edit', () => {
    let stored = 'old'
    const q = new DebouncedQuery((v) => (stored = v))
    q.sync(stored)
    expect(q.text).toBe('old')
    q.input('new text')
    q.sync('old') // the store has not caught up yet
    expect(q.text).toBe('new text')
    vi.advanceTimersByTime(100)
    expect(stored).toBe('new text')
    q.sync('') // changed elsewhere afterwards (explorerSelect cleared it)
    expect(q.text).toBe('')
  })
})
