<script lang="ts">
  // Project explorer, files panel: every file below the selected folder (recursive) in a virtual
  // table — Name, Local State, Remote State, Last Rev, Relative Directory (+ Author, Lock for SVN) —
  // with sortable, resizable columns, a name filter, state toggle buttons with counts, a file type
  // menu and the Remote refresh button. Self-contained: reads the shared explorer store.
  import { untrack } from 'svelte'
  import { ChevronDown, ChevronUp, CloudDownload, Funnel, LoaderCircle, Lock, RefreshCw, Search, TriangleAlert } from '@lucide/svelte'
  import { changeColor } from '../format'
  import { api, errText, type FileChange, type RepoInfo } from '../api'
  import { errorCode, t, tn, translateError } from '../i18n/index.svelte'
  import { toast } from '../toast.svelte'
  import { statusUnsure, ui } from '../state.svelte'
  import { repoCaps, repoKind } from '../vcs-ui'
  import { fileOpsItems } from '../file-ops.svelte'
  import { fileViewMenu, setFocus, showInChanges } from '../file-views.svelte'
  import { saveSelection } from '../views/changes-store.svelte'
  import { dock } from '../dock/dock.svelte'
  import { rangeSelect } from '../views/changes-logic'
  import { fileIcon, FILE_GROUPS, type FileGroup } from '../filetypes'
  import {
    applyFilter,
    buttonOn,
    countStates,
    rowsUnder,
    setButton,
    sortRows,
    STATE_BUTTONS,
    type Row,
    type StateButton,
    hiddenChanged,
    revealHidden,
  } from '../explorer-filter'
  import {
    cancelRemote,
    explorers,
    lastCommitCandidates,
    loadTree,
    noteVersion,
    refreshRemote,
    requestLastCommits,
    setExplorerVisible,
    setFilter,
    setSort,
    setWidth,
    MAX_WIDTH,
    MIN_WIDTH,
    type ColumnId,
  } from '../explorer.svelte'
  import ContextMenu, { type ContextMenuItem } from './ContextMenu.svelte'
  import VirtualList from './VirtualList.svelte'
  import { portal } from '../a11y/portal'
  import { DebouncedQuery } from '../debounced-query.svelte'

  let { repo, shown = true }: { repo: RepoInfo; /** The panel is on screen (loads the snapshot only then). */ shown?: boolean } = $props()

  const uid = $props.id()
  const ROW = 26
  const st = $derived(explorers[repo.id])
  const caps = $derived(repoCaps(repo))
  const svn = $derived(repoKind(repo) === 'svn')

  $effect(() => {
    const r = repo
    // Only the active tab's explorer counts as on screen (other tabs stay mounted, hidden).
    const on = shown && ui.activeId === r.id && caps.explorer
    untrack(() => setExplorerVisible(r, uid, on))
    return () => untrack(() => setExplorerVisible(r, uid, false))
  })
  $effect(() => {
    const v = ui.version[repo.id] ?? 0
    const r = repo
    untrack(() => noteVersion(r, v))
  })

  // ---------------------------------------------------------------- rows

  /** Remote State only while something changed on the server (an empty column is dead space; the chip still says 0). */
  const showRemote = $derived((st?.remote.size ?? 0) > 0)
  const columns = $derived<ColumnId[]>(
    (svn ? ['name', 'local', 'remote', 'rev', 'relDir', 'author', 'lock'] : ['name', 'local', 'remote', 'rev', 'relDir']).filter((c) => c !== 'remote' || showRemote) as ColumnId[],
  )
  const widths = $derived(st?.widths)
  // Relative Directory takes the room left over (its width is the minimum), so rows span the panel.
  const template = $derived(widths ? columns.map((c) => (c === 'relDir' ? `minmax(${widths[c]}px, 1fr)` : `${widths[c]}px`)).join(' ') : '')
  const total = $derived(widths ? columns.reduce((n, c) => n + widths[c], 0) : 0)

  // Per keystroke only the filter pass runs: the rows of the folder are built once per snapshot /
  // folder / remote state, and sorted once per sort or Last Rev change (filtering keeps the order).
  const base = $derived(st?.entries ? rowsUnder(st.entries, st.dir, st.remote, st.leaves) : [])
  const merged = $derived.by((): Row[] => {
    const last = st?.last
    if (svn || !last?.size) return base
    return base.map((r) => {
      const c = last.get(r.path)
      return c ? { ...r, lastRev: c.rev, revTime: c.time, author: c.author } : r
    })
  })
  const sorted = $derived(st ? sortRows(merged, st.sort.col, st.sort.dir) : [])
  const rows = $derived(st ? applyFilter(sorted, st.filter) : [])
  const hidden = $derived(st ? hiddenChanged(base, st.filter) : 0)
  const counts = $derived(st ? countStates(base, st.filter) : null)
  const selected = $derived(new Set(st?.selected ?? []))
  const focusIndex = $derived(st?.focus ? rows.findIndex((r) => r.path === st.focus) : -1)
  const rowId = (i: number) => `${uid}-row-${i}`

  // Git's Last Rev: ask for the tracked rows on screen (debounced, cached per HEAD).
  let range = $state({ start: 0, end: 0 })
  $effect(() => {
    if (svn || !caps.explorerLastCommits || !shown || ui.activeId !== repo.id) return
    const paths = lastCommitCandidates(rows.slice(range.start, range.end))
    void ui.status[repo.id]?.headShort
    const r = repo
    untrack(() => requestLastCommits(r, paths))
  })

  // The focused file is the target of the file.history / file.blame commands while the explorer is shown.
  $effect(() => {
    const id = repo.id
    const r = focusIndex >= 0 ? rows[focusIndex] : undefined
    untrack(() => setFocus(id, 'explorer', r && !r.dir && r.local ? { owner: uid, path: r.path, kind: kindOf(r), rev: '', blame: true } : null, uid))
    return () => untrack(() => setFocus(id, 'explorer', null, uid))
  })

  // ---------------------------------------------------------------- labels

  const localLabel = (local: string) => t(`explorer.local.${local || 'none'}`)
  const remoteLabel = (r: Row) => (r.remote ? t(`explorer.remote.${r.remote.state}`) : '')
  /**
   * Colour + glyph per local state. The glyph (same letters as the Changes list) keeps states that
   * share a colour apart (deleted/missing/conflicted, modified/replaced) and works without colour.
   * Unchanged / not-here-yet get no badge, so the changed files stand out.
   */
  const STATE_META: Record<string, { color: string; glyph: string }> = {
    modified: { color: 'var(--modified)', glyph: 'M' },
    replaced: { color: 'var(--modified)', glyph: '~' },
    added: { color: 'var(--added)', glyph: 'A' },
    deleted: { color: 'var(--deleted)', glyph: 'D' },
    missing: { color: 'var(--deleted)', glyph: '−' },
    conflicted: { color: 'var(--conflict)', glyph: '!' },
    renamed: { color: 'var(--renamed)', glyph: 'R' },
    untracked: { color: 'var(--untracked)', glyph: '?' },
    ignored: { color: 'var(--text-muted)', glyph: 'I' },
  }
  const stateColor = (local: string) => STATE_META[local]?.color ?? 'var(--text-muted)'
  /** Filter chip colour (the dot; the border/fill when on). */
  const CHIP_COLOR: Record<string, string> = {
    unchanged: 'var(--text-muted)', modified: 'var(--modified)', added: 'var(--added)', untracked: 'var(--untracked)',
    ignored: 'var(--text-muted)', missing: 'var(--deleted)', conflicted: 'var(--conflict)', remote: 'var(--accent)',
  }
  const colLabel = (c: ColumnId) => t(`explorer.col.${c}`)

  // ---------------------------------------------------------------- file changes for existing commands

  /** FileChange kind of a row (matches the status' kinds where they overlap). */
  function kindOf(r: Row): string {
    switch (r.local) {
      case 'missing': return 'deleted'
      case 'replaced': return 'modified'
      default: return r.local || 'unchanged'
    }
  }
  const isChanged = (r: Row) => !!r.local && r.local !== 'unchanged' && r.local !== 'ignored'

  /** The status row of a path: unstaged first (what a diff / discard acts on), else staged. */
  function statusRow(path: string): FileChange | undefined {
    const s = ui.status[repo.id]
    return s?.unstaged?.find((f) => f.path === path) ?? s?.staged?.find((f) => f.path === path)
  }
  function asChange(r: Row): FileChange {
    return statusRow(r.path) ?? ({ path: r.path, oldPath: '', kind: kindOf(r), staged: false } as FileChange)
  }

  // ---------------------------------------------------------------- actions

  async function openFile(r: Row) {
    try {
      await api.openPath(repo.id, r.path)
    } catch (e) {
      // Not an allowlisted type (it could run): show it in the file manager instead, and say why.
      if (errorCode(errText(e)) === 'open_refused') {
        toast('info', t('explorer.openRefused'), translateError(errText(e)))
        await reveal(r)
      } else toast('error', t('explorer.openFailed'), translateError(errText(e)))
    }
  }
  async function reveal(r: Row) {
    try {
      await api.revealPath(repo.id, r.path)
    } catch (e) {
      toast('error', t('explorer.revealFailed'), translateError(errText(e)))
    }
  }
  /**
   * The file's diff in the Diff panel, the explorer staying as it is: the selection is shared with
   * the Changes list (which, when opened, shows the same file), but the view does not switch to it.
   */
  function showDiff(r: Row) {
    const f = statusRow(r.path)
    if (!f || !dock.attached) return showInChanges(repo.id, r.path, !!f?.staged)
    saveSelection(repo.id, { path: f.path, staged: !!f.staged })
    dock.showQuietly('diff')
  }

  /** Double-click / Enter: the diff of a changed file, else the file with its default app. */
  function activate(r: Row) {
    if (!r.local) return
    if (isChanged(r)) showDiff(r)
    else if (!r.dir) void openFile(r)
    else void reveal(r)
  }

  function menuItems(rs: Row[]): ContextMenuItem[] {
    const busy = !!ui.mutation[repo.id]
    const items: ContextMenuItem[] = []
    const one = rs.length === 1 ? rs[0] : null
    const local = rs.filter((r) => !!r.local)
    if (one && isChanged(one) && !one.dir) items.push({ label: t('explorer.menu.diff'), run: () => showDiff(one) })
    if (one && one.local && !one.dir) items.push(...fileViewMenu(repo, [asChange(one)], { history: t('explorer.menu.history'), blame: t('explorer.menu.blame') }, { view: 'explorer' }))
    if (one && one.local && !one.dir && one.local !== 'missing' && one.local !== 'deleted') items.push({ label: t('explorer.menu.open'), run: () => void openFile(one), separator: items.length > 0 })
    if (one && one.local && one.local !== 'missing' && one.local !== 'deleted') items.push({ label: t('explorer.menu.reveal'), run: () => void reveal(one), separator: items.length > 0 && one.dir })
    // add / ignore / rename / delete / lock / properties: the existing file-list entries (not for ignored or server-only rows).
    const ops = local.length === rs.length && !busy && local.every((r) => r.local !== 'ignored') ? fileOpsItems(repo, local.map(asChange)) : []
    if (ops.length) items.push({ ...ops[0], separator: true }, ...ops.slice(1))
    const discardable = local.filter((r) => isChanged(r) && ui.status[repo.id]?.unstaged?.some((f) => f.path === r.path))
    if (discardable.length === rs.length && !busy && !statusUnsure(repo.id))
      items.push({ label: t('explorer.menu.discard'), danger: true, separator: true, run: () => showInChanges(repo.id, discardable[0].path, false, discardable.map((r) => r.path)) })
    return items
  }

  // ---------------------------------------------------------------- selection

  let grid: HTMLDivElement | undefined = $state()
  let anchor = ''

  function setSel(paths: string[], focus: string) {
    if (!st) return
    st.selected = paths
    st.focus = focus
  }

  function click(e: MouseEvent, i: number) {
    const r = rows[i]
    grid?.focus()
    const paths = rows.map((x) => x.path)
    if (e.shiftKey && anchor && paths.includes(anchor)) setSel(rangeSelect(paths, anchor, r.path), r.path)
    else if (e.ctrlKey || e.metaKey) {
      const next = new Set(selected)
      if (next.has(r.path)) next.delete(r.path)
      else next.add(r.path)
      anchor = r.path
      setSel([...next], r.path)
    } else {
      anchor = r.path
      setSel([r.path], r.path)
    }
  }

  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string } | null>(null)

  function openMenu(e: MouseEvent | KeyboardEvent, i: number) {
    e.preventDefault()
    e.stopPropagation()
    const r = rows[i]
    if (!r) return
    if (!selected.has(r.path)) {
      anchor = r.path
      setSel([r.path], r.path)
    } else if (st) st.focus = r.path
    const targets = rows.filter((x) => selected.has(x.path) || x.path === r.path)
    const items = menuItems(targets)
    if (!items.length) return
    let x: number, y: number
    if (e instanceof MouseEvent && e.type === 'contextmenu' && (e.clientX || e.clientY)) {
      x = e.clientX
      y = e.clientY
    } else {
      const b = (document.getElementById(rowId(i)) ?? grid)!.getBoundingClientRect()
      x = b.left + 24
      y = b.bottom
    }
    ctx = { x, y, items, label: t('explorer.menu.label', { name: targets.length === 1 ? r.name : tn('explorer.rows', targets.length) }) }
  }

  function onKey(e: KeyboardEvent) {
    // Keys of the header's sort buttons and resize grips are theirs.
    if (e.target !== grid || !rows.length) return
    const n = rows.length
    const cur = focusIndex
    const page = Math.max(1, Math.floor((grid?.clientHeight ?? 400) / ROW) - 2)
    const go = (i: number) => {
      const j = Math.max(0, Math.min(n - 1, i))
      const p = rows[j].path
      if (e.shiftKey && anchor) setSel(rangeSelect(rows.map((r) => r.path), anchor, p), p)
      else {
        anchor = p
        setSel([p], p)
      }
    }
    if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 'a') {
      setSel(rows.map((r) => r.path), st?.focus || rows[0].path)
      e.preventDefault()
      return
    }
    if (e.ctrlKey || e.metaKey || e.altKey) return
    switch (e.key) {
      case 'ArrowDown': go(cur < 0 ? 0 : cur + 1); break
      case 'ArrowUp': go(cur < 0 ? n - 1 : cur - 1); break
      case 'PageDown': go(cur + page); break
      case 'PageUp': go(cur - page); break
      case 'Home': go(0); break
      case 'End': go(n - 1); break
      case 'Enter':
        if (cur >= 0) activate(rows[cur])
        break
      case 'F10':
        if (!e.shiftKey) return
        if (cur >= 0) openMenu(e, cur)
        return
      case 'ContextMenu':
        if (cur >= 0) openMenu(e, cur)
        return
      default:
        return
    }
    e.preventDefault()
  }

  // ---------------------------------------------------------------- toolbar

  // The name filter is applied 100 ms after the last keystroke; the box follows the stored filter
  // (cleared by explorerSelect, restored preferences) except while the user's edit is pending.
  const query = new DebouncedQuery((v) => setFilter(repo.id, (f) => (f.query = v)), 100)
  $effect(() => {
    const v = st?.filter.query ?? ''
    untrack(() => query.sync(v))
  })
  $effect(() => () => query.dispose())

  function showHidden() {
    setFilter(repo.id, (f) => revealHidden(base, f))
  }
  function toggleState(b: StateButton) {
    setFilter(repo.id, (f) => setButton(f, b, !buttonOn(f, b)))
  }

  let typesOpen = $state(false)
  let typesPos = $state({ x: 0, y: 0 })
  let typesBtn: HTMLButtonElement | undefined = $state()
  let typesMenu: HTMLDivElement | undefined = $state()
  const typesActive = $derived(!!st && (st.filter.groups !== null || st.filter.exts !== null))
  const extList = $derived((st?.exts ?? []).slice(0, 40))

  function toggleGroup(g: FileGroup) {
    setFilter(repo.id, (f) => {
      const cur = new Set(f.groups ?? FILE_GROUPS)
      if (cur.has(g)) cur.delete(g)
      else cur.add(g)
      f.groups = cur.size === FILE_GROUPS.length ? null : FILE_GROUPS.filter((x) => cur.has(x))
    })
  }
  function toggleExt(x: string) {
    setFilter(repo.id, (f) => {
      const cur = new Set(f.exts ?? [])
      if (cur.has(x)) cur.delete(x)
      else cur.add(x)
      f.exts = cur.size ? [...cur] : null
    })
  }
  function allTypes() {
    setFilter(repo.id, (f) => {
      f.groups = null
      f.exts = null
    })
  }

  $effect(() => {
    if (!typesOpen) return
    const close = (e: PointerEvent) => {
      const n = e.target as Node
      if (typesMenu?.contains(n) || typesBtn?.contains(n)) return
      typesOpen = false
    }
    const shut = () => (typesOpen = false)
    window.addEventListener('pointerdown', close, true)
    window.addEventListener('resize', shut)
    queueMicrotask(() => typesMenu?.querySelector<HTMLElement>('[role="menuitemcheckbox"], [role="menuitem"]')?.focus())
    return () => {
      window.removeEventListener('pointerdown', close, true)
      window.removeEventListener('resize', shut)
    }
  })

  function typesKey(e: KeyboardEvent) {
    const items = [...(typesMenu?.querySelectorAll<HTMLElement>('[role="menuitemcheckbox"], [role="menuitem"]') ?? [])]
    const i = items.indexOf(document.activeElement as HTMLElement)
    if (e.key === 'Escape' || e.key === 'Tab') {
      // The menu lives in <body>: return focus to its button rather than past the end of the page.
      e.preventDefault()
      typesOpen = false
      typesBtn?.focus()
      return
    }
    let next = -1
    if (e.key === 'ArrowDown') next = (i + 1) % items.length
    else if (e.key === 'ArrowUp') next = (i - 1 + items.length) % items.length
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = items.length - 1
    else return
    e.preventDefault()
    items[next]?.focus()
  }

  // ---------------------------------------------------------------- column resizing

  let drag: { col: ColumnId; x: number; w: number } | null = null
  function resizeDown(e: PointerEvent, c: ColumnId) {
    if (!widths) return
    e.preventDefault()
    e.stopPropagation()
    drag = { col: c, x: e.clientX, w: widths[c] }
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  }
  function resizeMove(e: PointerEvent) {
    if (drag) setWidth(repo.id, drag.col, drag.w + e.clientX - drag.x, false)
  }
  function resizeUp(e: PointerEvent) {
    if (!drag) return
    setWidth(repo.id, drag.col, drag.w + e.clientX - drag.x)
    drag = null
  }
  function resizeKey(e: KeyboardEvent, c: ColumnId) {
    if (!widths) return
    const step = e.shiftKey ? 40 : 10
    if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') setWidth(repo.id, c, widths[c] - step)
    else if (e.key === 'ArrowRight' || e.key === 'ArrowUp') setWidth(repo.id, c, widths[c] + step)
    else if (e.key === 'Home') setWidth(repo.id, c, MIN_WIDTH)
    else if (e.key === 'End') setWidth(repo.id, c, MAX_WIDTH)
    else return
    e.preventDefault()
    e.stopPropagation()
  }

  const btn =
    'inline-flex h-[24px] shrink-0 items-center gap-1 rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'
