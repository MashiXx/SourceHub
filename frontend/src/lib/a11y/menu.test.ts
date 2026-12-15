import { describe, expect, it } from 'vitest'
import { initialMenuIndex, menuKeyAction } from './menu'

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
  it('Escape closes and restores focus to the trigger; Tab closes without', () => {
    expect(menuKeyAction('Escape', 3, 0)).toEqual({ type: 'close', refocus: true })
    expect(menuKeyAction('Tab', 3, 0)).toEqual({ type: 'close', refocus: false })
  })
  it('other keys are ignored; an empty menu has nowhere to move', () => {
    expect(menuKeyAction('a', 3, 0)).toBeNull()
    expect(menuKeyAction('ArrowDown', 0, -1)).toBeNull()
  })
})
