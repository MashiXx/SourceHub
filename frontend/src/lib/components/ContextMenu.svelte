<script lang="ts" module>
  export interface ContextMenuItem {
    label: string
    run: () => void
    danger?: boolean
    disabled?: boolean
    /** Draw a separator line above this item. */
    separator?: boolean
  }
</script>

<script lang="ts">
  // Generic popup context menu at a screen position. Keyboard: arrows/Home/End move, Enter/Space
  // activate, Esc / Tab close (focus returns to `returnFocus`). Closes on outside click, blur and resize.
  import { tick, untrack } from 'svelte'
  import { fadeT, popT } from '../motion'
  import { popupMenu } from '../a11y/menu'

  let {
    x,
    y,
    items,
    label,
    returnFocus = null,
    onclose,
  }: {
    x: number
    y: number
    items: ContextMenuItem[]
    label: string
    /** Element to focus when the menu closes via keyboard. */
    returnFocus?: HTMLElement | null
    onclose: () => void
  } = $props()

  // Read once: the parent clears its state when the menu closes, and the props would then be gone mid-close.
  const opener = untrack(() => returnFocus)
  let el = $state<HTMLDivElement>()
  let pos = $state({ x: 0, y: 0 })
  $effect.pre(() => {
    pos = { x, y }
  })

  // Keep the popover inside the window once it has been measured.
  $effect(() => {
    if (!el) return
    tick().then(() => {
      if (!el) return
      const r = el.getBoundingClientRect()
      pos = {
        x: Math.max(4, Math.min(x, window.innerWidth - r.width - 4)),
        y: Math.max(4, Math.min(y, window.innerHeight - r.height - 4)),
      }
    })
  })

  $effect(() => {
    const close = (e: Event) => {
      if (e.type === 'pointerdown' && el?.contains(e.target as Node)) return
      onclose()
    }
    // Registered after the opening event has finished, so it can't close the menu at once.
    const timer = setTimeout(() => {
      window.addEventListener('pointerdown', close, true)
      window.addEventListener('blur', close)
      window.addEventListener('resize', close)
    })
    return () => {
      clearTimeout(timer)
      window.removeEventListener('pointerdown', close, true)
      window.removeEventListener('blur', close)
      window.removeEventListener('resize', close)
    }
  })

  function activate(item: ContextMenuItem) {
    if (item.disabled) return
    onclose()
    opener?.focus()
    item.run()
  }
</script>

<div
  bind:this={el}
  class="fixed z-50 min-w-[176px] origin-top-left rounded-[8px] border border-line bg-surface-1 py-1 shadow-pop"
  style="left:{pos.x}px; top:{pos.y}px"
  in:popT={{ y: 0 }}
  out:fadeT
  role="menu"
  tabindex="-1"
  aria-label={label}
  oncontextmenu={(e) => e.preventDefault()}
  use:popupMenu={{ trigger: opener, onclose }}
>
  {#each items as item (item.label)}
    {#if item.separator}<div class="my-1 h-px bg-line" role="separator"></div>{/if}
    <button
      type="button"
      role="menuitem"
      tabindex="-1"
      aria-disabled={item.disabled || undefined}
      class="ctx-item flex h-7 w-full items-center px-3 text-left text-[13px] {item.danger ? 'text-deleted' : 'text-fg'}"
      onclick={() => activate(item)}>{item.label}</button
    >
  {/each}
</div>

<style>
  /* Same look as the file list's menu: hover tint, inset focus ring. */
  .ctx-item:hover:not([aria-disabled='true']),
  .ctx-item:focus {
    background: var(--hover, var(--surface-2));
    outline: none;
  }
  .ctx-item:focus-visible {
    box-shadow: inset 0 0 0 2px var(--focus-ring, var(--accent));
  }
  .ctx-item[aria-disabled='true'] {
    opacity: 0.45;
    cursor: not-allowed;
  }
</style>
