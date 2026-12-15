<script lang="ts">
  import { untrack, type Snippet } from 'svelte'

  let {
    name,
    direction = 'h',
    initial,
    min = 120,
    a,
    b,
  }: {
    /** localStorage key suffix: sh.layout.<name> */
    name: string
    /** 'h' = side by side (size is first pane width), 'v' = stacked (size is first pane height) */
    direction?: 'h' | 'v'
    initial: number
    min?: number
    a: Snippet
    b: Snippet
  } = $props()

  const key = untrack(() => `sh.layout.${name}`)
  let size = $state(Number(localStorage.getItem(key)) || untrack(() => initial))
  let box: HTMLDivElement
  let dragging = $state(false)

  function down(e: PointerEvent) {
    dragging = true
    ;(e.target as HTMLElement).setPointerCapture(e.pointerId)
  }
  function move(e: PointerEvent) {
    if (!dragging) return
    const r = box.getBoundingClientRect()
    const total = direction === 'h' ? r.width : r.height
    const pos = direction === 'h' ? e.clientX - r.left : e.clientY - r.top
    size = Math.max(min, Math.min(total - min, pos))
  }
  function up() {
    if (!dragging) return
    dragging = false
    localStorage.setItem(key, String(Math.round(size)))
  }
</script>

<div bind:this={box} class="flex h-full w-full min-h-0 min-w-0 {direction === 'h' ? 'flex-row' : 'flex-col'}">
  <div class="min-h-0 min-w-0 shrink-0 overflow-hidden" style="{direction === 'h' ? 'width' : 'height'}: {size}px">
    {@render a()}
  </div>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="shrink-0 bg-line hover:bg-accent transition-colors {dragging ? 'bg-accent' : ''} {direction === 'h'
      ? 'w-px cursor-col-resize'
      : 'h-px cursor-row-resize'} relative"
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
  >
    <div class="absolute {direction === 'h' ? '-left-1 -right-1 inset-y-0' : '-top-1 -bottom-1 inset-x-0'}"></div>
  </div>
  <div class="min-h-0 min-w-0 flex-1 overflow-hidden">
    {@render b()}
  </div>
</div>
