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

/** Locale tag for Intl/date formatting. */
export function locale(): string {
  return i18n.lang === 'en' ? 'en-US' : 'vi-VN'
}

/** Set the language in the UI only (persisting is done by the caller via api.setLanguage). */
export function applyLanguage(lang: Lang) {
  i18n.lang = lang === 'en' ? 'en' : 'vi'
  document.documentElement.lang = i18n.lang
}

/**
 * Backend errors arrive as Vietnamese text. In English mode, translate known
 * messages (exact or prefix match from backend-messages.ts); unknown text
 * (e.g. raw git output, which is English already) passes through unchanged.
 */
export function translateError(msg: string): string {
  if (i18n.lang === 'vi' || !msg) return msg
  const exact = backendMessages[msg]
  if (exact) return exact
  for (const [vi, en] of Object.entries(backendMessages)) {
    if (vi.endsWith('…') && msg.startsWith(vi.slice(0, -1))) return en.replace('…', '') + msg.slice(vi.length - 1)
  }
  return msg
}
