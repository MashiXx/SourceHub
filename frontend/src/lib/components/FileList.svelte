<script lang="ts">
  import { tick, untrack } from 'svelte'
  import VirtualList from './VirtualList.svelte'
  import type { FileChange } from '../api'
  import { baseName, changeColor, changeLetter, dirName } from '../format'
  import { rangeSelect } from '../views/changes-logic'

  type MenuItem = { label: string; danger?: boolean; run: () => void }

  let {
    files,
    selected,
    onSelect,
    onPrimary,
    primaryLabel,
    contextItems,
  }: {
    files: FileChange[]
    selected: string | null
    onSelect: (f: FileChange) => void
    onPrimary?: (fs: FileChange[]) => void
    primaryLabel?: string
    contextItems?: (fs: FileChange[]) => MenuItem[]
  } = $props()

  const ROW = 28

  /** Multi-selection (paths). `selected` (the focused/previewed file) is always part of it. */
  let marked = $state<Set<string>>(new Set())
  let anchor = $state<string | null>(null)
  let root: HTMLDivElement
  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null)
  let menuEl: HTMLDivElement | undefined = $state()

  const paths = $derived(files.map((f) => f.path))
  const selIndex = $derived(selected ? paths.indexOf(selected) : -1)

  // Keep the multi-selection consistent with the list and the externally controlled `selected`.
  $effect(() => {
    const present = new Set(paths)
    const sel = selected
    const cur = untrack(() => marked)
    const next = new Set([...cur].filter((p) => present.has(p)))
    if (sel && present.has(sel) && !next.has(sel)) {
      next.clear()
      next.add(sel)
    }
    if (!sel) next.clear()
    if (next.size !== cur.size || [...next].some((p) => !cur.has(p))) marked = next
  })

  function selectedFiles(): FileChange[] {
    return files.filter((f) => marked.has(f.path))
  }

  function click(e: MouseEvent, i: number) {
    const f = files[i]
    root.focus()
    if (e.shiftKey && anchor) {
      marked = new Set(rangeSelect(paths, anchor, f.path))
    } else if (e.ctrlKey || e.metaKey) {
      const next = new Set(marked)
      anchor = f.path
      if (next.has(f.path) && next.size > 1) {
        next.delete(f.path)
        marked = next
        // Keep the previewed file inside the selection.
        if (selected === f.path) onSelect(files.find((x) => next.has(x.path))!)
        return
      }
      next.add(f.path)
      marked = next
    } else {
      marked = new Set([f.path])
      anchor = f.path
    }
    onSelect(f)
  }

  function primary(fs: FileChange[]) {
    if (onPrimary && fs.length) onPrimary(fs)
  }

  function key(e: KeyboardEvent) {
    if (!files.length) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const cur = selIndex < 0 ? (e.key === 'ArrowDown' ? -1 : files.length) : selIndex
      const i = Math.max(0, Math.min(files.length - 1, cur + (e.key === 'ArrowDown' ? 1 : -1)))
      const f = files[i]
      if (e.shiftKey && anchor) marked = new Set(rangeSelect(paths, anchor, f.path))
      else {
        marked = new Set([f.path])
        anchor = f.path
      }
      onSelect(f)
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      const f = files[e.key === 'Home' ? 0 : files.length - 1]
      marked = new Set([f.path])
      anchor = f.path
      onSelect(f)
    } else if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault()
      primary(selectedFiles())
    } else if (e.key === 'a' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      marked = new Set(paths)
    } else if (e.key === 'Escape' && menu) {
      menu = null
    }
  }

  async function openMenu(e: MouseEvent, i: number) {
    e.preventDefault()
    const f = files[i]
    if (!marked.has(f.path)) {
      marked = new Set([f.path])
      anchor = f.path
      onSelect(f)
    }
    root.focus()
    const items = contextItems?.(selectedFiles()) ?? []
    if (!items.length) return
    menu = { x: e.clientX, y: e.clientY, items }
    await tick()
    // Keep the popover inside the window.
    if (menuEl && menu) {
      const r = menuEl.getBoundingClientRect()
      menu.x = Math.min(menu.x, window.innerWidth - r.width - 4)
      menu.y = Math.min(menu.y, window.innerHeight - r.height - 4)
    }
  }

  $effect(() => {
    if (!menu) return
    const close = (e: Event) => {
      if (e instanceof KeyboardEvent && e.key !== 'Escape') return
      if (e.type === 'pointerdown' && menuEl?.contains(e.target as Node)) return
      menu = null
    }
    const t = setTimeout(() => {
      window.addEventListener('pointerdown', close, true)
      window.addEventListener('keydown', close, true)
      window.addEventListener('blur', close)
      window.addEventListener('resize', close)
    })
    return () => {
      clearTimeout(t)
      window.removeEventListener('pointerdown', close, true)
      window.removeEventListener('keydown', close, true)
      window.removeEventListener('blur', close)
      window.removeEventListener('resize', close)
    }
  })
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  bind:this={root}
  class="file-list h-full min-h-0 outline-none"
  tabindex="0"
  role="listbox"
  aria-multiselectable="true"
  onkeydown={key}
