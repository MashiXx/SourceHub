import { describe, expect, it } from 'vitest'
import { allLabelKeys, checkoutFolderName, checkoutTarget, hasPullModes, repoCaps, repoKind, resolvablePaths, vcsLabels } from './vcs-ui'
import { messages } from './i18n/messages'
import { menuMessages } from './i18n/menu-messages'

const git = { kind: 'git', capabilities: { staging: true, stash: true, rebase: true, virtualStaging: false, amend: true, push: true, fetch: true, branches: true, cleanup: false, resolve: false } }
const svn = { kind: 'svn', capabilities: { staging: true, stash: false, rebase: false, virtualStaging: true, amend: false, push: false, fetch: true, branches: true, cleanup: true, resolve: true } }

describe('repoCaps', () => {
  it('uses the backend flags', () => {
    expect(repoCaps(svn).push).toBe(false)
    expect(repoCaps(svn).cleanup).toBe(true)
    expect(repoCaps(git).amend).toBe(true)
  })
  it('fills missing flags from the kind defaults', () => {
    expect(repoCaps({ kind: 'git', capabilities: { staging: true } as any })).toMatchObject({ push: true, amend: true, cleanup: false })
    expect(repoCaps({ kind: 'svn' })).toMatchObject({ push: false, amend: false, resolve: true, virtualStaging: true })
    expect(repoCaps(undefined).push).toBe(true)
  })
  it('kind defaults to git', () => {
    expect(repoKind({})).toBe('git')
    expect(repoKind(svn)).toBe('svn')
  })
})

describe('vcsLabels', () => {
  it('git keeps fetch/pull and stage wording', () => {
    const l = vcsLabels(git)
    expect(l.pull).toBe('ops.pull')
    expect(l.stagedHeader).toBe('changes.staged')
    expect(l.cmdFetch).toBe('cmd.repo.fetch')
  })
  it('svn uses update / check for updates and "will commit" wording', () => {
    const l = vcsLabels(svn)
    expect(l.pull).toBe('ops.svn.update')
    expect(l.fetch).toBe('ops.svn.checkUpdates')
    expect(l.stagedHeader).toBe('changes.svn.staged')
    expect(l.stage).toBe('changes.svn.stage')
    expect(l.running.pull).toBe('ops.svn.running.pull')
  })
  it('virtual staging alone switches only the staging wording', () => {
    const l = vcsLabels({ kind: 'git', capabilities: { ...git.capabilities, virtualStaging: true } })
    expect(l.stagedHeader).toBe('changes.svn.staged')
    expect(l.pull).toBe('ops.pull')
  })
  it('every label key is translated in both languages', () => {
    for (const k of allLabelKeys()) {
      const vi = messages.vi[k] ?? menuMessages.vi[k]
      const en = messages.en[k] ?? menuMessages.en[k]
      expect(vi, k).toBeTruthy()
      expect(en, k).toBeTruthy()
    }
  })
  it('svn English labels', () => {
    expect(messages.en['changes.svn.staged']).toBe('Will commit')
    expect(messages.en['changes.svn.unstaged']).toBe('Changes')
    expect(messages.en['changes.svn.stage']).toBe('Mark for commit')
    expect(messages.en['changes.svn.unstage']).toBe('Unmark')
    expect(messages.en['ops.svn.update']).toBe('Update')
    expect(messages.en['ops.svn.checkUpdates']).toBe('Check for updates')
    expect(messages.vi['changes.svn.staged']).toBe('Sẽ commit')
    expect(messages.vi['changes.svn.unstaged']).toBe('Thay đổi')
  })
})

describe('pull modes and resolve', () => {
  it('only git offers merge/rebase', () => {
    expect(hasPullModes(git)).toBe(true)
    expect(hasPullModes(svn)).toBe(false)
  })
  it('resolvable paths are the conflicted files of a repo that can resolve', () => {
    const files = [
      { path: 'a', kind: 'conflicted' },
      { path: 'b', kind: 'modified' },
      { path: 'c', kind: 'conflicted' },
    ]
    expect(resolvablePaths(svn, files)).toEqual(['a', 'c'])
    expect(resolvablePaths(git, files)).toEqual([])
  })
})

describe('checkout target', () => {
  it('derives a folder name from the URL', () => {
    expect(checkoutFolderName('https://svn.example.com/repos/project/trunk')).toBe('project')
    expect(checkoutFolderName('https://svn.example.com/repos/project/trunk/')).toBe('project')
    expect(checkoutFolderName('svn://host/proj/branches/rel-2')).toBe('rel-2')
    expect(checkoutFolderName('https://host/my%20lib')).toBe('my lib')
    expect(checkoutFolderName('https://host/')).toBe('')
    expect(checkoutFolderName('')).toBe('')
  })
  it('appends the name to the picked parent folder', () => {
    expect(checkoutTarget('D:\\work', 'https://h/r/project/trunk')).toBe('D:\\work\\project')
    expect(checkoutTarget('D:\\work\\', 'https://h/r/project')).toBe('D:\\work\\project')
    expect(checkoutTarget('D:\\work\\project', 'https://h/r/project/trunk')).toBe('D:\\work\\project')
    expect(checkoutTarget('D:\\work', '')).toBe('D:\\work')
    expect(checkoutTarget('/home/u', 'https://h/x')).toBe('/home/u/x')
  })
})
