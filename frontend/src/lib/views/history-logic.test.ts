import { describe, expect, it } from 'vitest'
import { appendPage, mergeFirstPage } from './history-logic'

const cs = (...hs: string[]) => hs.map((hash) => ({ hash }))
const hashes = (l: { hash: string }[]) => l.map((c) => c.hash).join(',')

describe('mergeFirstPage', () => {
  it('short fresh page replaces everything and ends history', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd'), cs('n', 'a'), 3)
    expect(hashes(r.list)).toBe('n,a')
    expect(r.done).toBe(true)
  })
  it('keeps the loaded tail below the fresh page (new commit on top)', () => {
    const old = cs('a', 'b', 'c', 'd', 'e', 'f')
    const r = mergeFirstPage(old, cs('n', 'a', 'b'), 3)
    expect(hashes(r.list)).toBe('n,a,b,c,d,e,f')
    expect(r.done).toBeNull()
  })
  it('restarts from the fresh page when the history was rewritten', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd'), cs('x', 'y', 'z'), 3)
    expect(hashes(r.list)).toBe('x,y,z')
    expect(r.done).toBe(false)
  })
  it('fresh page ending at the old end keeps the old done state', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c'), cs('a', 'b', 'c'), 3)
    expect(hashes(r.list)).toBe('a,b,c')
    expect(r.done).toBeNull()
  })
  it('does not duplicate commits that moved into the fresh page', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e'), cs('d', 'a', 'b'), 3)
    expect(hashes(r.list)).toBe('d,a,b,c,e')
  })
})

describe('appendPage', () => {
  it('skips already-listed commits', () => {
    expect(hashes(appendPage(cs('a', 'b'), cs('b', 'c')))).toBe('a,b,c')
  })
})
