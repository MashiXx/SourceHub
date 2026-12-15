import { describe, expect, it } from 'vitest'
import { i18n, t, translateError } from './index.svelte'
import { messages } from './messages'
import { menuMessages } from './menu-messages'

describe('i18n', () => {
  it('falls back to key', () => {
    i18n.lang = 'en'
    expect(t('no.such.key')).toBe('no.such.key')
  })
  it('passes unknown backend text through', () => {
    i18n.lang = 'en'
    expect(translateError('fatal: something')).toBe('fatal: something')
    i18n.lang = 'vi'
    expect(translateError('repo chưa mở')).toBe('repo chưa mở')
  })
  it('vi and en dictionaries have the same keys', () => {
    for (const d of [messages, menuMessages]) {
      const vi = Object.keys(d.vi).sort()
      const en = Object.keys(d.en).sort()
      expect(en).toEqual(vi)
    }
  })
})
