<script lang="ts">
  // Projects panel (list navigation): a searchable tree of groups → projects. Click (or Enter)
  // switches to a project, opening it when needed; rows are dragged with the pointer to reorder
  // them or file them into another group (keyboard: Alt+↑/↓, context menu "Move to …").
  // Self-contained: no layout props (it is hosted by a split pane now, by the dock later).
  import { tick } from 'svelte'
  import { ChevronRight, FolderPlus, FolderX, GitBranch, Plus, Search } from '@lucide/svelte'
  import ContextMenu, { type ContextMenuItem } from './ContextMenu.svelte'
  import {
    createGroup,
    deleteGroup,
    groupTree,
    locateProject,
    moveProject,
    newGroupId,
    openProject,
    openTabOf,
    projects,
    removeProject,
    renameGroup,
    renameProject,
    reorderProject,
    revealProject,
    setGroupCollapsed,
    update,
    type ProjectGroup,
    type ProjectRow,
    type TreeSection,
  } from '../projects.svelte'
  import { closeTab, openFolderDialog, ui } from '../state.svelte'
  import { host } from '../commands'
  import { isMac } from '../platform'
  import { t } from '../i18n/index.svelte'

  let query = $state('')
  const tree = $derived(groupTree(projects, query))
  /** Group headers are shown once groups exist (the unsorted one too, as a drop target). */
  const headers = $derived(projects.groups.length > 0)

  type Row =
    | { type: 'group'; key: string; section: TreeSection }
    | { type: 'project'; key: string; project: ProjectRow; section: TreeSection; level: number }

  const groupKey = (g: ProjectGroup | null) => 'g:' + (g?.id ?? '')
  const projectKey = (p: ProjectRow) => 'p:' + p.path

  const rows = $derived.by((): Row[] => {
    const out: Row[] = []
    for (const s of tree) {
      if (headers) out.push({ type: 'group', key: groupKey(s.group), section: s })
      if (!s.expanded) continue
      for (const p of s.items) out.push({ type: 'project', key: projectKey(p), project: p, section: s, level: headers ? 2 : 1 })
    }
    return out
  })

  // ------------------------------------------------------------------ roving focus
  let focusKey = $state('')
  let treeEl = $state<HTMLDivElement>()
  /** The row that takes Tab focus: the focused one, else the active project, else the first row. */
  const tabKey = $derived.by(() => {
    if (rows.some((r) => r.key === focusKey)) return focusKey
    const active = rows.find((r) => r.type === 'project' && r.project.id === ui.activeId)
    return active?.key ?? rows[0]?.key ?? ''
  })

  async function focusRow(key: string) {
    focusKey = key
    await tick()
    const el = treeEl?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)
    el?.focus()
    el?.scrollIntoView({ block: 'nearest' })
  }

  const isOpen = (p: ProjectRow) => !!openTabOf(p)
  const dirty = (p: ProjectRow) => {
    const s = ui.status[p.id]
    return !!s && ((s.staged?.length ?? 0) > 0 || (s.unstaged?.length ?? 0) > 0)
  }
  function branchOf(p: ProjectRow): string {
    const s = isOpen(p) ? ui.status[p.id] : undefined
    if (!s) return ''
    if (s.detached || !s.branch) return s.headShort || ''
    return s.branch
  }

  function toggleGroup(g: ProjectGroup) {
    update((s) => setGroupCollapsed(s, g.id, !g.collapsed))
  }

  function activate(r: Row) {
    if (r.type === 'group') {
      if (r.section.group && !query.trim()) toggleGroup(r.section.group)
      return
    }
    if (r.project.missing) {
      const el = treeEl?.querySelector<HTMLElement>(`[data-key="${CSS.escape(r.key)}"]`)
      if (el) projectMenu(null, r.project, el)
      return
    }
    void openProject(r.project)
  }

  function rowKey(e: KeyboardEvent, r: Row) {
    if (editing) return
    const i = rows.findIndex((x) => x.key === r.key)
    const go = (j: number) => {
      e.preventDefault()
      if (rows[j]) void focusRow(rows[j].key)
    }
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault()
      if (r.type === 'project') {
        update((s) => reorderProject(s, r.project.path, e.key === 'ArrowUp' ? -1 : 1))
        void focusRow(r.key)
      }
      return
    }
    if (e.ctrlKey || e.metaKey || e.altKey) return
    switch (e.key) {
      case 'ArrowDown':
        return go(Math.min(rows.length - 1, i + 1))
      case 'ArrowUp':
        return go(Math.max(0, i - 1))
      case 'Home':
        return go(0)
      case 'End':
        return go(rows.length - 1)
      case 'ArrowRight':
        e.preventDefault()
        if (r.type === 'group' && r.section.group && !r.section.expanded) toggleGroup(r.section.group)
        else if (r.type === 'group' && rows[i + 1]?.type === 'project') void focusRow(rows[i + 1].key)
        return
      case 'ArrowLeft':
        e.preventDefault()
        if (r.type === 'group' && r.section.group && r.section.expanded && !query.trim()) toggleGroup(r.section.group)
        else if (r.type === 'project' && headers) void focusRow(groupKey(r.section.group))
        return
      case 'Enter':
      case ' ':
        e.preventDefault()
        activate(r)
        return
      case 'F2':
        e.preventDefault()
        if (r.type === 'project') startRename(r.key, r.project.name)
        else if (r.section.group) startRename(r.key, r.section.group.name)
        return
    }
    if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') {
      e.preventDefault()
      const el = e.currentTarget as HTMLElement
      if (r.type === 'project') projectMenu(null, r.project, el)
      else groupMenu(null, r.section.group, el)
    }
  }

  // ------------------------------------------------------------------ inline rename
  let editing = $state<{ key: string; value: string } | null>(null)

  async function startRename(key: string, value: string) {
    editing = { key, value }
    await tick()
    const input = treeEl?.querySelector<HTMLInputElement>('[data-rename]')
    input?.focus()
    input?.select()
  }

  function commitRename() {
    const ed = editing
    if (!ed) return
    editing = null
    if (ed.key.startsWith('p:')) {
      const path = ed.key.slice(2)
      update((s) => renameProject(s, path, ed.value))
    } else {
      const id = ed.key.slice(2)
      update((s) => renameGroup(s, id, ed.value))
    }
    void focusRow(ed.key)
  }

  function renameKey(e: KeyboardEvent) {
    e.stopPropagation()
    if (e.key === 'Enter') {
      e.preventDefault()
      commitRename()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      const key = editing?.key ?? ''
      editing = null
      void focusRow(key)
    }
  }

  function newGroup() {
    const id = newGroupId()
    const name = t('projects.newGroupName')
    update((s) => createGroup(s, name, id))
    if (query.trim()) query = ''
    void startRename('g:' + id, name)
  }

  // ------------------------------------------------------------------ context menus
  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string; from: HTMLElement | null } | null>(null)

  function place(e: MouseEvent | null, el: HTMLElement | null, items: ContextMenuItem[], label: string) {
    let x: number, y: number
    if (e) {
      e.preventDefault()
      e.stopPropagation()
    }
    if (e && (e.clientX || e.clientY)) {
      x = e.clientX
      y = e.clientY
    } else {
      const r = (el ?? treeEl)?.getBoundingClientRect()
      x = (r?.left ?? 0) + 24
      y = r?.bottom ?? 0
    }
    ctx = { x, y, items, label, from: el }
  }

  function moveItems(p: ProjectRow): ContextMenuItem[] {
    const items: ContextMenuItem[] = [...projects.groups]
      .sort((a, b) => a.order - b.order)
      .filter((g) => g.id !== p.group)
      .map((g) => ({ label: t('projects.menu.moveTo', { name: g.name }), run: () => update((s) => moveProject(s, p.path, g.id, Number.MAX_SAFE_INTEGER)) }))
    if (p.group !== '') items.push({ label: t('projects.menu.moveToUnsorted'), run: () => update((s) => moveProject(s, p.path, '', Number.MAX_SAFE_INTEGER)) })
    if (items.length) items[0].separator = true
    return items
  }

  function remove(p: ProjectRow) {
    // An open repo missing from the list could only be reached with Ctrl+Tab: stop it too.
    const tab = openTabOf(p)
    if (tab) closeTab(tab.id)
    update((s) => removeProject(s, p.path))
  }

  function projectMenu(e: MouseEvent | null, p: ProjectRow, el: HTMLElement) {
    focusKey = projectKey(p)
    const label = t('projects.menuAria', { name: p.name })
    if (p.missing) {
      place(e, el, [
        { label: t('projects.menu.locate'), run: () => void locateProject(p) },
        { label: t('projects.menu.remove'), danger: true, run: () => remove(p) },
      ], label)
      return
    }
    const tab = openTabOf(p)
    place(e, el, [
      { label: t('projects.menu.open'), disabled: tab?.id === ui.activeId, run: () => void openProject(p) },
      { label: t('projects.menu.rename'), run: () => void startRename(projectKey(p), p.name) },
      ...moveItems(p),
      { label: t(isMac() ? 'cmd.repo.finder' : 'cmd.repo.explorer'), separator: true, run: () => void revealProject(p) },
      { label: t('projects.menu.close'), disabled: !tab, run: () => tab && closeTab(tab.id) },
      { label: t('projects.menu.remove'), danger: true, separator: true, run: () => remove(p) },
    ], label)
  }

  function groupMenu(e: MouseEvent | null, g: ProjectGroup | null, el: HTMLElement | null) {
    if (g) focusKey = groupKey(g)
    const items: ContextMenuItem[] = g
      ? [
          { label: t('projects.groupMenu.rename'), run: () => void startRename(groupKey(g), g.name) },
          { label: t('projects.newGroup'), run: newGroup },
          { label: t('projects.groupMenu.delete'), danger: true, separator: true, run: () => update((s) => deleteGroup(s, g.id)) },
        ]
      : [{ label: t('projects.newGroup'), run: newGroup }]
    place(e, el, items, g ? t('projects.groupMenuAria', { name: g.name }) : t('projects.panelMenuAria'))
  }

  function addMenu(e: MouseEvent) {
    const el = e.currentTarget as HTMLElement
    const r = el.getBoundingClientRect()
    ctx = {
      x: r.left,
      y: r.bottom + 2,
      label: t('projects.addMenu'),
      from: el,
      items: [
        { label: t('projects.add.open'), run: () => void openFolderDialog() },
        { label: t('projects.add.clone'), run: () => host.showClone() },
        { label: t('projects.add.checkout'), run: () => host.showCheckout() },
      ],
    }
  }

  // ------------------------------------------------------------------ pointer drag
  interface DropTarget {
    group: string
    index: number
    /** Row the indicator is drawn on, and where. */
    key: string
    pos: 'before' | 'after' | 'into'
  }
  let drag = $state<{ path: string; x: number; y: number; active: boolean; target: DropTarget | null } | null>(null)
  let suppressClick = false

  function dropTarget(x: number, y: number, moving: string): DropTarget | null {
    const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop]')
    if (!el || !treeEl?.contains(el)) return null
    const group = el.dataset.group ?? ''
    if (el.dataset.drop === 'group') return { group, index: Number.MAX_SAFE_INTEGER, key: el.dataset.key ?? '', pos: 'into' }
    const path = el.dataset.path ?? ''
    if (path === moving) return null
    const r = el.getBoundingClientRect()
    const after = y > r.top + r.height / 2
    // Position among the group's projects without the moved one (filtered rows map to the full list).
    const others = projects.projects.filter((p) => p.group === group && p.path !== moving).sort((a, b) => a.order - b.order)
    const at = others.findIndex((p) => p.path === path)
    return { group, index: at + (after ? 1 : 0), key: el.dataset.key ?? '', pos: after ? 'after' : 'before' }
  }

  function pointerDown(e: PointerEvent, p: ProjectRow) {
    if (e.button !== 0 || editing) return
    drag = { path: p.path, x: e.clientX, y: e.clientY, active: false, target: null }
    ;(e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId)
  }

  function pointerMove(e: PointerEvent) {
    if (!drag) return
    if (!drag.active && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 5) return
    drag.active = true
    drag.target = dropTarget(e.clientX, e.clientY, drag.path)
  }

  function pointerUp() {
    const d = drag
    drag = null
    if (!d?.active) return
    suppressClick = true
    setTimeout(() => (suppressClick = false))
    const tgt = d.target
    if (tgt) update((s) => moveProject(s, d.path, tgt.group, tgt.index))
  }

  function rowClick(r: Row) {
    if (suppressClick) return
    focusKey = r.key
    activate(r)
  }

  function windowKey(e: KeyboardEvent) {
    if (drag?.active && e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      drag = null
    }
  }
