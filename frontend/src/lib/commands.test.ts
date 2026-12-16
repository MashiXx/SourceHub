import { describe, expect, it } from 'vitest'
import { commands, matchShortcut, menus } from './commands'
import { menuMessages } from './i18n/menu-messages'

type Ev = Parameters<typeof matchShortcut>[0]
const ev = (key: string, o: Partial<Ev> = {}): Ev => ({ key, code: '', ctrlKey: false, shiftKey: false, altKey: false, metaKey: false, ...o })

describe('matchShortcut', () => {
  it('matches Ctrl+Shift+K (shifted letter is uppercase)', () => {
    expect(matchShortcut(ev('K', { ctrlKey: true, shiftKey: true, code: 'KeyK' }), 'Ctrl+Shift+K')).toBe(true)
    expect(matchShortcut(ev('k', { ctrlKey: true, code: 'KeyK' }), 'Ctrl+Shift+K')).toBe(false)
  })
  it('matches letters case-insensitively and by physical key', () => {
    expect(matchShortcut(ev('o', { ctrlKey: true }), 'Ctrl+O')).toBe(true)
    expect(matchShortcut(ev('O', { ctrlKey: true }), 'ctrl+o')).toBe(true)
    expect(matchShortcut(ev('Process', { ctrlKey: true, code: 'KeyO' }), 'Ctrl+O')).toBe(true)
  })
  it('matches Ctrl+= with and without Shift, and numpad plus', () => {
    expect(matchShortcut(ev('=', { ctrlKey: true, code: 'Equal' }), 'Ctrl+=')).toBe(true)
    expect(matchShortcut(ev('+', { ctrlKey: true, shiftKey: true, code: 'Equal' }), 'Ctrl+=')).toBe(true)
    expect(matchShortcut(ev('+', { ctrlKey: true, code: 'NumpadAdd' }), 'Ctrl+=')).toBe(true)
    expect(matchShortcut(ev('-', { ctrlKey: true, code: 'Minus' }), 'Ctrl+=')).toBe(false)
  })
  it('matches Ctrl+- and Ctrl+0', () => {
    expect(matchShortcut(ev('-', { ctrlKey: true, code: 'Minus' }), 'Ctrl+-')).toBe(true)
    expect(matchShortcut(ev('0', { ctrlKey: true, code: 'Digit0' }), 'Ctrl+0')).toBe(true)
  })
  it('matches Ctrl+` and Ctrl+/', () => {
    expect(matchShortcut(ev('`', { ctrlKey: true, code: 'Backquote' }), 'Ctrl+`')).toBe(true)
    expect(matchShortcut(ev('/', { ctrlKey: true, code: 'Slash' }), 'Ctrl+/')).toBe(true)
  })
  it('matches function keys and Tab', () => {
    expect(matchShortcut(ev('F11'), 'F11')).toBe(true)
    expect(matchShortcut(ev('F5'), 'F11')).toBe(false)
    expect(matchShortcut(ev('Tab', { ctrlKey: true, shiftKey: true }), 'Ctrl+Shift+Tab')).toBe(true)
    expect(matchShortcut(ev('Tab', { ctrlKey: true }), 'Ctrl+Shift+Tab')).toBe(false)
  })
  it('matches digits by code (Vietnamese keyboard layouts send other keys)', () => {
    expect(matchShortcut(ev('ă', { ctrlKey: true, code: 'Digit1' }), 'Ctrl+1')).toBe(true)
  })
  it('does not match with extra modifiers', () => {
    expect(matchShortcut(ev('F11', { ctrlKey: true }), 'F11')).toBe(false)
    expect(matchShortcut(ev('o', { ctrlKey: true, altKey: true }), 'Ctrl+O')).toBe(false)
    expect(matchShortcut(ev('o', { ctrlKey: true, shiftKey: true }), 'Ctrl+O')).toBe(false)
    expect(matchShortcut(ev('o', { ctrlKey: true, metaKey: true }), 'Ctrl+O')).toBe(false)
    expect(matchShortcut(ev('=', { ctrlKey: true, altKey: true }), 'Ctrl+=')).toBe(false)
    expect(matchShortcut(ev('o'), 'Ctrl+O')).toBe(false)
  })
  it('matches Alt+F4', () => {
    expect(matchShortcut(ev('F4', { altKey: true }), 'Alt+F4')).toBe(true)
  })
})

describe('command registry', () => {
  it('has unique ids and unique shortcuts', () => {
    const ids = commands.map((c) => c.id)
    expect(new Set(ids).size).toBe(ids.length)
    const keys = commands.filter((c) => c.shortcut).map((c) => c.shortcut!.toLowerCase())
    expect(new Set(keys).size).toBe(keys.length)
  })
  it('keeps the original App shortcuts', () => {
    const keys = commands.map((c) => c.shortcut)
    for (const k of ['Ctrl+O', 'Ctrl+W', 'Ctrl+Tab', 'Ctrl+Shift+Tab', 'Ctrl+1', 'Ctrl+2', 'F5']) expect(keys).toContain(k)
  })
  it('every label key exists in both languages', () => {
    const keys = [...commands.map((c) => c.labelKey), ...menus.map((m) => m.labelKey)]
    for (const k of keys) {
      expect(menuMessages.vi[k], k).toBeTruthy()
      expect(menuMessages.en[k], k).toBeTruthy()
    }
  })
})

describe('project navigation commands', () => {
  it('Switch Project is Ctrl+Shift+O; Ctrl+P stays Go to Branch', () => {
    expect(commands.find((c) => c.id === 'project.switch')?.shortcut).toBe('Ctrl+Shift+O')
    expect(commands.find((c) => c.id === 'palette.gotoBranch')?.shortcut).toBe('Ctrl+P')
  })
  it('the View menu has a Project Navigation submenu with the Tabs/List radio items', () => {
    const view = menus.find((m) => m.id === 'view')!
    const ctx = { recent: [], openRecent: () => {} }
    const sub = view.items(ctx).find((i) => i.kind === 'sub' && i.labelKey === 'menu.view.projectNav')
    expect(sub && sub.kind === 'sub' && sub.items(ctx)).toEqual([{ kind: 'cmd', id: 'view.nav.tabs' }, { kind: 'cmd', id: 'view.nav.list' }])
    for (const id of ['view.nav.tabs', 'view.nav.list']) expect(commands.find((c) => c.id === id)?.radio).toBe(true)
    expect(menuMessages.vi['menu.view.projectNav']).toBeTruthy()
    expect(menuMessages.en['menu.view.projectNav']).toBeTruthy()
  })
})
