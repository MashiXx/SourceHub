import { describe, expect, it } from 'vitest'
import { changelistNames, copySource, groupByChangelist, mergeRevProblem, mergeRevsArg, orderByChangelist, propNameProblem, refNameProblem, refUrl, urlProblem } from './svn-ops-logic'

describe('svn-ops-logic', () => {
  it('validates branch/tag names', () => {
    expect(refNameProblem('')).toBe('empty')
    expect(refNameProblem('  ')).toBe('empty')
    expect(refNameProblem('feat/x')).toBeNull()
    expect(refNameProblem('a//b')).toBe('segment')
    expect(refNameProblem('../x')).toBe('segment')
    expect(refNameProblem('a\\b')).toBe('chars')
    expect(refNameProblem('v1.0 rc')).toBeNull()
  })
  it('builds URLs', () => {
    expect(refUrl('file:///r/branches/', 'a b/c@d')).toBe('file:///r/branches/a%20b/c%40d')
    expect(copySource('file:///r/trunk', 'r12')).toBe('file:///r/trunk@12')
    expect(copySource('file:///r/trunk', ' ')).toBe('file:///r/trunk')
    // a literal "@" in the last segment needs an empty peg
    expect(copySource('file:///r/trunk/a@b', '')).toBe('file:///r/trunk/a@b@')
    expect(copySource('file:///r/trunk/a@b', '7')).toBe('file:///r/trunk/a@b@7')
  })
  it('checks merge revisions and builds the argument', () => {
    expect(mergeRevProblem('auto', '')).toBeNull()
    expect(mergeRevProblem('range', '100:120')).toBeNull()
    expect(mergeRevProblem('range', '100')).toBe('invalid')
    expect(mergeRevProblem('range', '')).toBe('empty')
    expect(mergeRevProblem('changes', '105, 107')).toBeNull()
    expect(mergeRevProblem('changes', '-105')).toBeNull()
    expect(mergeRevProblem('changes', '1;2')).toBe('invalid')
    expect(mergeRevsArg('range', ' r100:r120 ')).toBe('100:120')
    expect(mergeRevsArg('changes', '105, r107')).toBe('-c 105,107')
  })
  it('accepts URLs', () => {
    expect(urlProblem('')).toBe('empty')
    expect(urlProblem('^/branches/x')).toBeNull()
    expect(urlProblem('https://h/svn/trunk')).toBeNull()
    expect(urlProblem('-r')).toBe('invalid')
    expect(urlProblem('trunk')).toBe('invalid')
  })
  it('groups by changelist, ungrouped first', () => {
    const fs = [{ p: 'a', changelist: 'z' }, { p: 'b', changelist: '' }, { p: 'c', changelist: 'a' }, { p: 'd' }]
    expect(groupByChangelist(fs).map((g) => [g.name, g.files.map((f) => f.p)])).toEqual([['', ['b', 'd']], ['a', ['c']], ['z', ['a']]])
    expect(orderByChangelist(fs).map((f) => f.p)).toEqual(['b', 'd', 'c', 'a'])
    expect(changelistNames([fs])).toEqual(['a', 'z'])
  })
  it('validates property names', () => {
    expect(propNameProblem('svn:ignore')).toBeNull()
    expect(propNameProblem('-x')).toBe('invalid')
    expect(propNameProblem('a b')).toBe('invalid')
    expect(propNameProblem('')).toBe('empty')
  })
})
