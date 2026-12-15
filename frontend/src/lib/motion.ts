// Motion system: Svelte transitions driven by the --dur-* tokens in app.css.
// Everything collapses to 0 ms when the OS asks for reduced motion, and nothing runs longer than
// MAX_MS so the UI never feels sluggish.
import { cubicOut } from 'svelte/easing'
import type { TransitionConfig } from 'svelte/transition'

export type Speed = 'fast' | 'base' | 'slow'

/** Fallbacks (match app.css) for when the stylesheet is not available, e.g. in unit tests. */
export const DEFAULT_MS: Record<Speed, number> = { fast: 120, base: 180, slow: 240 }
export const MAX_MS = 250
const TOKEN: Record<Speed, string> = { fast: '--dur-fast', base: '--dur', slow: '--dur-slow' }

/** Parses a CSS time ("120ms", "0.2s", " 90 ms") into milliseconds; NaN when unparsable. */
export function parseTime(v: string | null | undefined): number {
  const m = /^\s*(-?\d*\.?\d+)\s*(ms|s)\s*$/i.exec(v ?? '')
  if (!m) return NaN
  return Number(m[1]) * (m[2].toLowerCase() === 's' ? 1000 : 1)
}

/**
 * Duration for `speed`: 0 under reduced motion, otherwise the token value (falling back to the
 * default when missing/invalid), clamped to [0, MAX_MS].
 */
export function resolveDuration(speed: Speed, tokenValue: string | null | undefined, reduced: boolean): number {
  if (reduced) return 0
  const ms = parseTime(tokenValue)
  const v = Number.isFinite(ms) ? ms : DEFAULT_MS[speed]
  return Math.min(MAX_MS, Math.max(0, v))
}

export function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}

function token(name: string): string {
  if (typeof document === 'undefined') return ''
  return getComputedStyle(document.documentElement).getPropertyValue(name)
}

/** Current duration in ms for `speed` (reads the CSS token each call so theme/OS changes apply). */
export function dur(speed: Speed = 'base'): number {
  return resolveDuration(speed, token(TOKEN[speed]), prefersReducedMotion())
}

// ---- Transitions (use with in:/out:/transition:) ----

/** Plain opacity fade. */
export function fadeT(_node: Element, { speed = 'fast' as Speed } = {}): TransitionConfig {
  return { duration: dur(speed), easing: cubicOut, css: (t) => `opacity:${t}` }
}

/** Menus/popovers: fade + small slide (from `y` px) + scale from 0.98. */
export function popT(_node: Element, { y = -4, speed = 'fast' as Speed } = {}): TransitionConfig {
  return {
    duration: dur(speed),
    easing: cubicOut,
    css: (t, u) => `opacity:${t}; transform: translateY(${u * y}px) scale(${0.98 + 0.02 * t})`,
  }
}

/** Dialog panel: fade + scale 0.97 -> 1. */
export function dialogT(_node: Element, { speed = 'base' as Speed } = {}): TransitionConfig {
  return {
    duration: dur(speed),
    easing: cubicOut,
    css: (t) => `opacity:${t}; transform: scale(${0.97 + 0.03 * t})`,
  }
}

/** Toasts: slide in from the right edge + fade. */
export function toastT(_node: Element, { x = 24, speed = 'base' as Speed } = {}): TransitionConfig {
  return {
    duration: dur(speed),
    easing: cubicOut,
    css: (t, u) => `opacity:${t}; transform: translateX(${u * x}px)`,
  }
}

/** Height collapse/expand (sidebar tree). Like svelte's `slide`, but on our duration scale. */
export function slideT(node: Element, { speed = 'fast' as Speed } = {}): TransitionConfig {
  const h = (node as HTMLElement).offsetHeight
  return {
    duration: dur(speed),
    easing: cubicOut,
    css: (t) => `overflow:hidden; opacity:${Math.min(1, t * 1.5)}; height:${t * h}px`,
  }
}

/** Width/opacity grow for newly opened tabs. */
export function growT(node: Element, { speed = 'base' as Speed } = {}): TransitionConfig {
  const w = (node as HTMLElement).offsetWidth
  return {
    duration: dur(speed),
    easing: cubicOut,
    css: (t) => `overflow:hidden; opacity:${t}; max-width:${t * w}px; min-width:0`,
  }
}

/** Duration for `animate:flip` (toast reflow). */
export const flipOpts = () => ({ duration: dur('base'), easing: cubicOut })