</script>

<svelte:window onkeydown={windowKey} />

<section class="projects flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('projects.panelAria')} data-projects-panel>
  <div class="flex h-9 shrink-0 items-center gap-1 border-b border-line pr-1.5 pl-3">
    <h2 class="section-header min-w-0 flex-1 truncate">{t('projects.title')}</h2>
    <button type="button" class="icon-btn" title={t('projects.newGroup')} aria-label={t('projects.newGroup')} onclick={newGroup}>
      <FolderPlus size={15} />
    </button>
    <button type="button" class="icon-btn" title={t('projects.add')} aria-label={t('projects.add')} aria-haspopup="menu" onclick={addMenu}>
      <Plus size={16} />
    </button>
  </div>
  <div class="shrink-0 p-2">
    <label class="search flex h-8 items-center gap-2 rounded-md bg-surface-0 px-2">
      <Search size={13} class="shrink-0 text-muted" aria-hidden="true" />
      <input
        class="h-full min-w-0 flex-1 bg-transparent text-[13px] text-fg placeholder:text-muted"
        type="search"
        placeholder={t('projects.search')}
        aria-label={t('projects.search')}
        spellcheck="false"
        autocomplete="off"
        bind:value={query}
        onkeydown={(e) => {
          if (e.key === 'ArrowDown' && rows.length) {
            e.preventDefault()
            void focusRow(rows[0].key)
          } else if (e.key === 'Escape' && query) {
            e.preventDefault()
            e.stopPropagation()
            query = ''
          }
        }}
      />
    </label>
  </div>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="min-h-0 flex-1 overflow-y-auto pb-2" oncontextmenu={(e) => groupMenu(e, null, null)}>
    {#if !projects.projects.length && !projects.groups.length}
      <p class="px-4 py-6 text-center text-[12px] text-muted">{t('projects.empty')}</p>
    {:else if !rows.length}
      <p class="px-4 py-6 text-center text-[12px] text-muted" role="status">{t('projects.noMatch')}</p>
    {/if}
    <div
      bind:this={treeEl}
      role="tree"
      aria-label={t('projects.treeAria')}
      class={drag?.active ? 'dragging' : ''}
    >
      {#each rows as r (r.key)}
        {#if r.type === 'group'}
          {@const g = r.section.group}
          {@const name = g ? g.name : t('projects.unsorted')}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            role="treeitem"
            aria-level={1}
            aria-expanded={r.section.expanded}
            aria-selected={false}
            aria-label={name}
            tabindex={r.key === tabKey ? 0 : -1}
            class="prow group-row {drag?.active && drag.target?.key === r.key ? 'drop-into' : ''}"
            data-key={r.key}
            data-drop="group"
            data-group={g?.id ?? ''}
            onclick={() => rowClick(r)}
            onkeydown={(e) => rowKey(e, r)}
            onfocus={() => (focusKey = r.key)}
            oncontextmenu={(e) => groupMenu(e, g, e.currentTarget as HTMLElement)}
          >
            <span class="grid w-4 shrink-0 place-items-center text-muted">
              {#if g}<ChevronRight size={12} class="chev {r.section.expanded ? 'open' : ''}" aria-hidden="true" />{/if}
            </span>
            {#if editing?.key === r.key}
              <input
                data-rename
                class="rename"
                aria-label={t('projects.groupNameAria')}
                bind:value={editing.value}
                onkeydown={renameKey}
                onblur={commitRename}
                onclick={(e) => e.stopPropagation()}
              />
            {:else}
              <span class="min-w-0 truncate">{name}</span>
              <span class="ml-auto shrink-0 text-[11px] tabular-nums text-muted" aria-hidden="true">{r.section.items.length}</span>
            {/if}
          </div>
        {:else}
          {@const p = r.project}
          {@const open = isOpen(p)}
          {@const active = p.id === ui.activeId}
          {@const branch = branchOf(p)}
          {@const isDirty = open && dirty(p)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            role="treeitem"
            aria-level={r.level}
            aria-selected={active}
            aria-current={active ? 'page' : undefined}
            aria-label={[p.name, (p.kind || '').toUpperCase(), branch, open ? t('projects.openMarker') : '', isDirty ? t('projects.dirty') : '', p.missing ? t('projects.missing') : '']
              .filter(Boolean)
              .join(', ')}
            aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown F2 Shift+F10"
            tabindex={r.key === tabKey ? 0 : -1}
            class="prow project-row {active ? 'sel' : ''} {p.missing ? 'missing' : ''} {drag?.active && drag.path === p.path ? 'dragged' : ''} {drag?.active &&
            drag.target?.key === r.key
              ? 'drop-' + drag.target.pos
              : ''}"
            style="padding-left: {r.level === 2 ? 28 : 10}px"
            title={p.missing ? `${t('projects.missing')}: ${p.path}` : p.path}
            data-key={r.key}
            data-drop="project"
            data-group={p.group}
            data-path={p.path}
            onclick={() => rowClick(r)}
            onkeydown={(e) => rowKey(e, r)}
            onfocus={() => (focusKey = r.key)}
            onpointerdown={(e) => pointerDown(e, p)}
            onpointermove={pointerMove}
            onpointerup={pointerUp}
            onpointercancel={() => (drag = null)}
            oncontextmenu={(e) => projectMenu(e, p, e.currentTarget as HTMLElement)}
          >
            {#if p.missing}
              <FolderX size={13} class="shrink-0 text-muted" aria-hidden="true" />
            {:else}
              <span class="open-dot {open ? 'on' : ''}" aria-hidden="true" title={open ? t('projects.openMarker') : undefined}></span>
            {/if}
            {#if editing?.key === r.key}
              <input
                data-rename
                class="rename"
                aria-label={t('projects.renameAria', { name: p.name })}
                bind:value={editing.value}
                onkeydown={renameKey}
                onblur={commitRename}
                onclick={(e) => e.stopPropagation()}
                onpointerdown={(e) => e.stopPropagation()}
              />
            {:else}
              <span class="min-w-0 shrink truncate {active ? 'font-medium' : ''}">{p.name}</span>
              {#if p.kind}<span class="kind-badge" aria-hidden="true">{p.kind}</span>{/if}
              {#if branch}
                <span class="flex min-w-0 shrink-[2] items-center gap-1 text-[12px] text-muted" aria-hidden="true">
                  <GitBranch size={11} class="shrink-0" />
                  <span class="truncate">{branch}</span>
                </span>
              {/if}
              {#if isDirty}<span class="dirty-dot ml-auto" aria-hidden="true" title={t('projects.dirty')}></span>{/if}
            {/if}
          </div>
        {/if}
      {/each}
    </div>
  </div>
</section>

{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={ctx.from} onclose={() => (ctx = null)} />
{/if}

<style>
  .icon-btn {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .icon-btn:hover {
    background: var(--hover);
    color: var(--text);
  }
  .search {
    box-shadow: inset 0 0 0 1px var(--border);
  }
  .search:has(input:focus-visible) {
    box-shadow: inset 0 0 0 2px var(--focus-ring);
    outline: 2px solid transparent;
    outline-offset: -2px;
  }
  .search input:focus-visible {
    outline: none;
  }
  .prow {
    position: relative;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    margin: 0 6px;
    padding-right: 8px;
    border-radius: 6px;
    color: var(--text);
    white-space: nowrap;
    cursor: default;
    user-select: none;
  }
  .group-row {
    padding-left: 4px;
    margin-top: 4px;
    font-weight: 600;
    font-size: var(--fs-label, 12px);
    color: var(--text-muted);
  }
  .prow:hover {
    background: var(--hover);
  }
  .prow:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: -2px;
  }
  .prow.sel {
    background: var(--selection);
    color: var(--selection-text);
  }
  .prow.missing {
    color: var(--text-muted);
  }
  .prow.missing > span {
    opacity: 0.75;
  }
  .prow.dragged {
    opacity: 0.45;
  }
  .dragging .prow {
    cursor: grabbing;
  }
  .prow.drop-into {
    background: var(--accent-soft);
    box-shadow: inset 0 0 0 1px var(--accent);
  }
  .prow.drop-before::before,
  .prow.drop-after::after {
    content: '';
    position: absolute;
    left: 6px;
    right: 6px;
    height: 2px;
    border-radius: 1px;
    background: var(--accent);
    pointer-events: none;
  }
  .prow.drop-before::before {
    top: -1px;
  }
  .prow.drop-after::after {
    bottom: -1px;
  }
  .open-dot {
    flex-shrink: 0;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1px var(--border-strong);
  }
  .open-dot.on {
    background: var(--added);
    box-shadow: none;
  }
  .dirty-dot {
    flex-shrink: 0;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--modified);
  }
  .rename {
    min-width: 0;
    flex: 1;
    height: 22px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--surface-0);
    color: var(--text);
    font-weight: 400;
    box-shadow: inset 0 0 0 2px var(--focus-ring);
    outline: 2px solid transparent;
  }
  .kind-badge {
    flex-shrink: 0;
    height: 16px;
    padding: 0 4px;
    border-radius: 4px;
    font-size: 10px;
    line-height: 14px;
    font-weight: 600;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--text-muted);
    background: var(--chip-bg);
    border: 1px solid var(--chip-border);
  }
  .projects :global(.chev) {
    transition: transform var(--dur-fast) var(--ease-out);
  }
  .projects :global(.chev.open) {
    transform: rotate(90deg);
  }
</style>
