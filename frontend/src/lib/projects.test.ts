import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from './api'
import { ui } from './state.svelte'
import { mergeEditor } from './merge-editor.svelte'
import {
  addOpened,
  evictionBusy,
  flush,
  persist,
  projects,
  createGroup,
  deleteGroup,
  groupTree,
  moveProject,
  pickEvictions,
  renameGroup,
  reorderProject,
  type ProjectsData,
} from './projects.svelte'

const row = (name: string, group = '', order = 0, extra: Partial<{ missing: boolean; path: string }> = {}) => ({
  id: `d:/w/${name.toLowerCase()}`,
  path: extra.path ?? `D:\\w\\${name}`,
  name,
  kind: 'git',
  group,
  order,
  missing: !!extra.missing,
})

function sample(): ProjectsData {
  return {
    nav: 'list',
    groups: [
      { id: 'g2', name: 'Clients', order: 1, collapsed: true },
      { id: 'g1', name: 'Work', order: 0, collapsed: false },
    ],
    projects: [
      row('Alpha', 'g1', 1),
      row('Beta', 'g1', 0),
      row('thư viện', '', 0, { path: 'C:\\src\\thư viện' }),
      row('Gamma', 'g2', 0),
      row('Delta', '', 1),
    ],
  }
}

const names = (s: { items: { name: string }[] }) => s.items.map((p) => p.name)

describe('groupTree', () => {
  it('lists groups by order (items by order), unsorted last; collapsed groups stay collapsed', () => {
    const tree = groupTree(sample(), '')
    expect(tree.map((s) => s.group?.id ?? '')).toEqual(['g1', 'g2', ''])
    expect(names(tree[0])).toEqual(['Beta', 'Alpha'])
    expect(tree[1].expanded).toBe(false)
    expect(names(tree[2])).toEqual(['thư viện', 'Delta'])
  })

  it('filters by query across groups (name or path, case and accents ignored), expanding matches', () => {
    const tree = groupTree(sample(), 'GAM')
    expect(tree).toHaveLength(1)
    expect(tree[0].group?.id).toBe('g2')
    expect(tree[0].expanded).toBe(true)
    expect(names(tree[0])).toEqual(['Gamma'])

    const byPath = groupTree(sample(), 'thu vien')
    expect(byPath.map(names)).toEqual([['thư viện']])
    const many = groupTree(sample(), 'a')
    expect(many.flatMap(names).sort()).toEqual(['Alpha', 'Beta', 'Delta', 'Gamma'])
    expect(groupTree(sample(), 'zzz')).toEqual([])
  })

  it('shows only the unsorted section, without groups, when there are none', () => {
    const tree = groupTree({ nav: 'list', groups: [], projects: [row('A')] }, '')
    expect(tree).toHaveLength(1)
    expect(tree[0].group).toBeNull()
    expect(groupTree({ nav: 'list', groups: [], projects: [] }, '')).toEqual([{ group: null, items: [], expanded: true }])
  })
})

describe('moveProject', () => {
  it('reorders within a group', () => {
    const s = moveProject(sample(), 'D:\\w\\Alpha', 'g1', 0)
    expect(names(groupTree(s, '')[0])).toEqual(['Alpha', 'Beta'])
    expect(s.projects.filter((p) => p.group === 'g1').map((p) => p.order).sort()).toEqual([0, 1])
  })

  it('changes group and renumbers both groups', () => {
    const before = sample()
    const s = moveProject(before, 'D:\\w\\Beta', 'g2', 1)
    const tree = groupTree({ ...s, groups: s.groups.map((g) => ({ ...g, collapsed: false })) }, '')
    expect(names(tree[0])).toEqual(['Alpha'])
    expect(tree[0].items[0].order).toBe(0)
    expect(names(tree[1])).toEqual(['Gamma', 'Beta'])
    expect(tree[1].items.map((p) => p.order)).toEqual([0, 1])
    // Pure: the input is unchanged.
    expect(before.projects.find((p) => p.name === 'Beta')?.group).toBe('g1')
  })

  it('clamps the index and moves to unsorted', () => {
    const s = moveProject(sample(), 'D:\\w\\Gamma', '', 99)
    expect(names(groupTree(s, '')[2])).toEqual(['thư viện', 'Delta', 'Gamma'])
    expect(moveProject(sample(), 'D:\\nope', '', 0)).toEqual(sample())
  })

  it('reorderProject moves by one inside its group and stops at the ends', () => {
    let s = reorderProject(sample(), 'D:\\w\\Alpha', -1)
    expect(names(groupTree(s, '')[0])).toEqual(['Alpha', 'Beta'])
    s = reorderProject(s, 'D:\\w\\Alpha', -1)
    expect(names(groupTree(s, '')[0])).toEqual(['Alpha', 'Beta'])
  })
})

