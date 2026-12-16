<script lang="ts">
  import { untrack, type Snippet } from 'svelte'
  import { t } from '../i18n/index.svelte'
  import { clampSize, splitterKey } from '../a11y/splitter'

  let {
    name,
    direction = 'h',
    initial,
    min = 120,
    label,
    solo = false,
    sized = 'a',
    a,
    b,
  }: {
    /** localStorage key suffix: sh.layout.<name> */
    name: string
    /** 'h' = side by side (size is first pane width), 'v' = stacked (size is first pane height) */
    direction?: 'h' | 'v'
    initial: number
    min?: number
    /** Accessible name of the separator; defaults to the `split.<name>` translation. */
    label?: string
    /** Only the first pane, filling the box (the second pane and separator are not rendered); `a` stays mounted when this toggles. */
    solo?: boolean
    /** Pane whose size is stored and kept on window resize ('b' = the second pane, e.g. a bottom console); the other one fills. */
    sized?: 'a' | 'b'
    a: Snippet
    b: Snippet
  } = $props()

  const key = untrack(() => `sh.layout.${name}`)
  let size = $state(Number(localStorage.getItem(key)) || untrack(() => initial))
  let box: HTMLDivElement
  let dragging = $state(false)
  /** Container length along the split axis (for the separator's value range). */
  let total = $state(0)
  const max = $derived(Math.max(min, total - min))
  /** Rendered size: the stored size clamped to the box, so a smaller window never squeezes a pane below `min` or out of view. */
  const shown = $derived(total ? clampSize(size, min, max) : size)
  const sizeB = untrack(() => sized === 'b')
  const sizeStyle = $derived(`${direction === 'h' ? 'width' : 'height'}: ${shown}px`)
  const ariaLabel = $derived.by(() => {
    if (label) return label
    const k = `split.${name}`
    const s = t(k)
    return s === k ? t('split.resize') : s
  })

  $effect(() => {
    const ro = new ResizeObserver(() => {
      const r = box.getBoundingClientRect()
      total = direction === 'h' ? r.width : r.height
    })
    ro.observe(box)
    return () => ro.disconnect()
  })

  function persist() {
    localStorage.setItem(key, String(Math.round(size)))
  }

  function down(e: PointerEvent) {
    dragging = true
    ;(e.target as HTMLElement).setPointerCapture(e.pointerId)
  }
  function move(e: PointerEvent) {
    if (!dragging) return
    const r = box.getBoundingClientRect()
    const len = direction === 'h' ? r.width : r.height
    const pos = direction === 'h' ? e.clientX - r.left : e.clientY - r.top
    size = Math.max(min, Math.min(len - min, sizeB ? len - pos : pos))
  }
  function up() {
    if (!dragging) return
    dragging = false
    persist()
  }
  function keydown(e: KeyboardEvent) {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    // The separator's value is the sized pane: for the second pane the arrows grow it the other way.
    const flip: Record<string, string> = { ArrowLeft: 'ArrowRight', ArrowRight: 'ArrowLeft', ArrowUp: 'ArrowDown', ArrowDown: 'ArrowUp' }
    const next = splitterKey(sizeB ? (flip[e.key] ?? e.key) : e.key, e.shiftKey, direction, shown, min, max)
    if (next === null) return
    e.preventDefault()
    size = next
    persist()
  }
</script>

<div bind:this={box} class="flex h-full w-full min-h-0 min-w-0 {direction === 'h' ? 'flex-row' : 'flex-col'}">
  <div class="min-h-0 min-w-0 overflow-hidden {solo || sizeB ? 'flex-1' : 'shrink-0'}" style={solo || sizeB ? '' : sizeStyle}>
    {@render a()}
  </div>
  {#if !solo}
  <!-- A focusable separator is an interactive widget (WAI-ARIA window splitter); the linter treats it as static. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class="sep shrink-0 bg-line hover:bg-accent transition-colors {dragging ? 'bg-accent' : ''} {direction === 'h'
      ? 'w-px cursor-col-resize'
      : 'h-px cursor-row-resize'} relative"
    role="separator"
    tabindex="0"
    aria-orientation={direction === 'h' ? 'vertical' : 'horizontal'}
    aria-label={ariaLabel}
    aria-valuenow={Math.round(shown)}
    aria-valuemin={min}
    aria-valuemax={Math.round(total ? max : Math.max(min, size))}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onkeydown={keydown}
  >
    <div class="absolute {direction === 'h' ? '-left-1 -right-1 inset-y-0' : '-top-1 -bottom-1 inset-x-0'}"></div>
  </div>
  <div class="min-h-0 min-w-0 overflow-hidden {sizeB ? 'shrink-0' : 'flex-1'}" style={sizeB ? sizeStyle : ''}>
    {@render b()}
  </div>
  {/if}
</div>

<style>
  .sep {
    z-index: 1;
  }
  .sep:focus-visible {
    background: var(--focus-ring, var(--accent));
    outline: 2px solid var(--focus-ring, var(--accent));
    outline-offset: 0;
  }
</style>
