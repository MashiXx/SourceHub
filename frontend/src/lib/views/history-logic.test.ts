import { describe, expect, it } from 'vitest'
import { appendPage, historyRows, mergeFirstPage } from './history-logic'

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
  it('resets when a commit of the old tail moved into the fresh page (reordering)', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e'), cs('d', 'a', 'b'), 3)
    expect(hashes(r.list)).toBe('d,a,b')
    expect(r.done).toBe(false)
  })
  it('resets after a rewrite that keeps the boundary commit (amend of the top commit)', () => {
    // old: a,b,c,d,e ; amend a → a' ; fresh page a',b,c — boundary c exists, but the old
    // prefix a,b,c does not match the fresh suffix b,c (length 3 needed, offset < 0).
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e'), cs("a'", 'b', 'c'), 3)
    expect(hashes(r.list)).toBe("a',b,c")
    expect(r.done).toBe(false)
  })
  it('resets after an interactive rebase that reorders commits above the boundary', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e', 'f'), cs('n', 'b', 'a', 'c'), 4)
    expect(hashes(r.list)).toBe('n,b,a,c')
    expect(r.done).toBe(false)
  })
  it('resets after a merge that interleaves side-branch commits (date order)', () => {
    // old main: a,b,c,d,e,f ; merge M of side branch s1,s2 → git log: M,a,s1,b,s2,c,...
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e', 'f'), cs('M', 'a', 's1', 'b'), 4)
    expect(hashes(r.list)).toBe('M,a,s1,b')
    expect(r.done).toBe(false)
  })
  it('keeps the tail for a fast-forward with several new commits on top', () => {
    const r = mergeFirstPage(cs('a', 'b', 'c', 'd', 'e'), cs('n3', 'n2', 'n1', 'a'), 4)
    expect(hashes(r.list)).toBe('n3,n2,n1,a,b,c,d,e')
    expect(r.done).toBeNull()
  })
  it('an empty old list starts paging from the fresh page', () => {
    const r = mergeFirstPage([], cs('a', 'b'), 2)
    expect(hashes(r.list)).toBe('a,b')
    expect(r.done).toBe(false)
  })
})

describe('appendPage', () => {
  it('skips already-listed commits', () => {
    expect(hashes(appendPage(cs('a', 'b'), cs('b', 'c')))).toBe('a,b,c')
  })
})

describe('historyRows', () => {
  const none = new Set<string>()
  const o = { dirty: 0, unpushed: none, behind: 0 }
  it('adds a worktree row only when dirty', () => {
    expect(historyRows(cs('a'), o).map((r) => r.kind)).toEqual(['commit'])
    const rows = historyRows(cs('a'), { ...o, dirty: 5 })
    expect(rows[0]).toEqual({ kind: 'worktree', count: 5 })
    expect(rows).toHaveLength(2)
  })
  it('shows the worktree row even without commits', () => {
    expect(historyRows(cs(), { ...o, dirty: 2 })).toEqual([{ kind: 'worktree', count: 2 }])
  })
  it('marks the commits whose hash is unpushed, wherever they are in the list', () => {
    const rows = historyRows(cs('a', 'b', 'c', 'd'), { ...o, unpushed: new Set(['b', 'd', 'zz']) })
    expect(rows.map((r) => r.kind === 'commit' && r.unpushed)).toEqual([false, true, false, true])
  })
  it('marks nothing without an unpushed set (detached HEAD, no upstream)', () => {
    expect(historyRows(cs('a', 'b'), o).some((r) => r.kind === 'commit' && r.unpushed)).toBe(false)
  })
})
