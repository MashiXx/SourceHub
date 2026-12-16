import { describe, expect, it } from 'vitest'
import { activeFocus, fileViewMenu, fileViews, setFocus } from './file-views.svelte'
import { ui } from './state.svelte'

const repo = { id: 'r1', kind: 'git' } as any
const labels = { history: 'History', blame: 'Blame' }
const file = (kind = 'modified') => [{ path: 'a/b.go', oldPath: '', kind, staged: false }] as any

describe('fileViewMenu', () => {
  it('commit rows blame at the commit, working rows at the working copy', () => {
    ui.view['r1'] = 'changes'
    fileViewMenu(repo, file(), labels, { view: 'history', rev: 'abc123' }).find((i) => i.label === 'Blame')!.run()
    expect(fileViews.blame['r1']).toEqual({ path: 'a/b.go', rev: 'abc123' })
    expect(ui.view['r1']).toBe('blame')
    fileViewMenu(repo, file(), labels).find((i) => i.label === 'Blame')!.run()
    expect(fileViews.blame['r1']).toEqual({ path: 'a/b.go', rev: '' })
  })
  it('stash rows have no Blame but keep File history', () => {
    const labelsOf = fileViewMenu(repo, file(), labels, { view: 'stash', blame: false }).map((i) => i.label)
    expect(labelsOf).toEqual(['History'])
  })
  it('deleted rows have no Blame; several rows have no entries', () => {
    expect(fileViewMenu(repo, file('deleted'), labels).map((i) => i.label)).toEqual(['History'])
    expect(fileViewMenu(repo, [...file(), ...file()], labels)).toEqual([])
  })
})

describe('focus per view', () => {
  const f = (owner: string, path: string) => ({ owner, path, kind: 'modified', rev: '', blame: true })
  it('commands see the list of the view being shown, not the last writer', () => {
    setFocus('r2', 'changes', f('a', 'local.go'), 'a')
    setFocus('r2', 'history', f('b', 'commit.go'), 'b')
    ui.view['r2'] = 'changes'
    expect(activeFocus('r2')?.path).toBe('local.go')
    ui.view['r2'] = 'history'
    expect(activeFocus('r2')?.path).toBe('commit.go')
    ui.view['r2'] = 'blame'
    expect(activeFocus('r2')).toBeUndefined()
  })
  it('only the owner clears its entry', () => {
    setFocus('r3', 'history', f('a', 'x'), 'a')
    setFocus('r3', 'history', null, 'zzz')
    ui.view['r3'] = 'history'
    expect(activeFocus('r3')?.path).toBe('x')
    setFocus('r3', 'history', null, 'a')
    expect(activeFocus('r3')).toBeUndefined()
  })
})
