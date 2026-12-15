import { describe, expect, it } from 'vitest'
import { mruTouch, tabDomIds, tabKeyTarget } from './tabs'

describe('tabDomIds', () => {
  it('produces valid, distinct, stable ids', () => {
    const a = tabDomIds('d:/work/a b')
    expect(a.tab).toMatch(/^sh-tab-[A-Za-z0-9_-]+$/)
    expect(a.panel).toMatch(/^sh-tabpanel-[A-Za-z0-9_-]+$/)
    expect(tabDomIds('d:/work/a b')).toEqual(a)
    // Same sanitized form, different repo → still different ids.
    expect(tabDomIds('d:/work/a_b').tab).not.toBe(a.tab)
  })
})

describe('tabKeyTarget', () => {
  it('arrows wrap; Home/End jump', () => {
    expect(tabKeyTarget('ArrowRight', 3, 0)).toBe(1)
    expect(tabKeyTarget('ArrowRight', 3, 2)).toBe(0)
    expect(tabKeyTarget('ArrowLeft', 3, 0)).toBe(2)
    expect(tabKeyTarget('Home', 3, 2)).toBe(0)
    expect(tabKeyTarget('End', 3, 0)).toBe(2)
  })
  it('ignores other keys and empty lists', () => {
    expect(tabKeyTarget('ArrowDown', 3, 0)).toBeNull()
    expect(tabKeyTarget('ArrowRight', 0, -1)).toBeNull()
  })
})

describe('mruTouch', () => {
  it('moves the visited tab to the front and keeps at most N', () => {
    let l: string[] = []
    for (const id of ['a', 'b', 'c', 'a', 'd']) l = mruTouch(l, id, 3)
    expect(l).toEqual(['d', 'a', 'c'])
  })
})
