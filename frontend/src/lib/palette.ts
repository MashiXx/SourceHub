// Command palette model: which registry commands it offers and the recent-first memory.
// Pure and storage-injected so it is unit-tested without a DOM.
import type { Command } from './commands'

/** How many recently run commands the palette remembers. */
export const RECENT_MAX = 8
export const RECENT_KEY = 'sh.paletteRecent'

/** `id` moved to the front of `list` (deduplicated, capped). */
export function touchRecent(list: string[], id: string, max = RECENT_MAX): string[] {
  return [id, ...list.filter((x) => x !== id)].slice(0, max)
}

export function loadRecent(storage: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): string[] {
  try {
    const v = JSON.parse(storage?.getItem(RECENT_KEY) ?? '[]')
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string').slice(0, RECENT_MAX) : []
  } catch {
    return []
  }
}

export function saveRecent(list: string[], storage: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage) {
  try {
    storage?.setItem(RECENT_KEY, JSON.stringify(list))
  } catch {
    /* storage unavailable: recency is a convenience only */
  }
}

/**
 * Never listed: the palette's own opener, and View ▸ Layout ▸ Restore Default (the same action as
 * View ▸ Panels ▸ Reset to Default Layout, whose label says what it resets on its own).
 */
const SELF = new Set(['palette.open', 'view.layout.reset'])

/**
 * Registry commands the palette offers: enabled ones only. Left out:
 *  - scoped commands (diff selection / hunk keys): they act on the focused diff, which the
 *    modal palette takes focus away from, so running them from here would be wrong;
 *  - native edit commands (Cut/Copy/Paste…): they act on the element focused before the menu;
 *  - the palette's own opener (and one duplicate, see SELF).
 */
export function paletteCommands(all: Command[]): Command[] {
  return all.filter((c) => !c.scope && !c.native && !SELF.has(c.id) && (!c.enabled || c.enabled()))
}
