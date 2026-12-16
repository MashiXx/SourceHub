import { describe, expect, it } from 'vitest'
import { cloneFolderName, isValidCloneSource, isValidFolderName, joinPath } from './clone'

describe('cloneFolderName', () => {
  it('derives the folder from the source', () => {
    expect(cloneFolderName('https://github.com/a/b.git')).toBe('b')
    expect(cloneFolderName('https://github.com/a/b/')).toBe('b')
    expect(cloneFolderName('git@github.com:a/some-repo.git')).toBe('some-repo')
    expect(cloneFolderName('ssh://git@h:22/x/y.git/')).toBe('y')
    expect(cloneFolderName('C:\\work\\proj')).toBe('proj')
    expect(cloneFolderName('/tmp/x/')).toBe('x')
    expect(cloneFolderName('file:///tmp/q.git')).toBe('q')
    expect(cloneFolderName('https://h/x.git?ref=1')).toBe('x')
    expect(cloneFolderName('')).toBe('')
  })
})

describe('isValidCloneSource', () => {
  it('accepts the supported forms', () => {
    for (const u of ['https://github.com/a/b.git', 'http://h/x', 'ssh://git@h/x.git', 'git@github.com:a/b.git', 'file:///tmp/x', '/tmp/x', 'C:\\work\\x', '../x'])
      expect(isValidCloneSource(u), u).toBe(true)
  })
  it('rejects options, unknown schemes and helpers', () => {
    for (const u of ['', '  ', '-u', '--upload-pack=x', 'ftp://h/x', 'ext::sh -c x', 'two words'])
      expect(isValidCloneSource(u), u).toBe(false)
  })
})

describe('paths', () => {
  it('joins with the parent separator', () => {
    expect(joinPath('D:\\work\\', 'x')).toBe('D:\\work\\x')
    expect(joinPath('/home/u', 'x')).toBe('/home/u/x')
    expect(joinPath('/home/u', '')).toBe('/home/u')
  })
  it('validates folder names', () => {
    expect(isValidFolderName('my-repo')).toBe(true)
    for (const n of ['', '..', 'a/b', 'a:b', 'a?']) expect(isValidFolderName(n), n).toBe(false)
  })
})
