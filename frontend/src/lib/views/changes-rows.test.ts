import { describe, expect, it } from 'vitest'
import { changeRows, groupCheck, toggleTargets } from './changes-rows'
import type { FileChange } from '../api'

const f = (path: string, kind: string, staged: boolean, extra: Partial<FileChange> = {}) =>
  ({ path, oldPath: '', kind, staged, ...extra }) as FileChange

describe('changeRows', () => {
  it('merges the staged and unstaged parts of a path into one row', () => {
    const rows = changeRows([f('a.go', 'modified', false), f('b.go', 'modified', false)], [f('a.go', 'modified', true), f('c.go', 'deleted', true)])
    expect(rows.map((r) => [r.file.path, r.check])).toEqual([
      ['a.go', 'mixed'],
      ['b.go', 'off'],
      ['c.go', 'on'],
    ])
    const a = rows[0]
    expect(a.staged?.staged).toBe(true)
    expect(a.unstaged?.staged).toBe(false)
  })

  it('groups new files (untracked or added) apart from changes, changes first', () => {
    const rows = changeRows([f('z.txt', 'untracked', false), f('m.go', 'modified', false)], [f('n.go', 'added', true)])
    expect(rows.map((r) => [r.group, r.file.path])).toEqual([
      ['changes', 'm.go'],
      ['new', 'n.go'],
      ['new', 'z.txt'],
    ])
  })

  it('keeps a partly staged new file in the new group and shows it as added', () => {
    const rows = changeRows([f('n.go', 'modified', false)], [f('n.go', 'added', true)])
    expect(rows).toHaveLength(1)
    expect(rows[0].group).toBe('new')
    expect(rows[0].file.kind).toBe('added')
    expect(rows[0].check).toBe('mixed')
  })

  it('a conflict wins the displayed kind', () => {
    const rows = changeRows([f('c.go', 'conflicted', false)], [f('c.go', 'modified', true)])
    expect(rows[0].file.kind).toBe('conflicted')
  })

  it('takes the rename from the index', () => {
    const rows = changeRows([], [f('new.go', 'renamed', true, { oldPath: 'old.go' })])
    expect(rows[0].file.oldPath).toBe('old.go')
    expect(rows[0].group).toBe('changes')
  })

  it('SVN changelists get their own groups between changes and new files', () => {
    const rows = changeRows(
      [f('a.c', 'modified', false, { changelist: 'ui' }), f('b.c', 'modified', false), f('n.c', 'untracked', false)],
      [f('d.c', 'modified', true, { changelist: 'core' })],
    )
    expect(rows.map((r) => [r.group, r.file.path])).toEqual([
      ['changes', 'b.c'],
      ['cl:core', 'd.c'],
      ['cl:ui', 'a.c'],
      ['new', 'n.c'],
    ])
  })

  it('sorts by file name, then path, case-insensitively', () => {
    const rows = changeRows([f('x/b.go', 'modified', false), f('z/A.go', 'modified', false), f('a/c.go', 'modified', false), f('a/b.go', 'modified', false)], [])
    expect(rows.map((r) => r.file.path)).toEqual(['z/A.go', 'a/b.go', 'x/b.go', 'a/c.go'])
  })
})

describe('groupCheck', () => {
  const rows = changeRows([f('a', 'modified', false), f('b', 'modified', false)], [f('b', 'modified', true), f('c', 'modified', true)])
  it('is on only when every row is on, off when none is staged at all', () => {
    expect(groupCheck(rows.filter((r) => r.file.path === 'c'))).toBe('on')
    expect(groupCheck(rows.filter((r) => r.file.path === 'a'))).toBe('off')
    expect(groupCheck(rows)).toBe('mixed')
    expect(groupCheck([])).toBe('off')
  })
})

describe('toggleTargets', () => {
  const rows = changeRows([f('a', 'modified', false), f('b', 'modified', false)], [f('b', 'modified', true), f('c', 'modified', true)])
  it('unstages when every row is on', () => {
    const t = toggleTargets(rows.filter((r) => r.file.path === 'c'))
    expect(t.action).toBe('unstage')
    expect(t.files.map((x) => [x.path, x.staged])).toEqual([['c', true]])
  })
  it('otherwise stages the unstaged parts of the rows that are not fully on', () => {
    const t = toggleTargets(rows)
    expect(t.action).toBe('stage')
    expect(t.files.map((x) => [x.path, x.staged])).toEqual([
      ['a', false],
      ['b', false],
    ])
  })
})
