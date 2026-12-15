import { afterEach, describe, expect, it } from 'vitest'
import { errorCode, errorDetail, errorParams, i18n, t, tn, translateError } from './index.svelte'
import { errorMessages } from './error-messages'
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
    expect(translateError('canceled')).toBe('canceled')
    expect(translateError('')).toBe('')
    i18n.lang = 'vi'
    expect(translateError('{not json')).toBe('{not json')
  })
  it('vi and en dictionaries have the same keys', () => {
    for (const d of [messages, menuMessages, errorMessages]) {
      const vi = Object.keys(d.vi).sort()
      const en = Object.keys(d.en).sort()
      expect(en).toEqual(vi)
    }
  })
  it('t substitutes params and follows the language', () => {
    i18n.lang = 'vi'
    expect(t('tabs.closeNamed', { name: 'x' })).toBe('Đóng tab x')
    i18n.lang = 'en'
    expect(t('tabs.closeNamed', { name: 'x' })).toBe('Close tab x')
  })
  it('tn picks the singular form in English', () => {
    i18n.lang = 'en'
    expect(tn('changes.discardMessage', 1)).toBe("Discard changes to 1 file? This can't be undone.")
    expect(tn('changes.discardMessage', 3)).toBe("Discard changes to 3 files? This can't be undone.")
    i18n.lang = 'vi'
    expect(tn('changes.discardMessage', 1)).toBe('Hủy thay đổi của 1 tệp? Không thể hoàn tác.')
  })
})

const wire = (code: string, params: Record<string, unknown> = {}, detail = '') => JSON.stringify({ code, params, detail })

describe('translateError', () => {
  afterEach(() => {
    i18n.lang = 'vi'
  })
  it('translates codes in both languages', () => {
    i18n.lang = 'en'
    expect(translateError(wire('repo_not_open'))).toBe('Repository is not open')
    expect(translateError(wire('no_upstream'))).toBe("The current branch isn't tracking a remote branch")
    i18n.lang = 'vi'
    expect(translateError(wire('repo_not_open'))).toBe('Repo chưa được mở')
  })
  it('fills params, including numbers', () => {
    i18n.lang = 'en'
    expect(translateError(wire('discard_nested_repo', { path: 'a b/c' }))).toBe("Can't discard: 'a b/c' is a nested repository")
    expect(translateError(wire('command_failed', { exitCode: 128, command: 'git push origin' }))).toBe(
      'Command failed (exit code 128): git push origin',
    )
    expect(translateError(wire('ambiguous_repo', { root: 'D:\\x' }))).toBe('D:\\x contains both Git and SVN')
  })
  it('keeps the detail out of the message and exposes it separately', () => {
    i18n.lang = 'en'
    const msg = wire('git_not_found', {}, 'exec: "git": executable file not found')
    expect(translateError(msg)).toBe('Git was not found. Install Git 2.30 or later from https://git-scm.com/download/win')
    expect(errorDetail(msg)).toBe('exec: "git": executable file not found')
    expect(errorDetail(wire('no_remote'))).toBeUndefined()
    expect(errorDetail('fatal: raw git')).toBeUndefined()
  })
  it('unknown codes fall back to detail, then the code', () => {
    expect(translateError(wire('brand_new_code', {}, 'raw text'))).toBe('raw text')
    expect(translateError(wire('brand_new_code'))).toBe('brand_new_code')
  })
  it('exposes code and params', () => {
    const msg = wire('ambiguous_repo', { root: 'C:\\r' })
    expect(errorCode(msg)).toBe('ambiguous_repo')
    expect(errorParams(msg)).toEqual({ root: 'C:\\r' })
    expect(errorCode('ambiguous:C:\\r')).toBeUndefined()
    expect(errorParams('plain')).toEqual({})
  })
  it('every error message has a non-empty translation with the same placeholders', () => {
    for (const [k, vi] of Object.entries(errorMessages.vi)) {
      const en = errorMessages.en[k]
      expect(en, k).toBeTruthy()
      const ph = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
      expect(ph(en), k).toEqual(ph(vi))
    }
  })
})

// Files owned by the title bar/menu agent are skipped.
const FOREIGN = /(^|\/)((App|AppLogo|TitleBar|MenuBar|Menu\w*|ShortcutsDialog|AboutDialog)\.svelte|commands\.ts)$/
const VI = /[àáảãạăắằẳẵặâấầẩẫậèéẻẽẹêếềểễệìíỉĩịòóỏõọôốồổỗộơớờởỡợùúủũụưứừửữựỳýỷỹỵđ]/i

// Raw sources of every .svelte file and top-level UI module under src/ (paths relative to this file).
const sources = import.meta.glob(['../../**/*.svelte', '../*.ts', '!../*.test.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>

describe('no hard-coded Vietnamese in UI files', () => {
  it('owned .svelte files and UI modules use t()', () => {
    const files = Object.keys(sources).filter((f) => !FOREIGN.test(f))
    expect(files.length).toBeGreaterThan(10)
    const offenders: string[] = []
    for (const f of files) {
      const text = sources[f].replace(/<!--[\s\S]*?-->/g, '').replace(/\/\*[\s\S]*?\*\//g, '')
      text.split('\n').forEach((line, i) => {
        const code = line.replace(/(^|[^:])\/\/.*$/, '$1')
        if (VI.test(code)) offenders.push(`${f}:${i + 1}: ${line.trim()}`)
      })
    }
    expect(offenders).toEqual([])
  })
})
