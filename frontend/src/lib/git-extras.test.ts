import { describe, expect, it } from 'vitest'
import { baseName, normPath } from './git-extras.svelte'
import { repoCaps } from './vcs-ui'

describe('git extras helpers', () => {
  it('normPath keeps case-distinct folders apart off Windows', () => {
    expect(normPath('/w/Repo/', 'linux')).not.toBe(normPath('/w/repo', 'linux'))
    expect(normPath('/w/Repo/', 'linux')).toBe('/w/Repo')
  })
  it('normPath compares folders case-insensitively with any slash', () => {
    expect(normPath('D:\\Work\\SourceHub-Hotfix\\')).toBe(normPath('d:/work/sourcehub-hotfix'))
  })
  it('baseName is the last folder', () => {
    expect(baseName('D:/work/wt one/')).toBe('wt one')
    expect(baseName('D:\\work\\x')).toBe('x')
  })
  it('capabilities: git has the extras, svn has none', () => {
    const g = repoCaps({ kind: 'git' })
    expect([g.submodules, g.worktrees, g.lfs, g.remotes]).toEqual([true, true, true, true])
    const s = repoCaps({ kind: 'svn' })
    expect([s.submodules, s.worktrees, s.lfs, s.remotes]).toEqual([false, false, false, false])
  })
})
