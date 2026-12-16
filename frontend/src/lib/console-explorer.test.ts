import { describe, expect, it } from 'vitest'
import { resolveConsolePath } from './console-explorer'

const tree = ['Makefile', 'src', 'src/util.c', 'src/util.h', 'lib/util.h', 'docs/README.txt', 'a/b/x/y.ts', 'thư mục/tệp mới.txt']
const resolve = (raw: string, root = 'D:/work/repo') => resolveConsolePath(raw, root, (p) => tree.includes(p), () => tree)

describe('resolveConsolePath', () => {
  it('takes repo-relative paths as they are', () => {
    expect(resolve('src/util.c')).toBe('src/util.c')
    expect(resolve('Makefile')).toBe('Makefile')
    expect(resolve('thư mục/tệp mới.txt')).toBe('thư mục/tệp mới.txt')
  })

  it('normalises separators and a leading ./', () => {
    expect(resolve('src\\util.c')).toBe('src/util.c')
    expect(resolve('./src/util.c')).toBe('src/util.c')
    expect(resolve('.\\docs\\README.txt')).toBe('docs/README.txt')
  })

  it('strips the repo root from absolute paths (case-insensitive on Windows)', () => {
    expect(resolve('D:\\work\\repo\\src\\util.c')).toBe('src/util.c')
    expect(resolve('d:/WORK/repo/docs/README.txt')).toBe('docs/README.txt')
    expect(resolve('/home/me/repo/src/util.c', '/home/me/repo')).toBe('src/util.c')
    expect(resolve('D:/work/repo2/src/util.c')).toBeNull()
    expect(resolve('D:/elsewhere/src/util.c')).toBeNull()
  })

  it('matches paths relative to an update target by a unique suffix', () => {
    expect(resolve('util.c')).toBe('src/util.c')
    expect(resolve('README.txt')).toBe('docs/README.txt')
    expect(resolve('util.h')).toBeNull() // src/util.h and lib/util.h
  })

  it('matches truncated diffstat paths by a unique suffix', () => {
    expect(resolve('.../x/y.ts')).toBe('a/b/x/y.ts')
    expect(resolve('...src/util.c')).toBe('src/util.c')
    expect(resolve('.../util.h')).toBeNull()
  })

  it('rejects unknown and empty paths', () => {
    expect(resolve('nowhere/ghost.c')).toBeNull()
    expect(resolve('il.c')).toBeNull() // a suffix must start at a folder boundary
    expect(resolve('')).toBeNull()
    expect(resolve('./')).toBeNull()
    expect(resolve('D:/work/repo')).toBeNull()
  })
})
