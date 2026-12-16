import { describe, expect, it } from 'vitest'
import { commitProblemPath, discardPaths, firstLineLength, nextSelection, pathSummary, rangeSelect, revalidateDiscard } from './changes-logic'
import type { FileChange } from '../api'

const fc = (path: string) => ({ path, oldPath: '', kind: 'modified', staged: false }) as FileChange
const files = ['a', 'b', 'c', 'd'].map(fc)

describe('nextSelection', () => {
  it('keeps current when still present', () => {
    expect(nextSelection(files, ['a'], 'c')).toBe('c')
  })
  it('picks the file now at the same index', () => {
    expect(nextSelection(files, ['b'], 'b')).toBe('c')
    expect(nextSelection(files, ['b', 'c'], 'b')).toBe('d')
  })
  it('picks the last when removed from the end', () => {
    expect(nextSelection(files, ['d'], 'd')).toBe('c')
    expect(nextSelection(files, ['c', 'd'], 'c')).toBe('b')
  })
  it('returns null when nothing remains or no selection', () => {
    expect(nextSelection(files, ['a', 'b', 'c', 'd'], 'a')).toBeNull()
    expect(nextSelection(files, ['a'], null)).toBeNull()
    expect(nextSelection([], [], 'x')).toBeNull()
  })
  it('returns null when current was not in the list', () => {
    expect(nextSelection(files, [], 'zz')).toBeNull()
  })
})

describe('rangeSelect', () => {
  const p = ['a', 'b', 'c', 'd', 'e']
  it('forward and backward ranges are inclusive', () => {
    expect(rangeSelect(p, 'b', 'd')).toEqual(['b', 'c', 'd'])
    expect(rangeSelect(p, 'd', 'b')).toEqual(['b', 'c', 'd'])
    expect(rangeSelect(p, 'c', 'c')).toEqual(['c'])
  })
  it('missing anchor selects only target', () => {
    expect(rangeSelect(p, 'zz', 'b')).toEqual(['b'])
  })
  it('missing target selects nothing', () => {
    expect(rangeSelect(p, 'a', 'zz')).toEqual([])
  })
})

describe('firstLineLength', () => {
  it('counts only the first line', () => {
    expect(firstLineLength('')).toBe(0)
    expect(firstLineLength('fix: bug')).toBe(8)
    expect(firstLineLength('subject\n\nbody text here')).toBe(7)
    expect(firstLineLength('abc\r\nbody')).toBe(3)
  })
  it('counts Unicode code points', () => {
    expect(firstLineLength('sửa lỗi')).toBe(7)
  })
})

describe('commitProblemPath', () => {
  const files = [{ path: 'src/a.c' }, { path: 'vendor/lib/' }, { path: 'big' }]
  it('finds the row named by an unsafe/too-large directory error', () => {
    expect(commitProblemPath('svn_commit_unsafe_dir', { path: 'vendor/lib' }, files)).toBe('vendor/lib/')
    expect(commitProblemPath('svn_commit_dir_too_large', { path: 'big/', limit: 5000 }, files)).toBe('big')
  })
  it('ignores other errors, missing params and unlisted paths', () => {
    expect(commitProblemPath('svn_auth_required', { path: 'big' }, files)).toBeNull()
    expect(commitProblemPath(undefined, {}, files)).toBeNull()
    expect(commitProblemPath('svn_commit_unsafe_dir', {}, files)).toBeNull()
    expect(commitProblemPath('svn_commit_unsafe_dir', { path: 'gone' }, files)).toBeNull()
  })
})

describe('discard revalidation', () => {
  const f = (path: string, kind: string, oldPath = '') => ({ path, oldPath, kind, staged: false }) as any
  it('keeps changes still listed with the same kind and rename source', () => {
    const sel = [f('a', 'modified'), f('b', 'untracked'), f('n', 'renamed', 'o'), f('gone', 'modified')]
    const fresh = [f('a', 'modified'), f('b', 'added'), f('n', 'renamed', 'other'), f('z', 'modified')]
    const v = revalidateDiscard(sel, fresh)
    expect(v.changes.map((c) => c.path)).toEqual(['a'])
    expect(v.gone).toEqual(['b', 'n', 'gone'])
  })
  it('pins each path and its rename source once', () => {
    expect(discardPaths([f('n', 'renamed', 'o'), f('a', 'modified'), f('a', 'modified')])).toEqual(['n', 'o', 'a'])
  })
  it('summarises long path lists', () => {
    expect(pathSummary(['a', 'b'])).toBe('a, b')
    expect(pathSummary(['a', 'b', 'c', 'd', 'e'])).toBe('a, b, c (+2)')
  })
})
