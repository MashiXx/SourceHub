import { describe, expect, it } from 'vitest'
import { localNameOf, refNameProblem, remoteOf } from './ref-names'

describe('refNameProblem', () => {
  it('accepts normal names', () => {
    for (const n of ['main', 'feature/app-shell', 'fix_123', 'v1.2.0', 'thư-mục']) expect(refNameProblem(n)).toBeNull()
  })
  it.each([
    ['', 'empty'],
    ['  ', 'empty'],
    ['-x', 'dash'],
    ['a b', 'space'],
    ['a~1', 'chars'],
    ['a:b', 'chars'],
    ['a[1]', 'chars'],
    ['bad..name', 'dots'],
    ['.hidden', 'dots'],
    ['a/.b', 'dots'],
    ['end.', 'dots'],
    ['/a', 'slash'],
    ['a/', 'slash'],
    ['a//b', 'slash'],
    ['x.lock', 'lock'],
    ['a.lock/b', 'lock'],
    ['@', 'at'],
    ['a@{1}', 'at'],
  ])('%j → %s', (n, p) => expect(refNameProblem(n)).toBe(p))
})

describe('remote-tracking names', () => {
  it('splits remote and local part', () => {
    expect(remoteOf('origin/feature/x')).toBe('origin')
    expect(localNameOf('origin/feature/x')).toBe('feature/x')
    expect(localNameOf('main')).toBe('main')
    expect(remoteOf('main')).toBe('')
  })
})
