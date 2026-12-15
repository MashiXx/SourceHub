import { describe, expect, it } from 'vitest'
import { changeLetter, relativeTime, baseName, dirName } from './format'

describe('relativeTime', () => {
  const now = new Date(2026, 11, 15, 15, 0, 0).getTime() / 1000
  it('just now', () => expect(relativeTime(now - 30, now)).toBe('vừa xong'))
  it('minutes', () => expect(relativeTime(now - 300, now)).toBe('5 phút trước'))
  it('hours', () => expect(relativeTime(now - 3 * 3600, now)).toBe('3 giờ trước'))
  it('yesterday', () => expect(relativeTime(now - 20 * 3600, now)).toBe('hôm qua'))
  it('date', () => expect(relativeTime(now - 10 * 86400, now)).toBe('05/12/2026'))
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
