<script lang="ts">
  import { tick, untrack } from 'svelte'
  import VirtualList from './VirtualList.svelte'
  import type { FileChange, RepoInfo } from '../api'
  import { fileViewMenu, setFocus, type FileCtx } from '../file-views.svelte'
  import { baseName, changeColor, changeLetter, dirName } from '../format'
  import { rangeSelect } from '../views/changes-logic'
  import { t, tn } from '../i18n/index.svelte'
  import { menuKeyIndex } from '../a11y/roving'
  import { focusAdjacent } from '../a11y/menu'
  import { fileAccessibleName } from '../a11y/labels'
  import { fadeT, popT } from '../motion'
  import { ChevronRight, Layers, Lock, TriangleAlert } from '@lucide/svelte'
  import type { Check } from '../views/changes-rows'

  type MenuItem = { label: string; danger?: boolean; run: () => void }

  let {
    files,
    selected,
    onSelect,
    onPrimary,
    onOpen,
    primaryLabel,
    contextItems,
    label,
    primaryDisabled = false,
    flagged = null,
    repo,
    fileCtx = { view: 'changes' },
    check,
    groupOf,
    groupLabel = (k: string) => k,
    onGroupCheck,
  }: {
    files: FileChange[]
    selected: string | null
    onSelect: (f: FileChange) => void
    onPrimary?: (fs: FileChange[]) => void
    /** Double-click / Enter on one row opens it (e.g. a conflict in the merge editor); return
     *  false to fall back to the primary action. */
    onOpen?: (f: FileChange) => boolean
    primaryLabel?: string
    contextItems?: (fs: FileChange[]) => MenuItem[]
    /** Accessible name of the list (e.g. "Unstaged files"). */
    label?: string
    /** Primary action (stage/mark) temporarily unavailable, e.g. while a commit runs. */
    primaryDisabled?: boolean
    /** Row the last operation failed on (marked with a warning; scrolled to by selecting it). */
    flagged?: string | null
    /** The repo these files belong to: adds "File history" / "Blame" to the row menu and
     *  publishes the selected file for the file.history / file.blame commands. */
    repo?: RepoInfo
    /** Which view hosts the list and which revision its rows belong to (see FileCtx). */
    fileCtx?: FileCtx
    /** Checkbox mode (the Changes panel): each row's box; Space / Enter / double-click toggle it (onPrimary). */
    check?: (f: FileChange) => Check
    /** Files arrive ordered by group: a collapsible header row (with a tri-state box in checkbox mode) per group. */
    groupOf?: (f: FileChange) => string
    groupLabel?: (key: string) => string
    /** The box of a group header: act on all of the group's files. */
    onGroupCheck?: (fs: FileChange[]) => void
  } = $props()

  const uid = $props.id()
  const optId = (i: number) => `${uid}-opt-${i}`

  const ROW = 28

  /** Multi-selection (paths). `selected` (the focused/previewed file) is always part of it. */
  let marked = $state<Set<string>>(new Set())
  let anchor = $state<string | null>(null)
  let root: HTMLDivElement
  let menu = $state<{ x: number; y: number; items: MenuItem[]; keyboard: boolean } | null>(null)
  let menuEl: HTMLDivElement | undefined = $state()

  // The selected row is the target of the file.history / file.blame commands while this list's view is shown.
  $effect(() => {
    const id = repo?.id
    const sel = selected
    const ctx = fileCtx
    if (!id) return
    const kind = untrack(() => files.find((f) => f.path === sel)?.kind ?? 'modified')
    setFocus(id, ctx.view, sel ? { owner: uid, path: sel, kind, rev: ctx.rev ?? '', blame: ctx.blame !== false } : null, uid)
    return () => setFocus(id, ctx.view, null, uid)
  })

  type Row = { i: number; head?: undefined } | { head: string; n: number; fs: FileChange[]; i?: undefined }
  /** Collapsed group headers (keys). */
  let collapsed = $state<Set<string>>(new Set())
  function toggleGroup(key: string) {
    const next = new Set(collapsed)
    if (!next.delete(key)) next.add(key)
    collapsed = next
  }
  /** Rows of the virtual list: the files, with a header row before each group when `groupOf` is set. */
  const rows = $derived.by((): Row[] => {
    if (!groupOf) return files.map((_, i) => ({ i }))
    const out: Row[] = []
    let prev: string | null = null
    let cur: Extract<Row, { head: string }> | null = null
    files.forEach((f, i) => {
      const g = groupOf(f)
      if (g !== prev) {
        cur = { head: g, n: 0, fs: [] }
        out.push(cur)
        prev = g
      }
      cur!.n++
      cur!.fs.push(f)
      if (!collapsed.has(g)) out.push({ i })
    })
    return out
  })
  /** The files on screen (not in a collapsed group), in list order: keyboard moves and ranges go over these. */
  const shown = $derived(groupOf ? rows.filter((r) => r.i !== undefined).map((r) => files[r.i!]) : files)
  const paths = $derived(shown.map((f) => f.path))
  const selIndex = $derived(selected ? files.findIndex((f) => f.path === selected) : -1)
  const navIndex = $derived(selected ? paths.indexOf(selected) : -1)
  const groupBox = (fs: FileChange[]): Check => {
    if (!check) return 'off'
    const cs = fs.map(check)
    return cs.every((c) => c === 'on') ? 'on' : cs.every((c) => c === 'off') ? 'off' : 'mixed'
  }

  // Keep the multi-selection consistent with the list and the externally controlled `selected`.
  $effect(() => {
    const present = new Set(files.map((f) => f.path))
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
    if (onPrimary && fs.length && !primaryDisabled) onPrimary(fs)
  }

  function key(e: KeyboardEvent) {
    if (!shown.length) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const cur = navIndex < 0 ? (e.key === 'ArrowDown' ? -1 : shown.length) : navIndex
      const i = Math.max(0, Math.min(shown.length - 1, cur + (e.key === 'ArrowDown' ? 1 : -1)))
      const f = shown[i]
      if (e.shiftKey && anchor) marked = new Set(rangeSelect(paths, anchor, f.path))
      else {
        marked = new Set([f.path])
        anchor = f.path
      }
      onSelect(f)
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      const f = shown[e.key === 'Home' ? 0 : shown.length - 1]
      marked = new Set([f.path])
      anchor = f.path
      onSelect(f)
    } else if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault()
      const fs = selectedFiles()
      if (e.key === 'Enter' && onOpen && fs.length === 1 && onOpen(fs[0])) return
      primary(fs)
    } else if (e.key === 'a' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      marked = new Set(paths)
    } else if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') {
      e.preventDefault()
      openMenuForActive()
    } else if (e.key === 'Escape' && menu) {
      // The key is used up: a maximized dock group must not also be restored by it (DockHost).
      e.preventDefault()
      menu = null
    }
  }

  function onRowContextMenu(e: MouseEvent, i: number) {
    e.preventDefault()
    e.stopPropagation()
    openMenu(i, e.clientX, e.clientY, false)
  }

  /** Keyboard context menu (Shift+F10 / Menu key): opens at the active row. */
  function openMenuForActive() {
    if (menu || !files.length) return
    const i = selIndex >= 0 ? selIndex : 0
    const r = document.getElementById(optId(i))?.getBoundingClientRect() ?? root.getBoundingClientRect()
    openMenu(i, r.left + 24, r.bottom, true)
  }

  async function openMenu(i: number, x: number, y: number, keyboard: boolean) {
    const f = files[i]
    if (!marked.has(f.path)) {
      marked = new Set([f.path])
      anchor = f.path
      onSelect(f)
    }
    root.focus()
    const fs = selectedFiles()
    const items: MenuItem[] = [
      ...(contextItems?.(fs) ?? []),
      ...(repo ? fileViewMenu(repo, fs, { history: t('fileMenu.history'), blame: t('fileMenu.blame') }, fileCtx) : []),
    ]
    if (!items.length) return
    menu = { x, y, items, keyboard }
    await tick()
    // Keep the popover inside the window.
    if (menuEl && menu) {
      const r = menuEl.getBoundingClientRect()
      menu.x = Math.max(4, Math.min(menu.x, window.innerWidth - r.width - 4))
      menu.y = Math.max(4, Math.min(menu.y, window.innerHeight - r.height - 4))
      // Real DOM focus in the menu: first item from the keyboard, the menu itself for the mouse.
      if (keyboard) menuItems()[0]?.focus()
      else menuEl.focus()
    }
  }

  const menuItems = () => [...(menuEl?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? [])]

  function closeMenu(refocus: boolean) {
    menu = null
    if (refocus) root?.focus()
  }

  function menuKey(e: KeyboardEvent) {
    const list = menuItems()
    const cur = list.indexOf(document.activeElement as HTMLButtonElement)
    const next = menuKeyIndex(e.key, list.length, cur)
    if (next !== null) {
      e.preventDefault()
      if (next >= 0) list[next].focus()
    } else if (e.key === 'Tab') {
      // Leave the menu as if Tab / Shift+Tab had been pressed on the list (the menu's trigger).
      e.preventDefault()
      const moved = root?.isConnected ? focusAdjacent(root, e.shiftKey, menuEl) : false
      closeMenu(!moved)
    }
  }

  function runItem(item: MenuItem) {
    closeMenu(true)
    item.run()
  }

  $effect(() => {
    if (!menu) return
    const close = (e: Event) => {
      if (e instanceof KeyboardEvent && e.key !== 'Escape') return
      if (e.type === 'pointerdown' && menuEl?.contains(e.target as Node)) return
      if (e instanceof KeyboardEvent) {
        // Escape returns focus to the list (and doesn't also close a surrounding view).
        e.preventDefault()
        e.stopPropagation()
      }
      closeMenu(e.type === 'keydown')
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

<div
  bind:this={root}
  class="file-list h-full min-h-0"
  tabindex="0"
  role="listbox"
  aria-multiselectable="true"
  aria-label={label ?? t('fileList.label')}
  aria-activedescendant={selIndex >= 0 ? optId(selIndex) : undefined}
  aria-keyshortcuts={onPrimary ? 'Space Enter Shift+F10' : 'Shift+F10'}
  onkeydown={key}
  oncontextmenu={(e) => {
    // Menu key / Shift+F10 fire contextmenu on the focused list itself.
    if (e.target !== root) return
    e.preventDefault()
    openMenuForActive()
  }}
>
  <VirtualList count={rows.length} rowHeight={ROW} scrollToIndex={selIndex < 0 ? -1 : rows.findIndex((r) => r.i === selIndex)}>
    {#snippet row(ri)}
     {@const rw = rows[ri]}
     {#if rw && rw.head !== undefined}
      {@const name = groupLabel(rw.head)}
      {@const open = !collapsed.has(rw.head)}
      {@const box = groupBox(rw.fs)}
      <div
        class="group-head flex h-7 items-center gap-1.5 pl-1.5 pr-2"
        role="group"
        aria-label={t('changes.groupNamed', { name, n: rw.n })}
        data-group={rw.head}
        data-changelist={rw.head.startsWith('cl:') ? rw.head.slice(3) : undefined}
      >
        <button
          type="button"
          class="twist grid h-5 w-5 shrink-0 place-items-center rounded-[4px] text-muted"
          tabindex="-1"
          aria-expanded={open}
          aria-label={t(open ? 'changes.collapse' : 'changes.expand', { name })}
          onclick={() => toggleGroup(rw.head)}><ChevronRight size={13} class="chev {open ? 'open' : ''}" aria-hidden="true" /></button
        >
        {#if check && onGroupCheck}
          <button
            type="button"
            class="cbox {box}"
            role="checkbox"
            tabindex="-1"
            aria-checked={box === 'mixed' ? 'mixed' : box === 'on'}
            aria-label={t('changes.groupCheck', { name })}
            disabled={primaryDisabled}
            onclick={() => onGroupCheck(rw.fs)}
          ></button>
        {/if}
        {#if rw.head.startsWith('cl:')}<Layers size={13} class="shrink-0 text-muted" aria-hidden="true" />{/if}
        <span class="min-w-0 truncate text-[12px] font-semibold text-fg">{name}</span>
        <span class="shrink-0 text-[12px] text-muted tabular-nums">{tn('changes.groupFiles', rw.n)}</span>
      </div>
     {:else if rw}
      {@const i = rw.i}
      {@const f = files[i]}
      {@const on = marked.has(f.path)}
      {@const dir = dirName(f.path)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        id={optId(i)}
        class="row group mx-1 flex h-7 cursor-default items-center gap-2 rounded-[6px] pl-2.5 pr-1 {on
          ? 'sel bg-selection text-selection-fg'
          : 'hover:bg-hover'} {f.path === selected ? 'focused' : ''}"
        role="option"
        tabindex="-1"
        aria-selected={on}
        aria-checked={check ? (check(f) === 'mixed' ? 'mixed' : check(f) === 'on') : undefined}
        aria-setsize={files.length}
        aria-posinset={i + 1}
        aria-label={fileAccessibleName(f, f.path === flagged ? t('fileList.problem') : undefined)}
        title={f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}
        onclick={(e) => click(e, i)}
        ondblclick={() => {
          if (onOpen && onOpen(f)) return
          primary(marked.has(f.path) ? selectedFiles() : [f])
        }}
        oncontextmenu={(e) => onRowContextMenu(e, i)}
      >
        {#if check}
          {@const c = check(f)}
          <!-- The option carries aria-checked; the box is its mouse target (it doesn't move the selection). -->
          <span
            class="cbox {c}"
            aria-hidden="true"
            data-check={c}
            onclick={(e) => {
              e.stopPropagation()
              primary(marked.has(f.path) ? selectedFiles() : [f])
            }}
            ondblclick={(e) => e.stopPropagation()}
          ></span>
        {/if}
        <span
          class="badge"
          aria-hidden="true"
          data-kind={f.kind}
          style="color:{changeColor(f.kind)}"
          >{changeLetter(f.kind)}</span
        >
        <span class="min-w-0 flex flex-1 items-baseline gap-1.5 overflow-hidden whitespace-nowrap">
          {#if f.oldPath}
            <span class="shrink-0 text-muted">{baseName(f.oldPath)}</span>
            <span class="shrink-0 text-muted">→</span>
          {/if}
          <span class="shrink-0 text-fg">{baseName(f.path)}</span>
          {#if f.path === flagged}
            <TriangleAlert size={13} class="shrink-0 self-center text-deleted" aria-label={t('fileList.problem')} />
          {/if}
          {#if f.lockOwner}
            <span class="shrink-0 self-center text-muted" title={t('svn.lock.badge', { owner: f.lockOwner })} data-lock={f.lockOwner}><Lock size={12} aria-hidden="true" /></span>
          {/if}
          {#if f.changelist && !groupOf}
            <span class="shrink-0 rounded-[4px] bg-surface-3 px-1 text-[11px] text-muted" title={t('svn.changelist.badge', { name: f.changelist })}>{f.changelist}</span>
          {/if}
          {#if f.oldPath && dirName(f.oldPath) !== dir}
            <span class="min-w-0 truncate text-[12px] text-muted">{dirName(f.oldPath) || '/'} → {dir || '/'}</span>
          {:else if dir}
            <span class="min-w-0 truncate text-[12px] text-muted">{dir}</span>
          {/if}
        </span>
        {#if onPrimary && primaryLabel && !check}
          <button
            type="button"
            class="primary-btn shrink-0"
            tabindex="-1"
            disabled={primaryDisabled}
            aria-label={t('fileList.primaryNamed', { action: primaryLabel, name: baseName(f.path) })}
            onclick={(e) => {
              e.stopPropagation()
              primary(marked.has(f.path) ? selectedFiles() : [f])
            }}
            ondblclick={(e) => e.stopPropagation()}>{primaryLabel}</button
          >
        {/if}
      </div>
     {/if}
    {/snippet}
  </VirtualList>
</div>

{#if menu}
  <div
    bind:this={menuEl}
    class="ctx fixed z-50 min-w-[168px] origin-top-left rounded-[8px] border border-line bg-surface-1 py-1 shadow-pop"
    style="left:{menu.x}px; top:{menu.y}px"
    in:popT={{ y: 0 }}
    out:fadeT
    role="menu"
    tabindex="-1"
    aria-label={label ?? t('fileList.label')}
    onkeydown={menuKey}
  >
    {#each menu.items as item}
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        class="ctx-item flex h-7 w-full items-center px-3 text-left text-[13px] {item.danger ? 'text-deleted' : 'text-fg'}"
        onmouseenter={(e) => e.currentTarget.focus()}
        onclick={() => runItem(item)}>{item.label}</button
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
    /* Neutral chip; the status meaning is carried by the letter's color (contrast-tested on chip-bg). */
    background: var(--chip-bg);
    box-shadow: inset 0 0 0 1px var(--chip-border);
    font-family: var(--font-mono);
    font-size: 10px;
    font-weight: 700;
    line-height: 1;
  }
  .group-head {
    background: var(--surface-2);
    border-bottom: 1px solid var(--border);
  }
  .twist:hover {
    background: var(--hover);
    color: var(--text);
  }
  .group-head :global(.chev) {
    transition: transform 120ms ease;
  }
  .group-head :global(.chev.open) {
    transform: rotate(90deg);
  }
  /* Checkbox (row and group): off = outline, on = accent with a tick, mixed = accent with a dash. */
  .cbox {
    position: relative;
    width: 14px;
    height: 14px;
    flex-shrink: 0;
    border-radius: 3.5px;
    border: 1.5px solid var(--border-strong);
    background: var(--surface-1);
    cursor: default;
  }
  .cbox:hover {
    border-color: var(--accent);
  }
  .cbox.on,
  .cbox.mixed {
    border-color: var(--accent);
    background: var(--accent);
  }
  .cbox.on::after {
    content: '';
    position: absolute;
    left: 3.5px;
    top: 0.5px;
    width: 4px;
    height: 8px;
    border: solid var(--accent-fg, #fff);
    border-width: 0 1.75px 1.75px 0;
    transform: rotate(45deg);
  }
  .cbox.mixed::after {
    content: '';
    position: absolute;
    left: 2px;
    right: 2px;
    top: 4.25px;
    height: 1.75px;
    border-radius: 1px;
    background: var(--accent-fg, #fff);
  }
  .cbox:disabled {
    opacity: 0.5;
  }
  .row.sel .cbox.off {
    border-color: currentColor;
  }
  .file-list:focus-visible {
    outline: 2px solid var(--focus-ring, var(--accent));
    outline-offset: -2px;
  }
  /* Selection is a fill; keyboard focus is the single 2px accent bar (only while the list has focus). */
  .file-list:focus-within .row.focused {
    box-shadow: inset 2px 0 0 var(--focus-ring, var(--accent));
    border-top-left-radius: 2px;
    border-bottom-left-radius: 2px;
  }
  .ctx:focus {
    outline: none; /* the menu container only holds focus for mouse-opened menus; items show focus below */
  }
  .ctx-item:hover,
  .ctx-item:focus {
    background: var(--hover, var(--surface-2));
    outline: none;
  }
  .ctx-item:focus-visible {
    box-shadow: inset 0 0 0 2px var(--focus-ring, var(--accent));
  }
  .primary-btn {
    visibility: hidden;
    height: 22px;
    padding: 0 9px;
    border-radius: 5px;
    font-size: var(--fs-meta);
    font-weight: 500;
    color: var(--text);
    background: var(--surface-1);
    box-shadow: inset 0 0 0 1px var(--chip-border), 0 1px 1px rgb(0 0 0 / 0.04);
  }
  .primary-btn:hover:not(:disabled) {
    box-shadow: inset 0 0 0 1px var(--border-strong);
  }
  .primary-btn:active:not(:disabled) {
    background: var(--surface-3);
  }
  .primary-btn:disabled {
    color: var(--text-muted);
    opacity: 0.6;
  }
  .primary-btn:focus-visible {
    outline: 2px solid var(--focus-ring, var(--accent));
    outline-offset: 1px;
  }
  /* Visible on hover and on selected rows, so the action isn't hidden from keyboard users. */
  .row:hover .primary-btn,
  .row.sel .primary-btn {
    visibility: visible;
  }
</style>
