import { describe, expect, it } from 'vitest'
import {
  defaultFilter,
  dirTree,
  extsPresent,
  filesUnder,
  findDir,
  hiddenChanged,
  revealHidden,
  rowsUnder,
  flattenDirs,
  stateCounts,
  sortRows,
  type Entry,
  type ExplorerFilter,
  type RemoteEntry,
} from './explorer-filter'

const e = (path: string, local = 'unchanged', o: Partial<Entry> = {}): Entry => ({ path, dir: false, local, lastRev: '', author: '', lockOwner: '', size: 1, ...o })
const d = (path: string, local = 'unchanged'): Entry => e(path, local, { dir: true, size: 0 })

// Like the backend: every parent folder has its own entry, sorted by path.
const entries: Entry[] = [
  e('README.md'),
  d('build', 'ignored'),
  e('debug.log', 'ignored'),
  d('docs'),
  e('docs/guide.md', 'modified'),
  d('src'),
  e('src/a.ts'),
  d('src/deep'),
  e('src/deep/b.go', 'added'),
  e('src/deep/c.png'),
  e('src/x.ts', 'untracked'),
  e('src/y.ts', 'conflicted'),
  e('src/z.ts', 'missing'),
]
const noRemote = new Map<string, RemoteEntry>()
const all = (o: Partial<ExplorerFilter> = {}): ExplorerFilter => ({ ...defaultFilter(), ...o })

describe('dirTree', () => {
  it('counts files recursively and marks changed folders', () => {
    const root = dirTree(entries)
    expect(root.path).toBe('')
    // README, docs/guide, src/* (6): ignored entries are not counted.
    expect(root.count).toBe(8)
    expect(root.changed).toBe(true)
    const src = findDir(root, 'src')!
    expect(src.count).toBe(6)
    expect(src.changed).toBe(true)
    const deep = findDir(root, 'src/deep')!
    expect(deep.count).toBe(2)
    expect(deep.changed).toBe(true)
    expect(src.children.map((c) => c.name)).toEqual(['deep'])
    // An ignored folder (one opaque entry) is not a tree node.
    expect(root.children.map((c) => c.name)).toEqual(['docs', 'src'])
  })

  it('an unchanged folder has no changed mark', () => {
    const root = dirTree([d('a'), e('a/x.txt'), d('b'), e('b/y.txt', 'modified')])
    expect(findDir(root, 'a')!.changed).toBe(false)
    expect(findDir(root, 'b')!.changed).toBe(true)
  })

  it('creates folders the snapshot does not list (defensive)', () => {
    const root = dirTree([e('p/q/r.txt')])
    expect(findDir(root, 'p/q')!.count).toBe(1)
  })

  it('flattens expanded folders depth first', () => {
    const root = dirTree(entries)
    const rows = flattenDirs(root, new Set(['', 'src']))
    expect(rows.map((r) => [r.node.path, r.depth])).toEqual([
      ['', 0],
      ['docs', 1],
      ['src', 1],
      ['src/deep', 2],
    ])
    expect(rows[2].expanded).toBe(true)
    expect(rows[3].hasChildren).toBe(false)
  })
})

describe('filesUnder', () => {
  it('is recursive with the directory relative to the selected folder', () => {
    const rows = filesUnder(entries, 'src', all(), noRemote)
    expect(rows.map((r) => [r.path, r.relDir]).sort()).toEqual([
      ['src/a.ts', ''],
      ['src/deep/b.go', 'deep'],
      ['src/deep/c.png', 'deep'],
      ['src/x.ts', ''],
      ['src/y.ts', ''],
      ['src/z.ts', ''],
    ])
    expect(rows.find((r) => r.path === 'src/a.ts')!.name).toBe('a.ts')
  })

  it('root lists everything except folders', () => {
    const rows = filesUnder(entries, '', all(), noRemote)
    expect(rows.some((r) => r.path === 'src')).toBe(false)
    expect(rows.find((r) => r.path === 'docs/guide.md')!.relDir).toBe('docs')
  })

  it('hides ignored by default', () => {
    expect(defaultFilter().states.ignored).toBe(false)
    expect(filesUnder(entries, '', all(), noRemote).some((r) => r.local === 'ignored')).toBe(false)
    const f = all()
    f.states.ignored = true
    const shown = filesUnder(entries, '', f, noRemote).map((r) => r.path)
    expect(shown).toContain('debug.log')
    // The ignored folder is listed as one row (its contents are not in the snapshot).
    expect(shown).toContain('build')
  })

  it('state toggle + group + query combine (AND)', () => {
    const f = all({ groups: ['code'], query: 'b' })
    expect(filesUnder(entries, '', f, noRemote).map((r) => r.path)).toEqual(['src/deep/b.go'])
    f.states.added = false
    expect(filesUnder(entries, '', f, noRemote)).toEqual([])
    const g = all({ exts: ['png'] })
    expect(filesUnder(entries, '', g, noRemote).map((r) => r.path)).toEqual(['src/deep/c.png'])
    const q = all({ query: 'SRC/*.TS' })
    // Wildcards match the name only, case-insensitively: "src/" never matches a name.
    expect(filesUnder(entries, '', q, noRemote)).toEqual([])
    const w = all({ query: '*.ts' })
    expect(filesUnder(entries, 'src', w, noRemote).map((r) => r.name).sort()).toEqual(['a.ts', 'x.ts', 'y.ts', 'z.ts'])
  })

  it('one toggle covers missing and deleted, another modified, renamed and replaced', () => {
    const es = [e('a', 'missing'), e('b', 'deleted'), e('c', 'renamed'), e('d', 'replaced'), e('f', 'modified')]
    const f = all()
    f.states.missing = false
    expect(filesUnder(es, '', f, noRemote).map((r) => r.path)).toEqual(['c', 'd', 'f'])
    const g = all()
    g.states.modified = false
    expect(filesUnder(es, '', g, noRemote).map((r) => r.path)).toEqual(['a', 'b'])
  })

  it('remote state joins rows; server-only files appear; the remote toggle adds rows', () => {
    const remote = new Map<string, RemoteEntry>([
      ['src/a.ts', { path: 'src/a.ts', state: 'modified', rev: '9' }],
      ['src/new.ts', { path: 'src/new.ts', state: 'added', rev: '9' }],
    ])
    const f = all()
    f.states.unchanged = false
    const rows = filesUnder(entries, 'src', f, remote)
    expect(rows.find((r) => r.path === 'src/a.ts')!.remote?.state).toBe('modified')
    const added = rows.find((r) => r.path === 'src/new.ts')!
    expect(added.local).toBe('')
    expect(added.relDir).toBe('')
    f.states.remote = false
    const without = filesUnder(entries, 'src', f, remote).map((r) => r.path)
    expect(without).not.toContain('src/a.ts')
    expect(without).not.toContain('src/new.ts')
  })
})

