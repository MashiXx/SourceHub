<script lang="ts">
  import type { Snippet } from 'svelte'
  import { renderedIndices, visibleRange } from '../virtual'

  let {
    count,
    rowHeight = 28,
    row,
    onEndReached,
    scrollToIndex = -1,
    onscroll,
    onRange,
    scrollKey,
  }: {
    count: number
    rowHeight?: number
    row: Snippet<[number]>
    onEndReached?: () => void
    /**
     * When ≥ 0, scrolls this row into view when it changes (keyboard navigation) and keeps
     * it mounted while scrolled away, so aria-activedescendant always resolves.
     */
    scrollToIndex?: number
    /** After every scroll of the viewport (user or programmatic), with the scrolling element. */
    onscroll?: (el: HTMLDivElement) => void
    /** Called with the rows on screen [start, end) (no overscan) whenever they change. */
    onRange?: (start: number, end: number) => void
    /** Changing it scrolls scrollToIndex into view again (even when the index is unchanged). */
    scrollKey?: unknown
  } = $props()

  /** Scrolls the viewport to `px` from the top (e.g. to keep the same row in view when rows above change). */
  export function setScrollTop(px: number) {
    if (!el) return
    el.scrollTop = px
    scrollTop = el.scrollTop
  }

  let el: HTMLDivElement
  let scrollTop = $state(0)
  let viewport = $state(400)
  const range = $derived(visibleRange(scrollTop, viewport, rowHeight, count))
  const indices = $derived(renderedIndices(range, scrollToIndex, count))

  $effect(() => {
    if (onEndReached && count > 0 && range.end >= count - 50) onEndReached()
  })

  $effect(() => {
    if (!onRange) return
    const first = Math.min(count, Math.floor(scrollTop / rowHeight))
    onRange(first, Math.min(count, first + Math.ceil(viewport / rowHeight) + 1))
  })

  $effect(() => {
    void scrollKey
    if (scrollToIndex < 0 || !el) return
    const top = scrollToIndex * rowHeight
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + rowHeight > el.scrollTop + el.clientHeight) el.scrollTop = top + rowHeight - el.clientHeight
  })

  $effect(() => {
    const ro = new ResizeObserver(() => (viewport = el.clientHeight))
    ro.observe(el)
    return () => ro.disconnect()
  })
</script>

<!-- Wrappers are presentational so rows (role=option/row) stay owned by the parent listbox/grid. -->
<div bind:this={el} class="h-full overflow-y-auto relative" role="none" onscroll={() => ((scrollTop = el.scrollTop), onscroll?.(el))}>
  <div role="none" style="height: {count * rowHeight}px; position: relative">
    {#each indices as i (i)}
      <div role="none" style="position:absolute; top:{i * rowHeight}px; left:0; right:0; height:{rowHeight}px">
        {@render row(i)}
      </div>
    {/each}
  </div>
</div>
