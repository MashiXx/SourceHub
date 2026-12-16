import { describe, expect, it } from 'vitest'
import { applyPrefs, DEFAULT_WIDTHS, lastCommitCandidates, MIN_WIDTH, prefsJson, RepoExplorer } from './explorer.svelte'

describe('explorer preferences', () => {
  it('round-trips filters, sort, widths and the folder', () => {
    const a = new RepoExplorer(1)
    a.filter.states.ignored = true
    a.filter.groups = ['code', 'web']
    a.filter.exts = ['go']
    a.filter.query = 'x*'
    a.sort = { col: 'local', dir: 'desc' }
    a.widths = { ...a.widths, name: 333 }
    a.dir = 'src'
    a.expanded = ['', 'src']
    const b = new RepoExplorer(1)
    applyPrefs(b, prefsJson(a))
    expect(b.filter).toEqual(a.filter)
    expect(b.sort).toEqual({ col: 'local', dir: 'desc' })
    expect(b.widths.name).toBe(333)
    expect(b.dir).toBe('src')
    expect(b.expanded).toEqual(['', 'src'])
  })

  it('ignores malformed values', () => {
    const s = new RepoExplorer(1)
    applyPrefs(s, '{oops')
    applyPrefs(s, JSON.stringify({ filter: { states: { ignored: 'yes', unchanged: false }, groups: ['code', 'nope'] }, sort: { col: 'size', dir: 'up' }, widths: { name: 2, rev: 'x' } }))
    expect(s.filter.states.ignored).toBe(false)
    expect(s.filter.states.unchanged).toBe(false)
    expect(s.filter.groups).toEqual(['code'])
    expect(s.sort).toEqual({ col: 'name', dir: 'asc' })
    expect(s.widths.name).toBe(MIN_WIDTH)
    expect(s.widths.rev).toBe(DEFAULT_WIDTHS.rev)
  })

  it('stays under the 8 KB limit of the backend', () => {
    const s = new RepoExplorer(1)
    s.expanded = ['', ...Array.from({ length: 100 }, (_, i) => `a/very/long/folder/name/number/${i}/${'x'.repeat(60)}`)]
    s.filter.exts = Array.from({ length: 200 }, (_, i) => `ext${i}`)
    expect(prefsJson(s).length).toBeLessThanOrEqual(8192)
  })
})

describe('lastCommitCandidates', () => {
  it('keeps tracked files only', () => {
    const rows = ['unchanged', 'modified', 'missing', 'untracked', 'ignored', 'added', ''].map((local, i) => ({ path: `f${i}`, local, dir: false }))
    rows.push({ path: 'd', local: 'unchanged', dir: true })
    expect(lastCommitCandidates(rows)).toEqual(['f0', 'f1', 'f2'])
  })
})
