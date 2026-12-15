<script lang="ts">
  import type { Snippet } from 'svelte'
  import { visibleRange } from '../virtual'

  let {
    count,
    rowHeight = 28,
    row,
    onEndReached,
    scrollToIndex = -1,
  }: {
    count: number
    rowHeight?: number
    row: Snippet<[number]>
    onEndReached?: () => void
    /** When ≥ 0, keeps this row in view (keyboard navigation). */
    scrollToIndex?: number
  } = $props()

  let el: HTMLDivElement
  let scrollTop = $state(0)
  let viewport = $state(400)
  const range = $derived(visibleRange(scrollTop, viewport, rowHeight, count))

  $effect(() => {
    if (onEndReached && count > 0 && range.end >= count - 50) onEndReached()
  })

  $effect(() => {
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
<div bind:this={el} class="h-full overflow-y-auto relative" role="none" onscroll={() => (scrollTop = el.scrollTop)}>
  <div role="none" style="height: {count * rowHeight}px; position: relative">
    {#each { length: range.end - range.start } as _, i (range.start + i)}
      <div role="none" style="position:absolute; top:{(range.start + i) * rowHeight}px; left:0; right:0; height:{rowHeight}px">
        {@render row(range.start + i)}
      </div>
    {/each}
  </div>
</div>
