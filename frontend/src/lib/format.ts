import type { ChangeKind } from './api'
import { i18n, t, tn } from './i18n/index.svelte'

/** Localized relative time ("5 minutes ago", "yesterday", or a date). unixSec and now are seconds. */
export function relativeTime(unixSec: number, now: number = Date.now() / 1000): string {
  const d = now - unixSec
  if (d < 60) return t('time.justNow')
  if (d < 3600) return tn('time.minutesAgo', Math.floor(d / 60))
  const then = new Date(unixSec * 1000)
  const today = new Date(now * 1000)
  const startOfToday = new Date(today.getFullYear(), today.getMonth(), today.getDate()).getTime() / 1000
  if (unixSec >= startOfToday) return tn('time.hoursAgo', Math.floor(d / 3600))
  if (unixSec >= startOfToday - 86400) return t('time.yesterday')
  return fullDate(then)
}

/** DD/MM/YYYY (Vietnamese) or MM/DD/YYYY (English). */
export function fullDate(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  const day = p(d.getDate())
  const month = p(d.getMonth() + 1)
  return i18n.lang === 'en' ? `${month}/${day}/${d.getFullYear()}` : `${day}/${month}/${d.getFullYear()}`
}

export function fullDateTime(unixSec: number): string {
  const d = new Date(unixSec * 1000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${fullDate(d)} ${p(d.getHours())}:${p(d.getMinutes())}`
}

const letters: Record<ChangeKind, string> = {
  modified: 'M', added: 'A', deleted: 'D', renamed: 'R', copied: 'C', typechange: 'T', untracked: '?', conflicted: '!',
}
export function changeLetter(k: ChangeKind | string): string {
  return letters[k as ChangeKind] ?? '?'
}

/** CSS color var for a change kind. */
export function changeColor(k: ChangeKind | string): string {
  switch (k) {
    case 'added': return 'var(--added)'
    case 'deleted': return 'var(--deleted)'
    case 'renamed': case 'copied': return 'var(--renamed)'
    case 'untracked': return 'var(--untracked)'
    case 'conflicted': return 'var(--conflict)'
    default: return 'var(--modified)'
  }
}

export function baseName(p: string): string {
  const i = p.lastIndexOf('/')
  return i < 0 ? p : p.slice(i + 1)
}
export function dirName(p: string): string {
  const i = p.lastIndexOf('/')
  return i < 0 ? '' : p.slice(0, i)
}