describe('groups', () => {
  it('createGroup appends a group; renameGroup renames it', () => {
    let s = createGroup(sample(), 'New', 'g3')
    expect(s.groups.find((g) => g.id === 'g3')).toEqual({ id: 'g3', name: 'New', order: 2, collapsed: false })
    s = renameGroup(s, 'g3', '  Renamed  ')
    expect(s.groups.find((g) => g.id === 'g3')?.name).toBe('Renamed')
    // An empty name keeps the old one.
    expect(renameGroup(s, 'g3', '   ').groups.find((g) => g.id === 'g3')?.name).toBe('Renamed')
  })

  it('deleteGroup moves members to unsorted (after the existing ones) and renumbers groups', () => {
    const s = deleteGroup(sample(), 'g1')
    expect(s.groups).toEqual([{ id: 'g2', name: 'Clients', order: 0, collapsed: true }])
    const unsorted = groupTree(s, '').find((x) => x.group === null)!
    expect(names(unsorted)).toEqual(['thư viện', 'Delta', 'Beta', 'Alpha'])
    expect(unsorted.items.map((p) => p.order)).toEqual([0, 1, 2, 3])
  })
})

describe('pickEvictions', () => {
  const busy = (ids: string[]) => (id: string) => ids.includes(id)
  it('closes the least recently used open repos beyond the limit, never the kept or busy ones', () => {
    const open = ['a', 'b', 'c', 'd']
    expect(pickEvictions(open, ['d', 'a', 'c', 'b'], 'd', busy([]), 3)).toEqual(['b'])
    expect(pickEvictions(open, ['d', 'a', 'c', 'b'], 'd', busy(['b']), 3)).toEqual(['c'])
    expect(pickEvictions(open, ['d', 'a', 'c', 'b'], 'd', busy([]), 2)).toEqual(['b', 'c'])
    // Never-visited repos count as least recent (earliest opened first).
    expect(pickEvictions(open, ['d', 'c'], 'd', busy([]), 3)).toEqual(['a'])
    expect(pickEvictions(open, ['d'], 'd', busy([]), 4)).toEqual([])
    // Everything else busy: the limit is exceeded rather than closing a running repo.
    expect(pickEvictions(open, [], 'd', busy(['a', 'b', 'c']), 3)).toEqual([])
  })
})

describe('evictionBusy (open limit)', () => {
  afterEach(() => {
    delete ui.ops['r']
    delete ui.mutation['r']
    delete mergeEditor.dirty['r']
  })
  it('keeps repos with a running op, a mutation or unsaved merge-editor edits', () => {
    expect(evictionBusy('r')).toBe(false)
    mergeEditor.dirty['r'] = true
    expect(evictionBusy('r')).toBe(true)
    expect(pickEvictions(['r', 'a', 'k'], ['k'], 'k', evictionBusy, 2)).toEqual(['a'])
    mergeEditor.dirty['r'] = false
    ui.mutation['r'] = 'staging' as any
    expect(evictionBusy('r')).toBe(true)
    delete ui.mutation['r']
    ui.ops['r'] = { kind: 'fetch' } as any
    expect(evictionBusy('r')).toBe(true)
  })
})

describe('addOpened', () => {
  it('adds an unknown repo to unsorted and fills in the kind of a listed one', () => {
    const s0: ProjectsData = { nav: 'list', groups: [], projects: [{ ...row('Seed', '', 0), kind: '' }] }
    const s1 = addOpened(s0, { id: 'd:/w/seed', root: 'D:\\w\\Seed', name: 'Seed', kind: 'svn' })
    expect(s1.projects).toHaveLength(1)
    expect(s1.projects[0].kind).toBe('svn')
    // A known kind is not overwritten; nothing to change returns the same state.
    expect(addOpened(s1, { id: 'd:/w/seed', root: 'D:\\w\\Seed', name: 'Seed', kind: 'git' })).toBe(s1)
    const s2 = addOpened(s1, { id: 'd:/w/new', root: 'D:\\w\\New', name: 'New', kind: 'git' })
    expect(s2.projects.map((p) => [p.name, p.group, p.order])).toEqual([['Seed', '', 0], ['New', '', 1]])
  })
})

describe('flush', () => {
  afterEach(() => vi.restoreAllMocks())
  it('chains saves: a newer arrangement never lands before an older in-flight one', async () => {
    const events: string[] = []
    const releases: (() => void)[] = []
    vi.spyOn(api, 'saveProjects').mockImplementation((ps: any[]) => {
      const tag = ps.map((p) => p.name).join(',')
      events.push('start ' + tag)
      return new Promise<void>((res) => releases.push(() => (events.push('end ' + tag), res())))
    })
    projects.projects = [row('One')]
    persist()
    const first = flush()
    projects.projects = [row('Two')]
    persist()
    const second = flush()
    await Promise.resolve()
    await Promise.resolve()
    // Only the first save has started; the second waits for it.
    expect(events).toEqual(['start One'])
    releases[0]()
    await first
    await vi.waitFor(() => expect(events).toEqual(['start One', 'end One', 'start Two']))
    releases[1]()
    await second
    expect(events).toEqual(['start One', 'end One', 'start Two', 'end Two'])
    // Nothing pending: flush still waits for (already finished) saves and sends nothing new.
    await flush()
    expect(api.saveProjects).toHaveBeenCalledTimes(2)
  })
})
