import { describe, expect, it, vi } from 'vitest'
import { HistoryPager, forgetHistory, historyPager } from './history-store.svelte'

const cs = (...hs: string[]) => hs.map((hash) => ({ hash }))
const hashes = (l: { hash: string }[]) => l.map((c) => c.hash).join(',')

/** A fake log: `pages[skip]` answers a request at that offset (an Error rejects it). */
function fakeLog(answers: Record<number, ({ hash: string }[] | Error)[]>) {
  return vi.fn(async (skip: number) => {
    const a = answers[skip]?.shift()
    if (a === undefined) throw new Error(`unexpected request at ${skip}`)
    if (a instanceof Error) throw a
    return a
  })
}

describe('HistoryPager', () => {
  it('a failed refresh keeps the loaded rows and reports a stale error; retry recovers', async () => {
    const f = fakeLog({ 0: [cs('a', 'b'), new Error('network down'), cs('n', 'a')] })
    const p = new HistoryPager(f, 2)
    await p.reload()
    expect(hashes(p.commits)).toBe('a,b')
    p.selectedHash = 'b'
    await p.reload()
    expect(hashes(p.commits)).toBe('a,b')
    expect(p.error).toBe('network down')
    expect(p.selectedHash).toBe('b')
    await p.reload()
    expect(p.error).toBe('')
    expect(hashes(p.commits)).toBe('n,a,b')
  })

  it('a first-ever refresh failure leaves an empty, finished list with the error', async () => {
    const p = new HistoryPager(fakeLog({ 0: [new Error('boom')] }), 2)
    await p.reload()
    expect(p.commits).toEqual([])
    expect(p.error).toBe('boom')
    expect(p.done).toBe(true)
    expect(p.loaded).toBe(true)
  })

  it('a later-page failure pauses paging (not done) until retryMore', async () => {
    const f = fakeLog({ 0: [cs('a', 'b')], 2: [new Error('timeout'), cs('c')] })
    const p = new HistoryPager(f, 2)
    await p.reload()
    await p.loadMore()
    expect(p.moreError).toBe('timeout')
    expect(p.done).toBe(false)
    // Scrolling to the end again must not hammer the server.
    await p.loadMore()
    expect(f).toHaveBeenCalledTimes(2)
    await p.retryMore()
    expect(p.moreError).toBe('')
    expect(hashes(p.commits)).toBe('a,b,c')
    expect(p.done).toBe(true)
  })

  it('rewritten history resets paging so later pages are fetched again', async () => {
    const f = fakeLog({ 0: [cs('a', 'b'), cs('x', 'b')], 2: [cs('c', 'd'), cs('c2')] })
    const p = new HistoryPager(f, 2)
    await p.reload()
    await p.loadMore()
    expect(hashes(p.commits)).toBe('a,b,c,d')
    await p.reload() // a was amended into x: b is still there but the prefix differs
    expect(hashes(p.commits)).toBe('x,b')
    expect(p.done).toBe(false)
    await p.loadMore()
    expect(hashes(p.commits)).toBe('x,b,c2')
  })

  it('drops a page response that arrives after a newer refresh', async () => {
    let release!: (v: { hash: string }[]) => void
    const f = vi.fn((skip: number) =>
      skip === 0 ? Promise.resolve(cs('a', 'b')) : new Promise<{ hash: string }[]>((r) => (release = r)),
    )
    const p = new HistoryPager(f, 2)
    await p.reload()
    const more = p.loadMore()
    const re = p.reload()
    release(cs('stale'))
    await Promise.all([more, re])
    expect(hashes(p.commits)).toBe('a,b')
  })

  it('state survives a remount (same pager per repo) and is dropped on close', () => {
    const f = vi.fn()
    const a = historyPager('r1', f)
    a.selectedHash = 'x'
    expect(historyPager('r1', f)).toBe(a)
    forgetHistory('r1')
    expect(historyPager('r1', f)).not.toBe(a)
  })
})
