import { describe, expect, it } from 'vitest'
import { command, commands, matchShortcut, shortcutKeys } from './commands'
import { loadRecent, paletteCommands, RECENT_KEY, RECENT_MAX, saveRecent, touchRecent } from './palette'

describe('recent commands', () => {
  it('moves to the front, deduplicates and caps', () => {
    expect(touchRecent(['a', 'b', 'c'], 'c')).toEqual(['c', 'a', 'b'])
    const many = Array.from({ length: 20 }, (_, i) => `c${i}`)
    expect(touchRecent(many, 'x')).toHaveLength(RECENT_MAX)
    expect(touchRecent(many, 'x')[0]).toBe('x')
  })
  it('round-trips through storage and tolerates garbage', () => {
    const store: Record<string, string> = {}
    const s = { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => void (store[k] = v) }
    saveRecent(['a', 'b'], s)
    expect(loadRecent(s)).toEqual(['a', 'b'])
    store[RECENT_KEY] = '{not json'
    expect(loadRecent(s)).toEqual([])
    store[RECENT_KEY] = '[1,"ok",null]'
    expect(loadRecent(s)).toEqual(['ok'])
  })
})

describe('paletteCommands', () => {
  const ids = () => paletteCommands(commands).map((c) => c.id)
  it('offers enabled registry commands but never scoped, native or the opener', () => {
    const got = ids()
    expect(got).toContain('view.zoomIn')
    expect(got).toContain('help.shortcuts')
    expect(got.some((i) => i.startsWith('diff.'))).toBe(false)
    expect(got.some((i) => i.startsWith('edit.'))).toBe(false)
    expect(got).not.toContain('palette.open')
    // No repo is open in unit tests: repo-bound commands are disabled and so hidden.
    expect(got).not.toContain('repo.fetch')
    expect(got).not.toContain('palette.gotoBranch')
  })
})

describe('palette shortcuts', () => {
  const ev = (key: string, code: string, o: Partial<KeyboardEvent> = {}) =>
    ({ key, code, ctrlKey: false, shiftKey: false, altKey: false, metaKey: false, ...o }) as KeyboardEvent
  it('Ctrl+Shift+P opens the palette and no other command shares it (also on a Vietnamese layout)', () => {
    expect(command('palette.open').shortcut).toBe('Ctrl+Shift+P')
    const hits = (e: KeyboardEvent) => commands.filter((c) => c.shortcut && !c.scope && matchShortcut(e, c.shortcut)).map((c) => c.id)
    expect(hits(ev('P', 'KeyP', { ctrlKey: true, shiftKey: true }))).toEqual(['palette.open'])
    // A layout whose key value differs still matches by physical key.
    expect(hits(ev('ᴘ', 'KeyP', { ctrlKey: true, shiftKey: true }))).toEqual(['palette.open'])
    expect(hits(ev('p', 'KeyP', { ctrlKey: true }))).toEqual(['palette.gotoBranch'])
  })
  it('formats shortcut keys for display', () => {
    expect(shortcutKeys('Ctrl+Shift+P')).toEqual(['Ctrl', 'Shift', 'P'])
    expect(shortcutKeys('Ctrl++')).toEqual(['Ctrl', '+'])
    expect(shortcutKeys('F5')).toEqual(['F5'])
    expect(shortcutKeys(undefined)).toEqual([])
  })
})
