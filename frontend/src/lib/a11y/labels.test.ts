import { afterEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n/index.svelte'
import { commitOptionId, diffStatsText, fileAccessibleName, fnv1a, statusWord } from './labels'

afterEach(() => {
  i18n.lang = 'vi'
})

describe('fileAccessibleName', () => {
  it('includes the name, status and folder (English)', () => {
    i18n.lang = 'en'
    expect(fileAccessibleName({ path: 'internal/app/app.go', kind: 'modified' })).toBe('app.go, modified, in internal/app')
    expect(fileAccessibleName({ path: 'go.sum', kind: 'untracked' })).toBe('go.sum, untracked')
    expect(fileAccessibleName({ path: 'a/b.txt', kind: 'conflicted' })).toBe('b.txt, conflicted, in a')
  })
  it('names the rename / copy source by full path', () => {
    i18n.lang = 'en'
    expect(fileAccessibleName({ path: 'src/new.ts', kind: 'renamed', oldPath: 'lib/old.ts' })).toBe(
      'new.ts, renamed, in src, renamed from lib/old.ts',
    )
    expect(fileAccessibleName({ path: 'b.ts', kind: 'copied', oldPath: 'a.ts' })).toBe('b.ts, copied, copied from a.ts')
  })
  it('appends a problem note', () => {
    i18n.lang = 'en'
    expect(fileAccessibleName({ path: 'x', kind: 'added' }, 'Problem')).toBe('x, added, Problem')
  })
  it('is localized (Vietnamese)', () => {
    i18n.lang = 'vi'
    expect(fileAccessibleName({ path: 'thư mục/tệp mới.txt', kind: 'untracked' })).toBe('tệp mới.txt, chưa theo dõi, trong thư mục')
    expect(fileAccessibleName({ path: 'a/n.ts', kind: 'renamed', oldPath: 'o.ts' })).toBe('n.ts, đã đổi tên, trong a, đổi tên từ o.ts')
  })
  it('has a word for every status in both languages', () => {
    for (const lang of ['vi', 'en'] as const) {
      i18n.lang = lang
      for (const k of ['modified', 'added', 'deleted', 'renamed', 'copied', 'typechange', 'untracked', 'conflicted', 'weird'])
        expect(statusWord(k)).not.toMatch(/^fileStatus\./)
    }
  })
})

describe('commitOptionId', () => {
  it('differs for repos whose ids have the same length', () => {
    const h = 'abc123'
    expect(commitOptionId('d:/repo/aaaa', h)).not.toBe(commitOptionId('d:/repo/bbbb', h))
  })
  it('is stable and selector-safe', () => {
    const id = commitOptionId('D:\\some path\\tiếng việt', 'deadbeef')
    expect(id).toBe(commitOptionId('D:\\some path\\tiếng việt', 'deadbeef'))
    expect(id).toMatch(/^commit-[0-9a-f]{8}-deadbeef$/)
    expect(commitOptionId('r', 'r12:x')).toMatch(/^[A-Za-z0-9_-]+$/)
  })
  it('scope namespaces ids per view instance', () => {
    expect(commitOptionId('r', 'abc', 'v1')).not.toBe(commitOptionId('r', 'abc', 'v2'))
    expect(commitOptionId('r', 'abc', 'v:1')).toMatch(/^[A-Za-z0-9_-]+$/)
    expect(commitOptionId('r', 'abc')).toBe(commitOptionId('r', 'abc', ''))
  })
  it('fnv1a matches the reference vectors', () => {
    expect(fnv1a('')).toBe('811c9dc5')
    expect(fnv1a('a')).toBe('e40c292c')
    expect(fnv1a('foobar')).toBe('bf9cf968')
  })
})

describe('diffStatsText', () => {
  it('counts additions and deletions with singular forms', () => {
    i18n.lang = 'en'
    expect(diffStatsText(12, 3)).toBe('12 additions, 3 deletions')
    expect(diffStatsText(1, 1)).toBe('1 addition, 1 deletion')
    i18n.lang = 'vi'
    expect(diffStatsText(2, 0)).toBe('2 dòng thêm, 0 dòng xóa')
  })
})
