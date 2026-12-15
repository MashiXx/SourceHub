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
// - Escape closes and returns focus to the trigger; Tab closes (focus moves on naturally);
// - when the menu closes while focus is inside it (item activated), focus returns to the trigger.
import { menuKeyIndex } from './roving'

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
      opts.onclose() // Tab: let the browser move focus on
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
