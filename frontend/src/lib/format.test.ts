import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { changeLetter, relativeTime, baseName, dirName, fullDateTime } from './format'
import { i18n } from './i18n/index.svelte'

// These tests were written against Vietnamese; the app now starts in English.
beforeEach(() => {
  i18n.lang = 'vi'
})
afterEach(() => {
  i18n.lang = 'vi'
})

describe('relativeTime (vi)', () => {
  const now = new Date(2026, 11, 15, 15, 0, 0).getTime() / 1000
  it('just now', () => expect(relativeTime(now - 30, now)).toBe('vừa xong'))
  it('minutes', () => expect(relativeTime(now - 300, now)).toBe('5 phút trước'))
  it('one minute', () => expect(relativeTime(now - 61, now)).toBe('1 phút trước'))
  it('hours', () => expect(relativeTime(now - 3 * 3600, now)).toBe('3 giờ trước'))
  it('yesterday', () => expect(relativeTime(now - 20 * 3600, now)).toBe('hôm qua'))
  it('date', () => expect(relativeTime(now - 10 * 86400, now)).toBe('05/12/2026'))
})

describe('relativeTime (en)', () => {
  const now = new Date(2026, 11, 15, 15, 0, 0).getTime() / 1000
  const en = () => (i18n.lang = 'en')
  it('just now', () => { en(); expect(relativeTime(now - 30, now)).toBe('just now') })
  it('minutes', () => { en(); expect(relativeTime(now - 300, now)).toBe('5 minutes ago') })
  it('one minute', () => { en(); expect(relativeTime(now - 61, now)).toBe('1 minute ago') })
  it('hours', () => { en(); expect(relativeTime(now - 3 * 3600, now)).toBe('3 hours ago') })
  it('one hour', () => { en(); expect(relativeTime(now - 3600, now)).toBe('1 hour ago') })
  it('yesterday', () => { en(); expect(relativeTime(now - 20 * 3600, now)).toBe('yesterday') })
  it('date is MM/DD/YYYY', () => { en(); expect(relativeTime(now - 10 * 86400, now)).toBe('12/05/2026') })
})

describe('fullDateTime', () => {
  const ts = new Date(2026, 2, 7, 9, 5, 0).getTime() / 1000
  it('vi', () => expect(fullDateTime(ts)).toBe('07/03/2026 09:05'))
  it('en', () => {
    i18n.lang = 'en'
    expect(fullDateTime(ts)).toBe('03/07/2026 09:05')
  })
})

describe('changeLetter', () => {
  it('maps kinds', () => {
    expect(changeLetter('untracked')).toBe('?')
    expect(changeLetter('modified')).toBe('M')
    expect(changeLetter('conflicted')).toBe('!')
  })
})

describe('paths', () => {
  it('splits', () => {
    expect(baseName('thư mục/tệp.txt')).toBe('tệp.txt')
    expect(dirName('thư mục/tệp.txt')).toBe('thư mục')
    expect(dirName('a.txt')).toBe('')
  })
})
