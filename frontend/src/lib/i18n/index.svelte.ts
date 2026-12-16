// UI translations. Usage in components: {t('changes.unstaged', { n: 3 })}.
// t() reads i18n.lang ($state), so text re-renders when the language changes.
import { messages } from './messages'
import { menuMessages } from './menu-messages'
import { errorMessages } from './error-messages'
import { localizeKeys } from '../platform'

export type Lang = 'vi' | 'en'
export const LANGS: { id: Lang; label: string }[] = [
  { id: 'vi', label: 'Tiếng Việt' },
  { id: 'en', label: 'English' },
]

export const i18n = $state<{ lang: Lang }>({ lang: 'vi' })

type Dict = Record<string, string>
const dicts: Record<Lang, Dict> = {
  vi: { ...messages.vi, ...menuMessages.vi, ...errorMessages.vi },
  en: { ...messages.en, ...menuMessages.en, ...errorMessages.en },
}

/** Translate key; {name} placeholders are replaced from params. Falls back to Vietnamese, then the key. */
export function t(key: string, params?: Record<string, string | number>): string {
  const s = dicts[i18n.lang][key] ?? dicts.vi[key] ?? key
  const out = params ? s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m)) : s
  return localizeKeys(out)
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

interface WireError {
  code: string
  params: Record<string, unknown>
  detail: string
}

/** Parses a structured backend error {"code","params","detail"}; undefined for plain text. */
function parseError(msg: string): WireError | undefined {
  if (!msg || msg[0] !== '{') return undefined
  try {
    const v = JSON.parse(msg)
    if (!v || typeof v !== 'object' || typeof v.code !== 'string' || !v.code) return undefined
    return {
      code: v.code,
      params: v.params && typeof v.params === 'object' ? v.params : {},
      detail: typeof v.detail === 'string' ? v.detail : '',
    }
  } catch {
    return undefined
  }
}

/**
 * Text for a backend error. Known errors arrive as JSON {"code","params","detail"}
 * (Go internal/apperr) and are translated via "err.<code>" (error-messages.ts)
 * with params filled in. Anything else (raw git output, "canceled") passes
 * through unchanged. An unknown code falls back to its detail, then the code.
 */
export function translateError(msg: string): string {
  const e = parseError(msg)
  if (!e) return msg
  const key = `err.${e.code}`
  if (!(key in dicts[i18n.lang]) && !(key in dicts.vi)) return e.detail || e.code
  const params: Record<string, string | number> = {}
  for (const [k, v] of Object.entries(e.params)) {
    params[k] = typeof v === 'number' || typeof v === 'string' ? v : JSON.stringify(v)
  }
  return t(key, params)
}

/** Raw detail of a structured backend error (e.g. git stderr); undefined if none or plain text. */
export function errorDetail(msg: string): string | undefined {
  return parseError(msg)?.detail || undefined
}

/** Code of a structured backend error (e.g. "ambiguous_repo"); undefined for plain text. */
export function errorCode(msg: string): string | undefined {
  return parseError(msg)?.code
}

/** Params of a structured backend error (e.g. {root} for "ambiguous_repo"); {} for plain text. */
export function errorParams(msg: string): Record<string, unknown> {
  return parseError(msg)?.params ?? {}
}
