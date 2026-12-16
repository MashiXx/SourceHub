import { describe, expect, it } from 'vitest'
import { isNoop, moveRow, problem, rowsFromTodo, setAction, toItems, type RebaseRow } from './interactive-rebase-logic'

const rows = (): RebaseRow[] =>
  rowsFromTodo([
    { hash: 'a', subject: 'one', message: 'one\n\nbody' },
    { hash: 'b', subject: 'two', message: 'two' },
    { hash: 'c', subject: 'three', message: 'three' },
  ])

describe('moveRow', () => {
  it('moves and clamps', () => {
    expect(moveRow(['a', 'b', 'c'], 0, 2)).toEqual(['b', 'c', 'a'])
    expect(moveRow(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'c', 'b'])
    expect(moveRow(['a', 'b', 'c'], 0, -1)).toEqual(['a', 'b', 'c'])
    expect(moveRow(['a', 'b', 'c'], 2, 9)).toEqual(['a', 'b', 'c'])
  })
  it('does not mutate its input', () => {
    const r = ['a', 'b']
    moveRow(r, 0, 1)
    expect(r).toEqual(['a', 'b'])
  })
})

describe('setAction', () => {
  it('reword starts from the commit message', () => {
    const r = setAction(rows(), 0, 'reword')
    expect(r[0].message).toBe('one\n\nbody')
  })
  it('keeps an edited message when switching back to reword', () => {
    let r = setAction(rows(), 0, 'reword')
    r = r.map((x, i) => (i === 0 ? { ...x, message: 'edited' } : x))
    r = setAction(setAction(r, 0, 'pick'), 0, 'reword')
    expect(r[0].message).toBe('edited')
  })
})

describe('problem', () => {
  it('flags squash/fixup with nothing to fold into, dropped rows do not count', () => {
    expect(problem(setAction(rows(), 0, 'squash'))).toEqual({ kind: 'squashFirst', index: 0 })
    expect(problem(setAction(rows(), 0, 'fixup'))).toEqual({ kind: 'squashFirst', index: 0 })
    const r = setAction(setAction(rows(), 0, 'drop'), 1, 'squash')
    expect(problem(r)).toEqual({ kind: 'squashFirst', index: 1 })
    expect(problem(setAction(rows(), 1, 'squash'))).toBeNull()
  })
  it('flags an empty reword message and an all-dropped list', () => {
    let r = setAction(rows(), 1, 'reword')
    r = r.map((x, i) => (i === 1 ? { ...x, message: '  ' } : x))
    expect(problem(r)).toEqual({ kind: 'emptyMessage', index: 1 })
    const all = rows().map((x) => ({ ...x, action: 'drop' as const }))
    expect(problem(all)).toEqual({ kind: 'allDropped', index: -1 })
    expect(problem(rows())).toBeNull()
  })
})

describe('isNoop / toItems', () => {
  it('detects an untouched list', () => {
    expect(isNoop(rows(), ['a', 'b', 'c'])).toBe(true)
    expect(isNoop(moveRow(rows(), 0, 1), ['a', 'b', 'c'])).toBe(false)
    expect(isNoop(setAction(rows(), 2, 'edit'), ['a', 'b', 'c'])).toBe(false)
  })
  it('sends a message only for reword and a custom squash', () => {
    let r = setAction(rows(), 0, 'reword')
    r = setAction(r, 1, 'squash')
    r = r.map((x, i) => (i === 2 ? { ...x, action: 'fixup' as const, message: 'ignored' } : x))
    const items = toItems(r)
    expect(items.map((i) => i.action)).toEqual(['reword', 'squash', 'fixup'])
    expect(items[0].message).toBe('one\n\nbody')
    expect(items[1].message).toBe('') // squash left blank: git's default combined message
    expect(items[2].message).toBe('')
    const custom = toItems(r.map((x, i) => (i === 1 ? { ...x, message: 'combined' } : x)))
    expect(custom[1].message).toBe('combined')
  })
})
