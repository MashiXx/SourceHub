import { describe, expect, it } from 'vitest'
import { effectiveShortcut, matchShortcut, shortcutKeys, shortcutText, commands } from './commands'
import { localizeKeys } from './platform'

const ev = (o: Partial<Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'shiftKey' | 'altKey' | 'metaKey'>>) => ({
  key: '', code: '', ctrlKey: false, shiftKey: false, altKey: false, metaKey: false, ...o,
})

describe('shortcuts on macOS', () => {
  it('maps Ctrl to Command and draws mac glyphs in ⌃⌥⇧⌘ order', () => {
    expect(effectiveShortcut('Ctrl+Shift+P', 'darwin')).toBe('Meta+Shift+P')
    expect(shortcutKeys('Ctrl+Shift+P', 'darwin')).toEqual(['⇧', '⌘', 'P'])
    expect(shortcutText('Ctrl+S', 'darwin')).toBe('⌘S')
    expect(shortcutText('Ctrl+O', 'darwin')).toBe('⌘O')
    expect(shortcutKeys('Ctrl+=', 'darwin')).toEqual(['⌘', '='])
    expect(shortcutKeys('Ctrl++', 'darwin')).toEqual(['⌘', '+'])
    expect(shortcutKeys('F5', 'darwin')).toEqual(['F5'])
  })

  it('keeps the explicit exceptions on a real Control key', () => {
    expect(shortcutText('Ctrl+Tab', 'darwin')).toBe('⌃Tab')
    expect(shortcutText('Ctrl+Shift+Tab', 'darwin')).toBe('⌃⇧Tab')
    expect(shortcutText('Ctrl+`', 'darwin')).toBe('⌃`')
  })

  it('uses the Mac convention for Quit and Redo', () => {
    expect(shortcutText('Alt+F4', 'darwin')).toBe('⌘Q')
    expect(shortcutText('Ctrl+Y', 'darwin')).toBe('⇧⌘Z')
  })

  it('matches metaKey, not ctrlKey', () => {
    expect(matchShortcut(ev({ key: 'o', code: 'KeyO', metaKey: true }), 'Ctrl+O', 'darwin')).toBe(true)
    expect(matchShortcut(ev({ key: 'o', code: 'KeyO', ctrlKey: true }), 'Ctrl+O', 'darwin')).toBe(false)
    expect(matchShortcut(ev({ key: 'Tab', code: 'Tab', ctrlKey: true }), 'Ctrl+Tab', 'darwin')).toBe(true)
    expect(matchShortcut(ev({ key: 'Tab', code: 'Tab', metaKey: true }), 'Ctrl+Tab', 'darwin')).toBe(false)
  })

  it('leaves Windows/Linux untouched', () => {
    for (const os of ['windows', 'linux'] as const) {
      expect(shortcutKeys('Ctrl+Shift+P', os)).toEqual(['Ctrl', 'Shift', 'P'])
      expect(shortcutText('Alt+F4', os)).toBe('Alt+F4')
      expect(matchShortcut(ev({ key: 'o', code: 'KeyO', ctrlKey: true }), 'Ctrl+O', os)).toBe(true)
    }
  })

  it('every registered shortcut maps to a unique chord per platform', () => {
    for (const os of ['windows', 'darwin'] as const) {
      const seen = new Map<string, string>()
      for (const c of commands) {
        if (!c.shortcut || c.scope) continue
        const k = effectiveShortcut(c.shortcut, os)
        expect(seen.get(k), `${os}: ${c.id} clashes with ${seen.get(k)}`).toBeUndefined()
        seen.set(k, c.id)
      }
    }
  })
})

describe('localizeKeys (shortcuts inside sentences)', () => {
  it('rewrites Ctrl+X hints on macOS only', () => {
    expect(localizeKeys('Close Tab (Ctrl+W)', 'darwin')).toBe('Close Tab (⌘W)')
    expect(localizeKeys('Submit (Ctrl+Enter)', 'darwin')).toBe('Submit (⌘↩)')
    expect(localizeKeys('Search (Ctrl+Shift+F)', 'darwin')).toBe('Search (⇧⌘F)')
    expect(localizeKeys('Close Tab (Ctrl+W)', 'windows')).toBe('Close Tab (Ctrl+W)')
  })
})