>
  <VirtualList count={files.length} rowHeight={ROW} scrollToIndex={selIndex}>
    {#snippet row(i)}
      {@const f = files[i]}
      {@const on = marked.has(f.path)}
      {@const dir = dirName(f.path)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        class="row group flex h-7 cursor-default items-center gap-2 pl-3 pr-1.5 {on
          ? 'bg-accent-soft'
          : 'hover:bg-surface-2'} {f.path === selected ? 'focused' : ''}"
        role="option"
        tabindex="-1"
        aria-selected={on}
        title={f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}
        onclick={(e) => click(e, i)}
        ondblclick={() => primary(marked.has(f.path) ? selectedFiles() : [f])}
        oncontextmenu={(e) => openMenu(e, i)}
      >
        <span
          class="badge"
          style="color:{changeColor(f.kind)}; background:color-mix(in srgb, {changeColor(f.kind)} 16%, transparent)"
          >{changeLetter(f.kind)}</span
        >
        <span class="min-w-0 flex flex-1 items-baseline gap-1.5 overflow-hidden whitespace-nowrap">
          {#if f.oldPath}
            <span class="shrink-0 text-muted">{baseName(f.oldPath)}</span>
            <span class="shrink-0 text-muted">→</span>
          {/if}
          <span class="shrink-0 text-fg">{baseName(f.path)}</span>
          {#if f.oldPath && dirName(f.oldPath) !== dir}
            <span class="min-w-0 truncate text-[12px] text-muted">{dirName(f.oldPath) || '/'} → {dir || '/'}</span>
          {:else if dir}
            <span class="min-w-0 truncate text-[12px] text-muted">{dir}</span>
          {/if}
        </span>
        {#if onPrimary && primaryLabel}
          <button
            type="button"
            class="primary-btn shrink-0"
            tabindex="-1"
            onclick={(e) => {
              e.stopPropagation()
              primary(marked.has(f.path) ? selectedFiles() : [f])
            }}
            ondblclick={(e) => e.stopPropagation()}>{primaryLabel}</button
          >
        {/if}
      </div>
    {/snippet}
  </VirtualList>
</div>

{#if menu}
  <div
    bind:this={menuEl}
    class="fixed z-50 min-w-[168px] rounded-[8px] border border-line bg-surface-1 py-1 shadow-pop"
    style="left:{menu.x}px; top:{menu.y}px"
    role="menu"
  >
    {#each menu.items as item}
      <button
        type="button"
        role="menuitem"
        class="flex h-7 w-full items-center px-3 text-left text-[13px] hover:bg-surface-2 {item.danger
          ? 'text-deleted'
          : 'text-fg'}"
        onclick={() => {
          menu = null
          item.run()
        }}>{item.label}</button
      >
    {/each}
  </div>
{/if}

<style>
  .badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    border-radius: 4px;
    font-family: var(--font-mono);
    font-size: 10px;
    font-weight: 600;
    line-height: 1;
  }
  .file-list:focus-within .row.focused {
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .primary-btn {
    visibility: hidden;
    height: 20px;
    padding: 0 8px;
    border-radius: 6px;
    font-size: 11px;
    color: var(--text);
    background: var(--surface-3);
  }
  .primary-btn:hover {
    background: var(--accent);
    color: white;
  }
  .row:hover .primary-btn {
    visibility: visible;
  }
</style>
