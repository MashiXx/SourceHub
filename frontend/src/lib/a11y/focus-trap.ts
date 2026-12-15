// Modal focus management: Tab/Shift+Tab cycle inside the dialog, initial focus, and focus restoration on close.

const FOCUSABLE = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

/**
 * Index to move focus to when Tab is pressed inside a trap of `count` tabbable elements, given the
 * index of the currently focused one (-1 = focus is on the container or outside the list).
 * Returns -1 when there is nothing to focus.
 */
export function nextTrapIndex(count: number, current: number, backward: boolean): number {
  if (count <= 0) return -1
  if (current < 0) return backward ? count - 1 : 0
  return backward ? (current - 1 + count) % count : (current + 1) % count
}

/** Tabbable elements inside `root`, in DOM order (hidden ones skipped). */
export function tabbables(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter(
    (el) => el.tabIndex >= 0 && !el.closest('[inert]') && (el.offsetParent !== null || el.getClientRects().length > 0),
  )
}

export interface TrapOptions {
  /** Element (or selector inside the trap) that receives initial focus. Default: first `[data-autofocus]`, then the first tabbable, then the container. */
  initial?: HTMLElement | string | null
}

/**
 * Svelte action for modal dialogs: `<div role="dialog" use:focusTrap>`.
 * Remembers the element focused before mount and refocuses it on destroy (if it is still in the document).
 */
export function focusTrap(node: HTMLElement, opts: TrapOptions = {}) {
  const previous = document.activeElement as HTMLElement | null
  let options = opts

  function focusInitial() {
    const i = options.initial
    const el =
      (typeof i === 'string' ? node.querySelector<HTMLElement>(i) : i) ??
      node.querySelector<HTMLElement>('[data-autofocus]') ??
      tabbables(node)[0] ??
      node
    el.focus({ preventScroll: true })
  }

  function onKey(e: KeyboardEvent) {
    if (e.key !== 'Tab' || e.defaultPrevented) return
    const list = tabbables(node)
    const cur = list.indexOf(document.activeElement as HTMLElement)
    const next = nextTrapIndex(list.length, cur, e.shiftKey)
    e.preventDefault()
    ;(list[next] ?? node).focus()
  }

  // Focus that escapes the dialog (e.g. a click on the backdrop-less app behind) is pulled back.
  function onFocusIn(e: FocusEvent) {
    const t = e.target as Node | null
    if (!t || node.contains(t) || !node.isConnected) return
    // Another modal stacked on top owns focus; don't fight it.
    if (t instanceof Element && t.closest('[aria-modal="true"]')) return
    focusInitial()
  }

  // Content swapped while the dialog is open (e.g. a loading state replaced by the form):
  // if the focused element was removed, focus fell to <body> — move it to the new content.
  const mo = new MutationObserver(() => {
    const a = document.activeElement
    if (node.isConnected && (!a || a === document.body || !a.isConnected)) focusInitial()
  })
  mo.observe(node, { childList: true, subtree: true })

  node.addEventListener('keydown', onKey)
  document.addEventListener('focusin', onFocusIn)
  queueMicrotask(focusInitial)

  return {
    update(o: TrapOptions) {
      options = o
    },
    destroy() {
      mo.disconnect()
      node.removeEventListener('keydown', onKey)
      document.removeEventListener('focusin', onFocusIn)
      // Restore after the DOM settles; skip if something else already took focus deliberately.
      queueMicrotask(() => {
        const active = document.activeElement
        if (previous && previous.isConnected && (!active || active === document.body || !active.isConnected)) {
          previous.focus({ preventScroll: true })
        }
      })
    },
  }
}
