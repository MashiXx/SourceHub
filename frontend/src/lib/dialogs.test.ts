import { describe, expect, it } from 'vitest'
import { cappedItems, initialFocusIndex } from './dialogs.svelte'

describe('initialFocusIndex', () => {
  it('focuses Cancel when the confirmation is destructive', () => {
    expect(initialFocusIndex([{ label: 'Cancel', value: 'cancel' }, { label: 'Discard', value: 'ok', danger: true }])).toBe(0)
    expect(initialFocusIndex([{ label: 'Delete', value: 'ok', danger: true }, { label: 'Cancel', value: 'cancel' }])).toBe(1)
  })
  it('focuses the primary option otherwise', () => {
    expect(initialFocusIndex([{ label: 'Cancel', value: 'cancel' }, { label: 'OK', value: 'ok', primary: true }])).toBe(1)
    expect(initialFocusIndex([{ label: 'Git', value: 'git', primary: true }, { label: 'SVN', value: 'svn' }])).toBe(0)
  })
  it('falls back to the last option', () => {
    expect(initialFocusIndex([{ label: 'A', value: 'a' }, { label: 'B', value: 'b' }])).toBe(1)
    expect(initialFocusIndex([])).toBe(-1)
  })
})

describe('cappedItems', () => {
  it('shows up to the limit and counts the rest', () => {
    const items = Array.from({ length: 13 }, (_, i) => `f${i}`)
    expect(cappedItems(items)).toEqual({ shown: items.slice(0, 10), more: 3 })
    expect(cappedItems(['a'])).toEqual({ shown: ['a'], more: 0 })
  })
})
