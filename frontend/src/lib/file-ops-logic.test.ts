import { describe, expect, it } from 'vitest'
import { movePathProblem, normalizePath, revisionArg, revisionProblem } from './file-ops-logic'

describe('movePathProblem', () => {
  it('accepts a plain new path', () => {
    expect(movePathProblem('a.txt', 'sub/b.txt')).toBeNull()
    expect(movePathProblem('a.txt', ' ./sub\\b.txt ')).toBeNull()
    expect(movePathProblem('a.txt', '-r')).toBeNull() // leading dash is fine
  })
  it('refuses empty, same, absolute, outside and admin targets', () => {
    expect(movePathProblem('a.txt', '   ')).toBe('empty')
    expect(movePathProblem('a.txt', './')).toBe('empty')
    expect(movePathProblem('a.txt', 'a.txt')).toBe('same')
    expect(movePathProblem('d/a.txt', 'd\\a.txt')).toBe('same')
    expect(movePathProblem('a.txt', '/etc/x')).toBe('absolute')
    expect(movePathProblem('a.txt', 'C:\\x\\y')).toBe('absolute')
    expect(movePathProblem('a.txt', '../x')).toBe('outside')
    expect(movePathProblem('d/a.txt', '../../x')).toBe('outside')
    expect(movePathProblem('a.txt', 'x/.git/y')).toBe('admin')
    expect(movePathProblem('a.txt', '.SVN')).toBe('admin')
  })
  it('refuses moving a folder into itself', () => {
    expect(movePathProblem('d', 'd/e', true)).toBe('intoSelf')
    expect(movePathProblem('d', 'd2/e', true)).toBeNull()
    expect(movePathProblem('d', 'd/e', false)).toBeNull()
  })
})

describe('normalizePath', () => {
  it('cleans separators', () => {
    expect(normalizePath(' .\\a//b/ ')).toBe('a/b')
  })
})

describe('revision input', () => {
  it('validates numbers', () => {
    expect(revisionProblem('')).toBe('empty')
    expect(revisionProblem('12')).toBeNull()
    expect(revisionProblem(' r12 ')).toBeNull()
    expect(revisionProblem('HEAD')).toBe('invalid')
    expect(revisionProblem('-3')).toBe('invalid')
    expect(revisionProblem('1.5')).toBe('invalid')
  })
  it('maps to the backend argument', () => {
    expect(revisionArg(true, '12')).toBe('')
    expect(revisionArg(false, ' r12 ')).toBe('12')
  })
})