describe('stateCounts', () => {
  it('counts per toggle under the folder, after the type and name filters but not the toggles', () => {
    const remote = new Map<string, RemoteEntry>([['src/a.ts', { path: 'src/a.ts', state: 'modified', rev: '9' }]])
    const f = all()
    f.states.unchanged = false
    const c = stateCounts(entries, 'src', f, remote)
    expect(c).toMatchObject({ unchanged: 2, added: 1, untracked: 1, conflicted: 1, missing: 1, modified: 0, ignored: 0, remote: 1 })
    const code = stateCounts(entries, 'src', all({ groups: ['image'] }), remote)
    expect(code.unchanged).toBe(1)
    expect(code.added).toBe(0)
  })
})

describe('sortRows', () => {
  it('sorts by a column and breaks ties by name, stably', () => {
    const rows = filesUnder(entries, 'src', all(), noRemote)
    const byLocal = sortRows(rows, 'local', 'asc').map((r) => r.name)
    // Fixed state order (conflicted first, unchanged last); ties by name.
    expect(byLocal).toEqual(['y.ts', 'b.go', 'z.ts', 'x.ts', 'a.ts', 'c.png'])
    expect(sortRows(rows, 'local', 'desc').map((r) => r.name)).toEqual(['a.ts', 'c.png', 'x.ts', 'z.ts', 'b.go', 'y.ts'])
    expect(sortRows(rows, 'name', 'asc').map((r) => r.name)).toEqual(['a.ts', 'b.go', 'c.png', 'x.ts', 'y.ts', 'z.ts'])
    const same = [e('b/n.txt'), e('a/n.txt')]
    const r = filesUnder(same, '', all(), noRemote)
    expect(sortRows(r, 'name', 'asc').map((x) => x.path)).toEqual(['a/n.txt', 'b/n.txt'])
  })

  it('sorts SVN revisions numerically', () => {
    const rows = filesUnder([e('a', 'unchanged', { lastRev: '100' }), e('b', 'unchanged', { lastRev: '9' }), e('c')], '', all(), noRemote)
    expect(sortRows(rows, 'rev', 'asc').map((r) => r.path)).toEqual(['c', 'b', 'a'])
  })

  it('does not mutate its input', () => {
    const rows = filesUnder(entries, 'src', all(), noRemote)
    const before = rows.map((r) => r.path)
    sortRows(rows, 'name', 'desc')
    expect(rows.map((r) => r.path)).toEqual(before)
  })
})

describe('extsPresent', () => {
  it('lists the extensions of the files, most frequent first', () => {
    expect(extsPresent(entries)).toEqual(['ts', 'md', 'go', 'log', 'png'])
  })
})

describe('hiddenChanged', () => {
  const rows = rowsUnder(entries, '', noRemote)
  it('counts modified/added/untracked rows the filter hides', () => {
    expect(hiddenChanged(rows, all())).toBe(0)
    const f = all()
    f.states.modified = false
    f.states.renamed = false
    f.states.replaced = false
    expect(hiddenChanged(rows, f)).toBe(1)
    f.states.added = false
    f.states.untracked = false
    expect(hiddenChanged(rows, f)).toBe(3)
  })
  it('ignores unchanged and ignored rows, and changes only the name or type filter drops', () => {
    const f = all()
    f.states.unchanged = false
    expect(hiddenChanged(rows, f)).toBe(0)
    expect(hiddenChanged(rows, all({ query: 'guide' }))).toBe(0) // a search is not a hidden change
    const g = all({ query: '.ts' })
    g.states.untracked = false
    expect(hiddenChanged(rows, g)).toBe(1) // src/x.ts: passes the search, hidden by its state
    g.states.modified = false
    expect(hiddenChanged(rows, g)).toBe(1) // docs/guide.md is outside the search
  })
  it('revealHidden turns the hidden states on and keeps the name and type filters', () => {
    const f = all({ query: '.ts', groups: ['code'] })
    f.states.untracked = false
    f.states.added = false // src/deep/b.go: outside the type filter, so its state stays off
    revealHidden(rows, f)
    expect(f.query).toBe('.ts')
    expect(f.groups).toEqual(['code'])
    expect(f.states.untracked).toBe(true)
    expect(f.states.added).toBe(false)
    expect(hiddenChanged(rows, f)).toBe(0)
  })
})
