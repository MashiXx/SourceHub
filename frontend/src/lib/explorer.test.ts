import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from './api'
import { applyPrefs, DEFAULT_WIDTHS, explorerOf, explorerSelect, forgetExplorer, lastCommitCandidates, MIN_WIDTH, PREFS_MAX_BYTES, prefsJson, RepoExplorer, utf8Length } from './explorer.svelte'
import { ui } from './state.svelte'
import { buttonOn, leafSet, type Entry } from './explorer-filter'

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

  it('measures UTF-8 bytes: Vietnamese folder names are trimmed until it fits', () => {
    const s = new RepoExplorer(1)
    // 100 names of ≈ 60 letters with diacritics: ≈ 6 000 UTF-16 units but ≈ 14 000 UTF-8 bytes.
    s.expanded = ['', ...Array.from({ length: 100 }, (_, i) => `thư mục/tài liệu dự án ${i}/` + 'ữ'.repeat(30))]
    const json = prefsJson(s)
    expect(json.length).toBeLessThan(8000)
    expect(utf8Length(json)).toBeLessThanOrEqual(PREFS_MAX_BYTES)
    // Only as many folders as needed were dropped: the first ones are kept.
    const kept = JSON.parse(json).expanded as string[]
    expect(kept.length).toBeGreaterThan(10)
    expect(kept[0]).toBe(s.expanded[1])
    expect(utf8Length(JSON.stringify({ ...JSON.parse(json), expanded: s.expanded.slice(1, kept.length + 2) }))).toBeGreaterThan(PREFS_MAX_BYTES)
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

describe('explorerSelect', () => {
  const ID = 'r'
  const e = (path: string, local = 'unchanged', dir = false): Entry => ({ path, dir, local, lastRev: '', author: '', lockOwner: '', size: 1 })
  const entries = [e('src', 'unchanged', true), e('src/a.ts'), e('src/b.log', 'ignored'), e('docs', 'unchanged', true), e('docs/x.md', 'modified')]
  let saved: string[]
  beforeEach(() => {
    vi.useFakeTimers()
    saved = []
    vi.spyOn(api, 'setExplorerPrefs').mockImplementation(async (_id, json) => void saved.push(json))
    ui.tabs = [{ id: ID, name: 'r', root: 'r', kind: 'git', capabilities: {} } as any]
    const s = explorerOf(ID)
    s.entries = entries
    s.byPath = new Map(entries.map((x) => [x.path, x]))
    s.leaves = leafSet(entries)
    s.prefsLoaded = true
  })
  afterEach(() => {
    forgetExplorer(ID)
    ui.tabs = []
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('shows the explorer with the folder of the file, the file selected, and asks to scroll to it every time', () => {
    const s = explorerOf(ID)
    s.dir = 'src' // does not contain the file: its folder is selected instead
    explorerSelect(ID, 'docs/x.md')
    expect(ui.view[ID]).toBe('explorer')
    expect(s.dir).toBe('docs')
    expect(s.selected).toEqual(['docs/x.md'])
    expect(s.focus).toBe('docs/x.md')
    const n = s.scrollReq
    explorerSelect(ID, 'docs/x.md')
    expect(s.scrollReq).toBe(n + 1)
  })

  it('turns on the hidden state, adds the type group and clears a hiding name filter, then saves', () => {
    const s = explorerOf(ID)
    s.filter.groups = ['doc']
    s.filter.query = 'zzz'
    explorerSelect(ID, 'src/b.log') // ignored (hidden by default), a "doc" log: group ok, name hidden
    expect(buttonOn(s.filter, 'ignored')).toBe(true)
    expect(s.filter.query).toBe('')
    explorerSelect(ID, 'src/a.ts')
    expect(s.filter.groups).toEqual(['doc', 'code'])
    vi.runAllTimers()
    expect(saved.length).toBe(1)
    expect(JSON.parse(saved[0]).filter.states.ignored).toBe(true)
  })

  it('keeps a name filter that already shows the file', () => {
    const s = explorerOf(ID)
    s.filter.query = '*.md'
    explorerSelect(ID, 'docs/x.md')
    expect(s.filter.query).toBe('*.md')
  })
})