</script>

{#snippet row(i: number)}
  {@const r = rows[i]}
  {@const sel = selected.has(r.path)}
  {@const meta = STATE_META[r.local]}
  {@const ic = fileIcon(r.name, r.dir)}
  {@const last = !svn && r.revTime !== undefined ? st?.last.get(r.path) : undefined}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div
    id={rowId(i)}
    role="row"
    tabindex="-1"
    aria-selected={sel}
    aria-rowindex={i + 2}
    class="erow {sel ? 'sel' : ''} {i === focusIndex ? 'focus' : ''}"
    style="grid-template-columns: {template}; width: 100%"
    data-path={r.path}
    onclick={(e) => click(e, i)}
    ondblclick={() => activate(r)}
    oncontextmenu={(e) => openMenu(e, i)}
  >
    <div role="gridcell" class="cell gap-1.5" title={r.path}>
      <ic.icon size={14} class="shrink-0" style="color: {ic.colorVar}" aria-hidden="true" />
      <span class="truncate {r.local === 'ignored' || !r.local ? 'text-muted' : ''}">{r.name}</span>
    </div>
    <div role="gridcell" class="cell gap-1.5 {r.local === 'conflicted' ? 'font-semibold' : ''}" style="color: {sel ? 'inherit' : stateColor(r.local)}">
      {#if meta}<span class="sbadge" style="color: {meta.color}" aria-hidden="true">{meta.glyph}</span>{:else}<span class="sbadge blank" aria-hidden="true"></span>{/if}
      <span class="truncate {r.local ? '' : 'italic'}">{localLabel(r.local)}</span>
    </div>
    {#if showRemote}
      <div role="gridcell" class="cell gap-1" style={r.remote && !sel ? `color: ${changeColor(r.remote.state)}` : ''}>
        {#if r.remote}<CloudDownload size={12} class="shrink-0" style={sel ? '' : 'color: var(--accent)'} aria-hidden="true" />{/if}{remoteLabel(r)}{#if r.remote?.rev && svn}<span class="text-muted">&nbsp;r{r.remote.rev}</span>{/if}
      </div>
    {/if}
    <div role="gridcell" class="cell tabular-nums" title={last ? t('explorer.lastRevTip', { rev: last.rev, author: last.author, subject: last.subject }) : undefined}>{r.lastRev}</div>
    <div role="gridcell" class="cell text-muted">{r.relDir}</div>
    {#if svn}
      <div role="gridcell" class="cell">{r.author}</div>
      <div role="gridcell" class="cell gap-1">
        {#if r.lockOwner}<Lock size={12} class="shrink-0 text-modified" aria-hidden="true" /><span class="truncate" title={t('explorer.lockBy', { owner: r.lockOwner })}>{r.lockOwner}</span>{/if}
      </div>
    {/if}
  </div>
{/snippet}

<div class="flex h-full min-h-0 flex-col bg-surface-1" data-explorer-files>
  {#if !caps.explorer}
    <div class="flex flex-1 items-center justify-center p-6 text-center text-[12px] text-muted">{t('explorer.unsupported')}</div>
  {:else}
    <div class="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-line px-2 py-1.5">
      <label class="relative flex min-w-[140px] flex-1 basis-[160px] items-center">
        <Search size={13} class="pointer-events-none absolute left-2 text-muted" aria-hidden="true" />
        <input
          type="search"
          class="h-[24px] w-full rounded-[6px] border border-line bg-surface-0 pl-7 pr-2 text-[12px] text-fg placeholder:text-muted focus-visible:outline-2 focus-visible:outline-[var(--focus-ring)]"
          placeholder={t('explorer.filterHint')}
          aria-label={t('explorer.filter')}
          value={query.text}
          oninput={(e) => query.input((e.currentTarget as HTMLInputElement).value)}
        />
      </label>
      <div class="flex flex-wrap items-center gap-1" role="group" aria-label={t('explorer.statesAria')}>
        {#each STATE_BUTTONS as b (b)}
          {@const on = !!st && buttonOn(st.filter, b)}
          {@const n = counts?.[b] ?? 0}
          <button
            type="button"
            class="stbtn {on ? 'on' : ''}"
            style="--state: {CHIP_COLOR[b]}"
            aria-pressed={on}
            title={t('explorer.stateTip', { label: t(`explorer.state.${b}`), n })}
            data-state={b}
            onclick={() => toggleState(b)}
          >
            <span class="sdot" aria-hidden="true"></span>{t(`explorer.state.${b}`)} <span class="tabular-nums opacity-80">{n}</span>
          </button>
        {/each}
      </div>
      <div class="relative">
        <button
          bind:this={typesBtn}
          type="button"
          class="{btn} {typesActive ? 'text-accent' : ''}"
          aria-haspopup="menu"
          aria-expanded={typesOpen}
          aria-label={typesActive ? t('explorer.typesActive') : t('explorer.types')}
          onclick={() => {
            const b = typesBtn?.getBoundingClientRect()
            if (b) typesPos = { x: Math.max(4, Math.min(b.left, window.innerWidth - 224)), y: b.bottom + 4 }
            typesOpen = !typesOpen
          }}
        >
          <Funnel size={12} aria-hidden="true" />{t('explorer.types')}<ChevronDown size={12} aria-hidden="true" />
        </button>
        {#if typesOpen && st}
          <div
            bind:this={typesMenu}
            use:portal
            class="fixed z-50 max-h-[60vh] w-[220px] overflow-y-auto rounded-[8px] border border-line bg-surface-1 p-1 text-[12px] shadow-pop"
            style="left: {typesPos.x}px; top: {typesPos.y}px"
            role="menu"
            tabindex="-1"
            aria-label={t('explorer.types')}
            onkeydown={typesKey}
          >
            <button type="button" role="menuitem" class="mi font-medium" onclick={allTypes}>{t('explorer.types.all')}</button>
            <div class="px-2 pb-0.5 pt-1.5 text-[11px] text-muted" role="presentation">{t('explorer.types.groups')}</div>
            {#each FILE_GROUPS as g (g)}
              {@const on = !st.filter.groups || st.filter.groups.includes(g)}
              <button type="button" role="menuitemcheckbox" aria-checked={on} class="mi" onclick={() => toggleGroup(g)}>
                <span class="ck" aria-hidden="true">{on ? '✓' : ''}</span>{t(`explorer.group.${g}`)}
              </button>
            {/each}
            {#if extList.length}
              <div class="px-2 pb-0.5 pt-1.5 text-[11px] text-muted" role="presentation">{t('explorer.types.exts')}</div>
              {#each extList as x (x)}
                {@const on = !!st.filter.exts?.includes(x)}
                <button type="button" role="menuitemcheckbox" aria-checked={on} class="mi" onclick={() => toggleExt(x)}>
                  <span class="ck" aria-hidden="true">{on ? '✓' : ''}</span>.{x}
                </button>
              {/each}
            {/if}
          </div>
        {/if}
      </div>
      <button
        type="button"
        class={btn}
        aria-busy={st?.remoteLoading ?? false}
        title={st?.remoteLoading ? t('explorer.remoteStop') : svn ? t('explorer.remoteTipSvn') : t('explorer.remoteTip')}
        onclick={() => (st?.remoteLoading ? cancelRemote(repo.id) : void refreshRemote(repo, true))}
        data-explorer-remote
      >
        {#if st?.remoteLoading}<LoaderCircle size={12} class="animate-spin motion-reduce:animate-none" aria-hidden="true" />{:else}<RefreshCw size={12} aria-hidden="true" />{/if}
        {t('explorer.remoteBtn')}
      </button>
    </div>

    {#if st?.error && !st.entries}
      <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-[12px]" role="alert">
        <TriangleAlert size={16} class="text-deleted" aria-hidden="true" />
        <div class="font-medium text-fg">{t('explorer.failed')}</div>
        <div class="line-clamp-3 break-words text-muted">{translateError(st.error)}</div>
        <button type="button" class={btn} onclick={() => void loadTree(repo)}>{t('explorer.retry')}</button>
      </div>
    {:else if !st?.entries}
      <div class="flex flex-1 items-center justify-center gap-2 text-[12px] text-muted" role="status">
        <LoaderCircle size={16} class="animate-spin motion-reduce:animate-none" aria-hidden="true" />{t('explorer.loading')}
      </div>
    {:else}
      <div class="flex min-h-0 flex-1 flex-col overflow-x-auto overflow-y-hidden">
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
        <div
          bind:this={grid}
          class:filtered-changes={hidden > 0}
          class="flex min-h-0 flex-1 flex-col outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--focus-ring)]"
          style="min-width: {total}px"
          role="grid"
          tabindex="0"
          aria-label={t('explorer.filesAria')}
          aria-multiselectable="true"
          aria-rowcount={rows.length + 1}
          aria-colcount={columns.length}
          aria-keyshortcuts="Shift+F10"
          aria-activedescendant={focusIndex >= 0 ? rowId(focusIndex) : undefined}
          onkeydown={onKey}
        >
          <div role="row" aria-rowindex={1} class="ehead" style="grid-template-columns: {template}; width: 100%">
            {#each columns as c (c)}
              {@const sorted = st.sort.col === c}
              <div role="columnheader" class="hcell" aria-sort={sorted ? (st.sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}>
                <button type="button" class="hbtn" onclick={() => setSort(repo.id, c)}>
                  <span class="truncate">{colLabel(c)}</span>
                  {#if sorted}{#if st.sort.dir === 'asc'}<ChevronUp size={12} aria-hidden="true" />{:else}<ChevronDown size={12} aria-hidden="true" />{/if}{/if}
                </button>
                <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
                <div
                  class="grip"
                  role="separator"
                  tabindex="0"
                  aria-orientation="vertical"
                  aria-label={t('explorer.resizeCol', { name: colLabel(c) })}
                  aria-valuenow={widths?.[c]}
                  aria-valuemin={MIN_WIDTH}
                  aria-valuemax={MAX_WIDTH}
                  onpointerdown={(e) => resizeDown(e, c)}
                  onpointermove={resizeMove}
                  onpointerup={resizeUp}
                  onkeydown={(e) => resizeKey(e, c)}
                ></div>
              </div>
            {/each}
          </div>
          <div class="min-h-0 flex-1">
            {#if rows.length}
              <VirtualList count={rows.length} rowHeight={ROW} {row} scrollToIndex={focusIndex} scrollKey={st.scrollReq} onRange={(start, end) => (range = { start, end })} />
            {:else}
              <div role="row" class="flex h-full items-center justify-center p-6 text-[12px] text-muted">
                <div role="gridcell" aria-colspan={columns.length}>{t('explorer.empty')}</div>
              </div>
            {/if}
          </div>
        </div>
      </div>
    {/if}

    <div class="flex h-[24px] shrink-0 items-center gap-3 border-t border-line px-2 text-[11.5px] text-muted" data-explorer-status>
      <span role="status" class="tabular-nums" data-explorer-count>{tn('explorer.rows', rows.length)}{#if (st?.selected.length ?? 0) > 1} · {t('explorer.selected', { n: st!.selected.length })}{/if}</span>
      {#if hidden > 0}<span class="text-modified" data-explorer-hidden>{tn('explorer.hiddenChanged', hidden)} — <button type="button" class="underline" onclick={showHidden}>{t('explorer.hiddenShow')}</button></span>{/if}
      {#if st?.truncated}<span class="text-modified">{t('explorer.truncated', { n: (st.entries?.length ?? 0).toLocaleString() })}</span>{/if}
      {#if st?.remoteError}<span class="truncate text-deleted" role="alert" title={translateError(st.remoteError)}>{t('explorer.remoteFailed')}: {translateError(st.remoteError)}</span>{/if}
      {#if st?.loading && st.entries}<LoaderCircle size={12} class="ml-auto animate-spin motion-reduce:animate-none" aria-label={t('explorer.loading')} />{/if}
    </div>
  {/if}
</div>

{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={grid ?? null} onclose={() => (ctx = null)} />
{/if}

<style>
  .filtered-changes {
    background: color-mix(in srgb, var(--deleted) 6%, transparent);
  }
  .ehead,
  .erow {
    display: grid;
    align-items: center;
    font-size: 12.5px;
  }
  .ehead {
    height: 26px;
    flex-shrink: 0;
    border-bottom: 1px solid var(--border-panel);
    background: var(--surface-2);
    color: var(--text-muted);
    font-size: 12px;
  }
  .hcell {
    position: relative;
    display: flex;
    height: 100%;
    min-width: 0;
    align-items: center;
  }
  .hbtn {
    display: flex;
    height: 100%;
    min-width: 0;
    flex: 1;
    align-items: center;
    gap: 4px;
    padding: 0 8px;
    text-align: left;
    font-weight: 500;
  }
  .hbtn:hover {
    color: var(--text);
    background: var(--hover);
  }
  .grip {
    position: absolute;
    top: 4px;
    bottom: 4px;
    right: -3px;
    z-index: 1;
    width: 6px;
    cursor: col-resize;
    border-right: 1px solid var(--border);
    margin-right: 3px;
  }
  .grip:hover {
    border-right-color: var(--accent);
  }
  .erow {
    height: 26px;
    color: var(--text);
    cursor: default;
  }
  .erow:hover {
    background: var(--hover);
  }
  .erow.sel {
    background: var(--selection);
    color: var(--selection-text);
  }
  /* Keyboard focus is an outline (while the grid has focus); a fill means selected, nothing else. */
  [role='grid']:focus .erow.focus {
    outline: 2px solid var(--focus-ring);
    outline-offset: -2px;
  }
  .cell {
    display: flex;
    min-width: 0;
    align-items: center;
    overflow: hidden;
    padding: 0 8px;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  /* Status badge in the Local State column: the Changes list's chip (contrast-tested letters on chip-bg). */
  .sbadge {
    display: inline-flex;
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    border-radius: 4px;
    background: var(--chip-bg);
    box-shadow: inset 0 0 0 1px var(--chip-border);
    font-family: var(--font-mono);
    font-size: 10px;
    font-weight: 700;
    line-height: 1;
  }
  .sbadge.blank {
    background: none;
    box-shadow: none;
  }
  /* State filter chips: a dot in the state's colour; on = the state's border and a light tint of it. */
  .stbtn {
    display: inline-flex;
    height: 24px;
    align-items: center;
    gap: 5px;
    border-radius: 9999px;
    border: 1px solid var(--border);
    padding: 0 9px 0 8px;
    font-size: 12px;
    color: var(--text-muted);
    background: transparent;
  }
  .stbtn:hover {
    background: var(--hover);
  }
  .stbtn.on {
    border-color: color-mix(in srgb, var(--state) 65%, var(--border));
    background: color-mix(in srgb, var(--state) 12%, var(--surface-1));
    color: var(--text);
  }
  .sdot {
    width: 7px;
    height: 7px;
    flex-shrink: 0;
    border-radius: 9999px;
    box-shadow: inset 0 0 0 1.5px var(--state);
  }
  .stbtn.on .sdot {
    background: var(--state);
  }
  .stbtn:focus-visible,
  .mi:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .mi {
    display: flex;
    width: 100%;
    align-items: center;
    gap: 6px;
    border-radius: 5px;
    padding: 3px 8px;
    text-align: left;
    color: var(--text);
  }
  .mi:hover,
  .mi:focus {
    background: var(--hover);
  }
  .ck {
    display: inline-block;
    width: 12px;
    color: var(--accent);
  }
</style>
