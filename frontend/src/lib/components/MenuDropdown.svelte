<script lang="ts">
  // One dropdown level of the menu bar (renders its open submenu recursively).
  // `path` is the highlighted path relative to this level: [] none, [i] item i, [i, …] submenu of i open.
  import { Check, ChevronRight } from '@lucide/svelte'
  import type { ResolvedItem } from '../commands'
  import Self from './MenuDropdown.svelte'

  let {
    items,
    path,
    sub = false,
    prefix = [],
    labelledby,
    onhover,
    onactivate,
  }: {
    items: ResolvedItem[]
    path: number[]
    sub?: boolean
    /** Absolute path of this level (for `data-menu-path`, which the menu bar uses to move focus). */
    prefix?: number[]
    /** Id of the element naming this menu (bar item or parent item). */
    labelledby?: string
    onhover: (path: number[]) => void
    onactivate: (path: number[]) => void
  } = $props()

  let el = $state<HTMLElement>()
  let flip = $state(false)

  $effect(() => {
    if (!sub || !el) return
    const r = el.getBoundingClientRect()
    flip = r.right > document.documentElement.clientWidth - 4
  })

  /** Long paths keep their tail (the repo folder), which is the useful part. */
  const shortHint = (s: string) => (s.length > 44 ? '…' + s.slice(-43) : s)

  function enter(i: number, it: ResolvedItem) {
    if (it.type === 'sep') return
    if (!it.enabled) {
      onhover([-1])
      return
    }
    if (it.type === 'sub') {
      if (path[0] !== i || path.length < 2) onhover([i, -1])
    } else onhover([i])
  }
</script>

<div
  bind:this={el}
  class="menu absolute z-[70] min-w-[240px] rounded-lg border border-line bg-surface-1 p-1 shadow-pop
    {sub ? (flip ? 'right-full top-[-5px] mr-0.5' : 'left-full top-[-5px] ml-0.5') : 'top-full left-0 mt-px'}"
  role="menu"
  tabindex="-1"
  aria-labelledby={labelledby}
  style="--wails-draggable:no-drag"
>
  {#each items as it, i (i)}
    {#if it.type === 'sep'}
      <div class="mx-2 my-1 h-px bg-line" role="separator" aria-orientation="horizontal"></div>
    {:else}
      {@const active = path[0] === i && it.enabled}
      {@const subOpen = it.type === 'sub' && path[0] === i && path.length > 1}
      <div class="relative" role="none">
        <button
          type="button"
          id="sh-menu-{[...prefix, i].join('-')}"
          data-menu-path={[...prefix, i].join('.')}
          class="item {active ? 'active' : ''}"
          role={it.type === 'item' && it.checked !== undefined ? (it.radio ? 'menuitemradio' : 'menuitemcheckbox') : 'menuitem'}
          aria-checked={it.type === 'item' && it.checked !== undefined ? it.checked : undefined}
          aria-haspopup={it.type === 'sub' ? 'menu' : undefined}
          aria-expanded={it.type === 'sub' ? subOpen : undefined}
          aria-disabled={!it.enabled}
          tabindex="-1"
          onmousedown={(e) => e.preventDefault()}
          onmouseenter={() => enter(i, it)}
          onclick={() => it.enabled && onactivate([i])}
        >
          <span class="check">
            {#if it.type === 'item' && it.checked}<Check size={14} strokeWidth={2.25} />{/if}
          </span>
          <span class="label truncate">{it.label}</span>
          {#if it.type === 'item' && it.shortcut}
            <span class="shortcut">{it.shortcut}</span>
          {:else if it.type === 'item' && it.hint}
            <span class="hint">{shortHint(it.hint)}</span>
          {/if}
          <span class="chev">
            {#if it.type === 'sub'}<ChevronRight size={14} />{/if}
          </span>
        </button>
        {#if subOpen && it.type === 'sub'}
          <Self
            items={it.items}
            path={path.slice(1)}
            sub
            prefix={[...prefix, i]}
            labelledby="sh-menu-{[...prefix, i].join('-')}"
            onhover={(p) => onhover([i, ...p])}
            onactivate={(p) => onactivate([i, ...p])}
          />
        {/if}
      </div>
    {/if}
  {/each}
</div>

<style>
  .menu {
    animation: menu-in 90ms ease-out;
  }
  @keyframes menu-in {
    from {
      opacity: 0;
      transform: translateY(-2px);
    }
  }
  .item {
    display: grid;
    grid-template-columns: 26px minmax(max-content, 1fr) auto 18px;
    align-items: center;
    width: 100%;
    height: 28px;
    padding: 0 4px 0 0;
    border-radius: 4px;
    font-size: 13px;
    line-height: 28px;
    text-align: left;
    color: var(--text);
    cursor: default;
    white-space: nowrap;
    outline: none;
  }
  .item[aria-disabled='true'] {
    color: var(--text-muted);
    opacity: 0.55;
  }
  .item.active {
    background: var(--selection);
    color: var(--selection-text);
  }
  .check {
    display: grid;
    place-items: center;
    color: var(--accent);
  }
  .item.active .check {
    color: var(--accent);
  }
  .label {
    max-width: 320px;
    padding-right: 28px;
  }
  .shortcut {
    font-size: 12px;
    color: var(--text-muted);
    padding-right: 2px;
    letter-spacing: 0.01em;
  }
  .hint {
    max-width: 280px;
    font-size: 12px;
    color: var(--text-muted);
  }
  .item.active .shortcut,
  .item.active .hint {
    color: var(--text-muted);
  }
  .chev {
    display: grid;
    place-items: center;
    color: var(--text-muted);
  }
  .item.active .chev {
    color: var(--selection-text);
  }
</style>
