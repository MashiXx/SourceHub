import { describe, expect, it } from 'vitest'
import { adjacentTabbable, initialMenuIndex, menuKeyAction } from './menu'

describe('initialMenuIndex', () => {
  it('focuses the checked item of a radio menu', () => {
    expect(initialMenuIndex([{ checked: false }, { checked: true }, {}])).toBe(1)
  })
  it('falls back to the first enabled item', () => {
    expect(initialMenuIndex([{ disabled: true }, {}, {}])).toBe(1)
    expect(initialMenuIndex([{ checked: true, disabled: true }, {}])).toBe(1)
  })
  it('returns -1 when nothing can take focus', () => {
    expect(initialMenuIndex([])).toBe(-1)
    expect(initialMenuIndex([{ disabled: true }])).toBe(-1)
  })
})

describe('menuKeyAction', () => {
  const enabled = (i: number) => i !== 1
  it('arrows wrap and skip disabled items; Home/End jump', () => {
    expect(menuKeyAction('ArrowDown', 3, 0, enabled)).toEqual({ type: 'focus', index: 2 })
    expect(menuKeyAction('ArrowDown', 3, 2, enabled)).toEqual({ type: 'focus', index: 0 })
    expect(menuKeyAction('ArrowUp', 3, 0, enabled)).toEqual({ type: 'focus', index: 2 })
    expect(menuKeyAction('Home', 3, 2)).toEqual({ type: 'focus', index: 0 })
    expect(menuKeyAction('End', 3, 0)).toEqual({ type: 'focus', index: 2 })
  })
  it('Enter/Space activate the focused item only', () => {
    expect(menuKeyAction('Enter', 3, 1)).toEqual({ type: 'activate' })
    expect(menuKeyAction(' ', 3, 0)).toEqual({ type: 'activate' })
    expect(menuKeyAction('Enter', 3, -1)).toBeNull()
  })
  it('Escape closes and restores focus to the trigger; Tab closes (popupMenu then moves focus past the trigger)', () => {
    expect(menuKeyAction('Escape', 3, 0)).toEqual({ type: 'close', refocus: true })
    expect(menuKeyAction('Tab', 3, 0)).toEqual({ type: 'close', refocus: false })
  })
  it('other keys are ignored; an empty menu has nowhere to move', () => {
    expect(menuKeyAction('a', 3, 0)).toBeNull()
    expect(menuKeyAction('ArrowDown', 0, -1)).toBeNull()
  })
})

/** Fake DOM node: [start, end] is its pre-order span (descendants lie strictly inside). */
function node(name: string, start: number, end = start) {
  const n = {
    name,
    start,
    end,
    compareDocumentPosition(o: any) {
      if (o === n) return 0
      if (o.start > n.start && o.end <= n.end) return 4 | 16 // following, contained by
      if (n.start > o.start && n.end <= o.end) return 2 | 8 // preceding, contains
      return o.start < n.start ? 2 : 4
    },
  }
  return n
}

describe('adjacentTabbable', () => {
  const a = node('a', 1)
  const bar = node('bar', 2, 5) // container (menu bar) holding b1, b2
  const b1 = node('b1', 3)
  const b2 = node('b2', 4)
  const c = node('c', 6)
  const d = node('d', 7)
  const list = [a, b1, b2, c, d]
  it('Tab goes to the first tabbable after the anchor, skipping its descendants', () => {
    expect(adjacentTabbable(list, bar, false)?.name).toBe('c')
    expect(adjacentTabbable(list, c, false)?.name).toBe('d')
    expect(adjacentTabbable(list, b1, false)?.name).toBe('b2')
  })
  it('Shift+Tab goes to the last tabbable before the anchor', () => {
    expect(adjacentTabbable(list, bar, true)?.name).toBe('a')
    expect(adjacentTabbable(list, c, true)?.name).toBe('b2')
  })
  it('returns null at the ends of the page', () => {
    expect(adjacentTabbable(list, d, false)).toBeNull()
    expect(adjacentTabbable(list, a, true)).toBeNull()
  })
})
