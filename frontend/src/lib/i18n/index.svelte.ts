// UI translations. Usage in components: {t('changes.unstaged', { n: 3 })}.
// t() reads i18n.lang ($state), so text re-renders when the language changes.
import { messages } from './messages'
import { menuMessages } from './menu-messages'
import { backendMessages } from './backend-messages'

export type Lang = 'vi' | 'en'
export const LANGS: { id: Lang; label: string }[] = [
  { id: 'vi', label: 'Tiếng Việt' },
  { id: 'en', label: 'English' },
]

export const i18n = $state<{ lang: Lang }>({ lang: 'vi' })

type Dict = Record<string, string>
const dicts: Record<Lang, Dict> = {
  vi: { ...messages.vi, ...menuMessages.vi },
  en: { ...messages.en, ...menuMessages.en },
}

/** Translate key; {name} placeholders are replaced from params. Falls back to Vietnamese, then the key. */
export function t(key: string, params?: Record<string, string | number>): string {
  const s = dicts[i18n.lang][key] ?? dicts.vi[key] ?? key
  return params ? s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m)) : s
}

/**
 * Count-aware translate: uses "<key>.one" when n === 1 (if defined), else "<key>".
 * {n} in the text is replaced by the count.
 */
export function tn(key: string, n: number, params?: Record<string, string | number>): string {
  const one = `${key}.one`
  const k = n === 1 && (one in dicts[i18n.lang] || one in dicts.vi) ? one : key
  return t(k, { n, ...params })
}

/** Locale tag for Intl/date formatting. */
export function locale(): string {
  return i18n.lang === 'en' ? 'en-US' : 'vi-VN'
}

/** Set the language in the UI only (persisting is done by the caller via api.setLanguage). */
export function applyLanguage(lang: Lang) {
  i18n.lang = lang === 'en' ? 'en' : 'vi'
  document.documentElement.lang = i18n.lang
}

// Backend keys with {0}, {1}… placeholders: compiled once into anchored regexes.
const escapeRe = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const patterns = Object.entries(backendMessages)
  .filter(([vi]) => /\{\d\}/.test(vi))
  .map(([vi, en]) => {
    const names: string[] = []
    const src = vi
      .split(/(\{\d\})/)
      .map((part) => {
        const m = /^\{(\d)\}$/.exec(part)
        if (!m) return escapeRe(part)
        names.push(m[1])
        return '([\\s\\S]*?)'
      })
      .join('')
    return { re: new RegExp(`^${src}$`), names, en }
  })

/**
 * Backend errors arrive as Vietnamese text. In English mode, translate known
 * messages from backend-messages.ts: exact match, then {0}-placeholder patterns,
 * then "…" prefix match. Unknown text (e.g. raw git output, already English)
 * passes through unchanged.
 */
export function translateError(msg: string): string {
  if (i18n.lang === 'vi' || !msg) return msg
  const exact = backendMessages[msg]
  if (exact) return exact
  for (const p of patterns) {
    const m = p.re.exec(msg)
    if (m) return p.en.replace(/\{(\d)\}/g, (all, k) => (p.names.includes(k) ? m[p.names.indexOf(k) + 1] : all))
  }
  for (const [vi, en] of Object.entries(backendMessages)) {
    if (vi.endsWith('…') && msg.startsWith(vi.slice(0, -1))) return en.replace('…', '') + msg.slice(vi.length - 1)
  }
  return msg
}
