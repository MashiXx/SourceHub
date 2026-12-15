import { afterEach, describe, expect, it } from 'vitest'
import { i18n, t, tn, translateError } from './index.svelte'
import { backendMessages } from './backend-messages'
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

describe('translateError', () => {
  afterEach(() => {
    i18n.lang = 'vi'
  })
  it('exact matches', () => {
    i18n.lang = 'en'
    expect(translateError('repo chưa mở')).toBe('Repository is not open')
    expect(translateError('Nhánh hiện tại chưa theo dõi nhánh remote nào')).toBe("The current branch isn't tracking a remote branch")
    expect(translateError('đã hủy')).toBe('Canceled')
  })
  it('prefix matches keep the variable tail', () => {
    i18n.lang = 'en'
    expect(translateError('loại repo không hợp lệ: "hg"')).toBe('Invalid repository type: "hg"')
    expect(translateError('không tìm thấy commit abc123')).toBe('Commit not found: abc123')
    expect(
      translateError('không tìm thấy git. Hãy cài Git ≥ 2.30 từ https://git-scm.com/download/win: exec: "git": not found'),
    ).toBe('Git was not found. Install Git 2.30 or later from https://git-scm.com/download/win: exec: "git": not found')
  })
  it('placeholder patterns handle variables in the middle', () => {
    i18n.lang = 'en'
    expect(translateError("không thể hủy: 'a b/c.txt' là một repo Git lồng bên trong")).toBe(
      "Can't discard: 'a b/c.txt' is a nested Git repository",
    )
    expect(translateError("không thể hủy: 'x' không còn là tệp chưa theo dõi — hãy làm mới")).toBe(
      "Can't discard: 'x' is no longer untracked — refresh and try again",
    )
    expect(translateError('lệnh thất bại (mã 128): git push origin')).toBe('Command failed (exit code 128): git push origin')
    expect(translateError('không đọc được lịch sử commit (3 trường)')).toBe("Couldn't read the commit history (3 fields)")
  })
  it('leaves Vietnamese untouched in vi', () => {
    i18n.lang = 'vi'
    expect(translateError("không thể hủy: 'x' là một repo Git lồng bên trong")).toBe("không thể hủy: 'x' là một repo Git lồng bên trong")
  })
  it('every backend message has a non-empty English translation', () => {
    for (const [vi, en] of Object.entries(backendMessages)) {
      expect(en, vi).toBeTruthy()
      expect(vi.endsWith('…')).toBe(en.endsWith('…'))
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
