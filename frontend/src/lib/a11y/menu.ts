// Shared popup-menu keyboard behaviour (WAI-ARIA menu button pattern), used by the toolbar
// operation menus and the theme menu. The menu bar keeps its own path-based navigation but
// shares the same roving helpers (roving.ts).
//
//   <button bind:this={trigger} aria-haspopup="menu" aria-expanded={open} …>
//   {#if open}<div role="menu" use:popupMenu={{ trigger, onclose: () => (open = false) }}>…</div>{/if}
//
// - initial focus: the checked item (menuitemradio/checkbox) or else the first enabled item;
// - ArrowDown/ArrowUp (wrapping), Home/End move focus; disabled items are skipped;
// - Enter/Space activate the focused item;
// - Escape closes and returns focus to the trigger; Tab / Shift+Tab close and move focus explicitly to
//   the tabbable control after / before the trigger (the focused item is being removed, so the
//   browser's own Tab movement from it is unreliable);
// - when the menu closes while focus is inside it (item activated), focus returns to the trigger.
import { menuKeyIndex } from './roving'
import { tabbables } from './focus-trap'

export interface MenuItemState {
  checked?: boolean
  disabled?: boolean
}

/** Index to focus when a menu opens: the first checked enabled item, else the first enabled one (-1 if none). */
export function initialMenuIndex(items: readonly MenuItemState[]): number {
  const checked = items.findIndex((it) => it.checked && !it.disabled)
  if (checked >= 0) return checked
  return items.findIndex((it) => !it.disabled)
}

export type MenuKeyAction = { type: 'focus'; index: number } | { type: 'activate' } | { type: 'close'; refocus: boolean } | null

/** What a key does inside an open popup menu with `count` items, `cur` focused. */
export function menuKeyAction(key: string, count: number, cur: number, enabled?: (i: number) => boolean): MenuKeyAction {
  const next = menuKeyIndex(key, count, cur, enabled)
  if (next !== null) return next >= 0 ? { type: 'focus', index: next } : null
  switch (key) {
    case 'Enter':
    case ' ':
      return cur >= 0 ? { type: 'activate' } : null
    case 'Escape':
      return { type: 'close', refocus: true }
    case 'Tab':
      return { type: 'close', refocus: false }
    default:
      return null
  }
}

// Node.compareDocumentPosition bits (literal so this module also loads outside a browser).
const PRECEDING = 2
const FOLLOWING = 4
const CONTAINED_BY = 16

/**
 * The element Tab (or Shift+Tab when `backward`) reaches from `anchor` in document order, among
 * `list` (tabbable elements in DOM order). Elements inside `anchor` are skipped when moving
 * forward, so a container anchor (menu bar, list) is left as a whole. Null when there is none.
 */
export function adjacentTabbable<T extends Pick<Node, 'compareDocumentPosition'>>(
  list: readonly T[],
  anchor: Pick<Node, 'compareDocumentPosition'>,
  backward: boolean,
): T | null {
  if (backward) {
    for (let i = list.length - 1; i >= 0; i--) {
      const pos = anchor.compareDocumentPosition(list[i] as unknown as Node)
      if (pos & PRECEDING) return list[i]
    }
    return null
  }
  for (const el of list) {
    const pos = anchor.compareDocumentPosition(el as unknown as Node)
    if (pos & FOLLOWING && !(pos & CONTAINED_BY)) return el
  }
  return null
}

/**
 * Moves focus to the control after (`backward`: before) `anchor` in the page's tab order,
 * ignoring everything inside `exclude` (the closing menu). Returns false when nothing was found.
 */
export function focusAdjacent(anchor: HTMLElement, backward: boolean, exclude?: HTMLElement | null): boolean {
  const scope = (anchor.closest('[aria-modal="true"]') as HTMLElement | null) ?? document.body
  const list = tabbables(scope).filter((el) => el !== anchor && !(exclude && exclude.contains(el)))
  const el = adjacentTabbable(list, anchor, backward)
  if (!el) return false
  el.focus()
  return true
}

export interface PopupMenuOptions {
  /** Button that opened the menu (focus returns here). */
  trigger?: HTMLElement | null
  /** Close the menu (the caller unmounts it). */
  onclose: () => void
}

const ITEM_SELECTOR = '[role="menuitem"],[role="menuitemradio"],[role="menuitemcheckbox"]'

function menuItems(node: HTMLElement): HTMLElement[] {
  return [...node.querySelectorAll<HTMLElement>(ITEM_SELECTOR)]
}

const isDisabled = (el: HTMLElement) => el.getAttribute('aria-disabled') === 'true' || (el as HTMLButtonElement).disabled

/** Svelte action for an element with role="menu" (see the header comment). */
export function popupMenu(node: HTMLElement, options: PopupMenuOptions) {
  let opts = options
  for (const el of menuItems(node)) el.tabIndex = -1
  const items = menuItems(node)
  const start = initialMenuIndex(items.map((el) => ({ checked: el.getAttribute('aria-checked') === 'true', disabled: isDisabled(el) })))
  // Focus after the opening click/keypress has finished.
  queueMicrotask(() => {
    if (node.isConnected) (items[start] ?? node).focus()
  })

  function onKey(e: KeyboardEvent) {
    const list = menuItems(node)
    const cur = list.indexOf(document.activeElement as HTMLElement)
    const a = menuKeyAction(e.key, list.length, cur, (i) => !isDisabled(list[i]))
    if (!a) return
    if (a.type === 'close' && !a.refocus) {
      // Tab / Shift+Tab: leave the menu as if the key had been pressed on the trigger.
      e.preventDefault()
      e.stopPropagation()
      const trigger = opts.trigger
      const moved = trigger?.isConnected ? focusAdjacent(trigger, e.shiftKey, node) : false
      if (!moved) trigger?.focus()
      opts.onclose()
      return
    }
    // A focused <button> activates natively on Enter/Space (handling it here too would double-click).
    if (a.type === 'activate' && list[cur].tagName === 'BUTTON') return
    e.preventDefault()
    e.stopPropagation()
    if (a.type === 'focus') list[a.index].focus()
    else if (a.type === 'activate') list[cur].click()
    else {
      opts.onclose()
      opts.trigger?.focus()
    }
  }

  function onPointerOver(e: PointerEvent) {
    // Hover moves the roving focus, like native menus.
    const el = (e.target as Element | null)?.closest?.(ITEM_SELECTOR) as HTMLElement | null
    if (el && node.contains(el) && !isDisabled(el) && document.activeElement !== el) el.focus()
  }

  if (!node.hasAttribute('tabindex')) node.tabIndex = -1
  node.addEventListener('keydown', onKey)
  node.addEventListener('pointerover', onPointerOver)
  return {
    update(o: PopupMenuOptions) {
      opts = o
    },
    destroy() {
      node.removeEventListener('keydown', onKey)
      node.removeEventListener('pointerover', onPointerOver)
      // Closed by activation/outside click while focus was inside: don't strand focus on <body>.
      const ae = document.activeElement
      if (opts.trigger?.isConnected && (!ae || ae === document.body || node.contains(ae))) opts.trigger.focus()
    },
  }
}
