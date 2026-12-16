import { describe, expect, it } from 'vitest'
import { crumbs, flatten, moveIndex, normalizeRev, repoPath, type DirState, type RemoteEntry } from './repo-browser-logic'

const ROOT = 'https://svn.example.com/repo'
const e = (name: string, kind: 'file' | 'dir', parent = ROOT): RemoteEntry => ({
  name, kind, size: kind === 'file' ? 10 : 0, rev: '5', author: 'a', time: 1, lock: '', url: `${parent}/${encodeURIComponent(name)}`,
})

describe('repoPath / crumbs', () => {
  it('shows the decoded path below the root', () => {
    expect(repoPath(ROOT, ROOT)).toBe('/')
    expect(repoPath(ROOT + '/', ROOT + '/trunk/a%20b%40.txt')).toBe('/trunk/a b@.txt')
    expect(repoPath(ROOT, ROOT + '/x/%E0%A4%A')).toContain('/x/')
  })
  it('builds a breadcrumb from the root', () => {
    expect(crumbs(ROOT, ROOT)).toEqual([{ label: '/', url: ROOT }])
    expect(crumbs(ROOT, ROOT + '/trunk/my%20dir')).toEqual([
      { label: '/', url: ROOT },
      { label: 'trunk', url: ROOT + '/trunk' },
      { label: 'my dir', url: ROOT + '/trunk/my%20dir' },
    ])
  })
})

describe('flatten', () => {
  const trunk = e('trunk', 'dir')
  const dirs: Record<string, DirState> = {
    [ROOT]: { entries: [trunk, e('README', 'file')], loading: false, error: '' },
    [trunk.url]: { entries: [e('src', 'dir', trunk.url), e('a.txt', 'file', trunk.url)], loading: false, error: '' },
  }
  it('lists only the root while collapsed', () => {
    const rows = flatten(ROOT, dirs, new Set())
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ type: 'entry', depth: 0, expanded: false })
  })
  it('walks expanded folders depth first with their depth', () => {
    const rows = flatten(ROOT, dirs, new Set([ROOT, trunk.url]))
    expect(rows.map((r) => (r.type === 'entry' ? `${r.depth}:${r.name}` : r.type))).toEqual(['0:/', '1:trunk', '2:src', '2:a.txt', '1:README'])
  })
  it('shows loading, error and empty rows under their folder', () => {
    const ex = new Set([ROOT, trunk.url])
    expect(flatten(ROOT, { [ROOT]: { entries: null, loading: true, error: '' } }, ex).map((r) => r.type)).toEqual(['entry', 'loading'])
    expect(flatten(ROOT, { [ROOT]: { entries: null, loading: false, error: 'boom' } }, ex).map((r) => r.type)).toEqual(['entry', 'error'])
    expect(flatten(ROOT, { [ROOT]: { entries: [], loading: false, error: '' } }, ex).map((r) => r.type)).toEqual(['entry', 'empty'])
    // A reload keeps the old entries on screen.
    expect(flatten(ROOT, { [ROOT]: { entries: [trunk], loading: true, error: '' } }, ex).map((r) => r.type)).toEqual(['entry', 'entry'])
  })
})

describe('normalizeRev', () => {
  it('accepts HEAD, empty and numbers', () => {
    expect(normalizeRev('')).toBe('')
    expect(normalizeRev(' head ')).toBe('')
    expect(normalizeRev('r42')).toBe('42')
    expect(normalizeRev('42')).toBe('42')
  })
  it('refuses anything else', () => {
    for (const v of ['-1', '1.5', 'HEAD~1', '1 2', '--x', 'r', '1234567890123456789']) expect(normalizeRev(v)).toBeNull()
  })
})

describe('moveIndex', () => {
  it('clamps and handles empty / no selection', () => {
    expect(moveIndex(0, -1, 3)).toBe(0)
    expect(moveIndex(2, 1, 3)).toBe(2)
    expect(moveIndex(-1, 1, 3)).toBe(0)
    expect(moveIndex(-1, -1, 3)).toBe(2)
    expect(moveIndex(0, 1, 0)).toBe(-1)
  })
})
