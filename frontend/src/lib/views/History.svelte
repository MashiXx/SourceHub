<script lang="ts">
  import { untrack } from 'svelte'
  import { Cloud, GitBranch, Search, Tag, TriangleAlert, X } from '@lucide/svelte'
  import { api, type Commit, type RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import { fileViews } from '../file-views.svelte'
  import { fullDateTime, relativeTime } from '../format'
  import { refChip, type RefKind } from '../ops'
  import SplitPane from '../components/SplitPane.svelte'
  import VirtualList from '../components/VirtualList.svelte'
  import GraphCell from '../components/GraphCell.svelte'
  import CommitDetail from './CommitDetail.svelte'
  import ContextMenu, { type ContextMenuItem } from '../components/ContextMenu.svelte'
  import { commitMenuItems, historySelection } from '../history-edit.svelte'
  import type { SearchKind } from './history-store.svelte'
  import { repoHistory } from './history-pager'
  import { GRAPH_LANE_W } from './graph-layout'
  import { t, translateError } from '../i18n/index.svelte'
  import { commitOptionId } from '../a11y/labels'
  import { repoCaps } from '../vcs-ui'
  import { historyRows } from './history-logic'

  const uid = $props.id()
  /** `detail`: show the selected commit under the list (off while the commit-detail panel is in the dock). */
  let { repo, detail = true }: { repo: RepoInfo; detail?: boolean } = $props()

  // Rows, paging, selection and errors live in a per-repo store, so remounting this view
  // (hidden tabs are unmounted) needs no reload when nothing changed.
  const pager = repoHistory(untrack(() => repo))
  const commits = $derived(pager.commits)
  const loading = $derived(pager.loading)
  const loaded = $derived(pager.loaded)
  const error = $derived(pager.error)
  const moreError = $derived(pager.moreError)
  const selectedHash = $derived(pager.selectedHash)
  const remotes = $derived(pager.remotes)
  const now = $derived(pager.now)
  const searching = $derived(pager.query.search !== '')
  // The graph needs the contiguous history; a filtered list has gaps, so it is hidden while searching.
  const graph = $derived(searching ? null : pager.graph)
  const graphLanes = $derived(Math.min(12, Math.max(2, graph?.state.maxLanes ?? 1)))
  const graphW = $derived(graphLanes * GRAPH_LANE_W)
  const cols = $derived(`${graph ? graphW + 'px ' : ''}minmax(0,1fr) 160px 104px 72px`)

  // Git only: dirty tree on top and unpushed marks. The unpushed hashes come from the backend
  // (`@{upstream}..HEAD`): this list also holds other branches, so "the first n rows" would be wrong.
  const status = $derived(ui.status[repo.id])
  const gitOnly = $derived(repoCaps(repo).push)
  let unpushed = $state<ReadonlySet<string>>(new Set())
  let unpushedGen = 0
  $effect(() => {
    const id = repo.id
    void ui.refsVersion[id]
    const st = ui.status[id]
    const want = gitOnly && !!st && !!st.upstream && !st.detached && st.ahead > 0
    void st?.ahead
    const gen = ++unpushedGen
    if (!want) {
      unpushed = new Set()
      return
    }
    api.unpushedCommits(id).then(
      (hs) => { if (gen === unpushedGen) unpushed = new Set(hs ?? []) },
      () => { if (gen === unpushedGen) unpushed = new Set() }, // marks are optional: degrade quietly
    )
  })
  const extras = $derived(
    gitOnly
      ? historyRows(commits, { dirty: searching ? 0 : (status?.staged?.length ?? 0) + (status?.unstaged?.length ?? 0), unpushed, behind: 0 })
      : [],
  )
  const worktree = $derived(extras[0]?.kind === 'worktree' ? extras[0] : null)

  let term = $state(untrack(() => pager.query.search))
  let kind = $state<SearchKind>(untrack(() => pager.query.kind))
  let searchEl = $state<HTMLInputElement>()
  let timer: ReturnType<typeof setTimeout> | undefined
  const kinds: SearchKind[] = ['all', 'message', 'author', 'hash']

  function applySearch() {
    clearTimeout(timer)
    void pager.setQuery({ search: term, kind })
  }
  function onSearchInput() {
    clearTimeout(timer)
    timer = setTimeout(applySearch, 300)
  }
  function clearSearch() {
    term = ''
    applySearch()
    searchEl?.focus()
  }
  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault()
      applySearch()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      if (term) clearSearch()
      else listEl?.focus()
    }
  }
  function onWindowKey(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'f' && searchEl && searchEl.offsetParent !== null) {
      // Only while this view is the visible one (hidden views stay mounted).
      e.preventDefault()
      searchEl?.focus()
      searchEl?.select()
    }
  }
  $effect(() => () => clearTimeout(timer))

  let listEl = $state<HTMLDivElement>()
  let retrying = $state(false)

  const selectedIndex = $derived(selectedHash ? commits.findIndex((c) => c.hash === selectedHash) : -1)
  const selected = $derived(selectedIndex >= 0 ? commits[selectedIndex] : null)

  // The "Interactive rebase" command works on the selected commit while this view is shown.
  $effect(() => {
    const id = repo.id
    historySelection[id] = selected
    return () => {
      historySelection[id] = null
    }
  })

  const loadMore = () => pager.loadMore()

  async function retry() {
    retrying = true
    try {
      await pager.reload()
    } finally {
      retrying = false
    }
  }

  async function loadRemotes() {
    try {
      const bs = (await api.branches(repo.id)) ?? []
      const names = new Set<string>()
      for (const b of bs) if (b.remote && b.name.includes('/')) names.add(b.name.slice(0, b.name.indexOf('/')))
      if (names.size) pager.remotes = [...names]
    } catch {
      /* keep defaults */
    }
  }

  // Reload when refs/history may have changed (repo:changed with refs: true, manual refresh).
  // Working-tree-only changes don't touch history. A remount with unchanged refs keeps the rows.
  $effect(() => {
    const v = ui.refsVersion[repo.id] ?? 0
    untrack(() => {
      if (pager.loaded && pager.refsVersion === v && !pager.error) return
      pager.refsVersion = v
      void pager.reload()
      void loadRemotes()
    })
  })

  // "Show in History" (blame gutter, file history): select that commit, searching for it by hash
  // when it is not in the loaded pages.
  $effect(() => {
    const h = fileViews.jump[repo.id]
    if (!h) return
    untrack(() => void revealCommit(h))
  })

  async function revealCommit(hash: string) {
    fileViews.jump[repo.id] = undefined
    if (!pager.loaded) await pager.reload()
    if (searching) {
      term = ''
      await pager.setQuery({ search: '', kind })
    }
    if (!pager.commits.some((c) => c.hash === hash)) {
      term = hash
      kind = 'hash'
      await pager.setQuery({ search: hash, kind: 'hash' })
    }
    if (pager.commits.some((c) => c.hash === hash)) pager.selectedHash = hash
  }

  function move(delta: number) {
    if (!commits.length) return
    const i = Math.max(0, Math.min(commits.length - 1, (selectedIndex < 0 ? -1 : selectedIndex) + delta))
    pager.selectedHash = commits[i].hash
  }

  // ---- commit context menu (right click, Menu key / Shift+F10 on the selected row)
  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string } | null>(null)

  function openMenu(c: Commit, x: number, y: number) {
    const items = commitMenuItems(repo, c)
    if (items.length) ctx = { x, y, items, label: t('history.menuAria', { hash: c.shortHash }) }
  }

  function onRowMenu(e: MouseEvent, c: Commit) {
    e.preventDefault()
    pager.selectedHash = c.hash
    listEl?.focus()
    openMenu(c, e.clientX, e.clientY)
  }

  function onKey(e: KeyboardEvent) {
    if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') {
      e.preventDefault()
      if (!selected) return
      const row = document.getElementById(commitOptionId(repo.id, selected.hash, uid))
      const r = (row ?? listEl)?.getBoundingClientRect()
      if (r) openMenu(selected, r.left + 48, row ? r.bottom : r.top + 8)
      return
    }
    const page = Math.max(1, Math.floor((listEl?.clientHeight ?? 280) / 28) - 2)
    const keys: Record<string, number> = {
      ArrowDown: 1, ArrowUp: -1, PageDown: page, PageUp: -page, Home: -Infinity, End: Infinity,
    }
    const d = keys[e.key]
    if (d === undefined) return
    e.preventDefault()
    if (d === -Infinity) pager.selectedHash = commits[0]?.hash ?? null
    else if (d === Infinity) pager.selectedHash = commits[commits.length - 1]?.hash ?? null
    else move(d)
  }

</script>

<svelte:window onkeydown={onWindowKey} />

{#snippet commitRow(i: number)}
  {@const c = commits[i]}
  {#if c}
    {@const sel = c.hash === selectedHash}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_interactive_supports_focus -->
    <div
      role="option"
      id={commitOptionId(repo.id, c.hash, uid)}
      aria-selected={sel}
      aria-posinset={i + 1}
      aria-setsize={commits.length}
      data-unpushed={unpushed.has(c.hash) ? '' : undefined}
      class="grid h-7 cursor-default items-center gap-3 px-3 {sel ? 'bg-selection text-selection-fg' : 'hover:bg-hover'}"
      class:unpushed={unpushed.has(c.hash)}
      style="grid-template-columns: {cols}"
      onclick={() => {
        pager.selectedHash = c.hash
        listEl?.focus()
      }}
      oncontextmenu={(e) => onRowMenu(e, c)}
    >
      {#if graph && graph.rows[i]}
        <GraphCell row={graph.rows[i]} lanes={graphLanes} merge={(c.parents?.length ?? 0) > 1} />
      {/if}
      <div class="flex min-w-0 items-center gap-1.5">
        {#each c.refs ?? [] as r (r)}
          {@const chip = refChip(r, remotes)}
          <span
            class="ref-chip ref-{chip.kind}"
            title={r}
          >
            {#if chip.kind === 'tag'}<Tag size={10} strokeWidth={2.25} />
            {:else if chip.kind === 'remote'}<Cloud size={10} strokeWidth={2.25} />
            {:else}<GitBranch size={10} strokeWidth={2.25} />{/if}
            <span class="truncate">{chip.label}</span>
          </span>
        {/each}
        {#if unpushed.has(c.hash)}<span class="sr-only">{t('history.unpushed')}: </span>{/if}
        <span class="truncate {!sel && (c.parents?.length ?? 0) > 1 ? 'text-muted' : ''}" title={c.subject}>{c.subject}</span>
      </div>
      <div class="truncate text-[12px] text-muted" title="{c.author} <{c.email}>">{c.author}</div>
      <div class="truncate text-[12px] text-muted" title={fullDateTime(c.time)}>{relativeTime(c.time, now)}</div>
      <div class="truncate font-mono text-[12px] text-muted">{c.shortHash}</div>
    </div>
  {/if}
{/snippet}

{#snippet listPane()}
  <div class="flex h-full flex-col bg-surface-1">
    <div class="flex h-10 shrink-0 items-center gap-2 bg-surface-2 px-3" role="search">
      <div class="relative flex min-w-0 max-w-[420px] flex-1 items-center">
        <Search size={14} class="pointer-events-none absolute left-2 text-muted" aria-hidden="true" />
        <input
          bind:this={searchEl}
          bind:value={term}
          type="text"
          spellcheck="false"
          autocomplete="off"
          class="h-7 w-full rounded-[6px] border border-line bg-surface-1 pr-7 pl-7 text-[12px] text-fg placeholder:text-muted focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-focus"
          placeholder={t('history.search.placeholder')}
          aria-label={t('history.search.label')}
          oninput={onSearchInput}
          onkeydown={onSearchKey}
        />
        {#if term}
          <button
            type="button"
            class="absolute right-1 grid h-5 w-5 place-items-center rounded text-muted hover:bg-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-focus"
            aria-label={t('history.search.clear')}
            title={t('history.search.clear')}
            onclick={clearSearch}><X size={13} aria-hidden="true" /></button
          >
        {/if}
      </div>
      <select
        bind:value={kind}
        class="h-7 rounded-[6px] border border-line bg-surface-1 px-1.5 text-[12px] text-fg focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-focus"
        aria-label={t('history.search.kind')}
        title={t('history.search.kind')}
        onchange={() => term.trim() && applySearch()}
      >
        {#each kinds as k (k)}<option value={k}>{t(`history.search.${k}`)}</option>{/each}
      </select>
      {#if searching}
        <span class="min-w-0 truncate text-[12px] text-muted" title={pager.query.search}>{t('history.search.count', { term: pager.query.search })}</span>
      {/if}
    </div>
    <div
      class="section-header grid h-8 shrink-0 items-center gap-3 border-b border-line bg-surface-2 px-3"
      style="grid-template-columns: {cols}"
    >
      {#if graph}<div aria-hidden="true" title={t('history.graph')}></div>{/if}
      <div class="truncate">{t('history.subject')}</div>
      <div class="truncate">{t('history.author')}</div>
      <div class="truncate">{t('history.date')}</div>
      <div class="truncate">{t('history.commit')}</div>
    </div>
    {#if worktree}
      <button
        type="button"
        class="worktree-row grid h-7 w-full shrink-0 cursor-default items-center gap-3 border-b border-line bg-surface-2 px-3 text-left hover:bg-hover focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus"
        style="grid-template-columns: {cols}"
        title={t('history.worktreeTitle')}
        onclick={() => (ui.view[repo.id] = 'changes')}
      >
        {#if graph}<span class="worktree-dot" aria-hidden="true"></span>{/if}
        <span class="truncate font-medium text-modified">{t('history.worktree', { n: worktree.count })}</span>
      </button>
    {/if}
    {#if error && commits.length}
      <div class="flex shrink-0 items-start gap-2 border-b border-line bg-surface-2 px-3 py-2 text-[12px]" role="alert">
        <TriangleAlert size={14} class="mt-px shrink-0 text-deleted" aria-hidden="true" />
        <div class="min-w-0 flex-1">
          <div class="font-medium text-fg">{t('history.staleFailed')}</div>
          <div class="mt-0.5 line-clamp-2 break-words text-muted select-text" title={translateError(error)}>{translateError(error)}</div>
        </div>
        <button
          type="button"
          class="h-[22px] shrink-0 rounded-[6px] border border-line px-2 text-[12px] text-fg hover:bg-surface-3 disabled:opacity-40"
          disabled={retrying || loading}
          onclick={retry}>{t('history.retry')}</button
        >
      </div>
    {/if}
    {#if error && !commits.length}
      <div class="flex min-h-0 flex-1 flex-col items-start gap-2 p-4 text-[12px]" role="alert">
        <div class="text-deleted select-text">{t('history.loadFailed', { error: translateError(error) })}</div>
        <button
          type="button"
          class="h-[22px] rounded-[6px] border border-line px-2 text-[12px] text-fg hover:bg-surface-3 disabled:opacity-40"
          disabled={retrying || loading}
          onclick={retry}>{t('history.retry')}</button
        >
      </div>
    {:else if loaded && !commits.length}
      <div class="flex min-h-0 flex-1 items-center justify-center text-muted">
        {searching ? t('history.search.none', { term: pager.query.search }) : t('history.empty')}
      </div>
    {:else}
      <div
        bind:this={listEl}
        class="relative min-h-0 flex-1 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus"
        tabindex="0"
        role="listbox"
        aria-label={t('history.aria')}
        aria-busy={loading}
        aria-activedescendant={selectedIndex >= 0 && selectedHash ? commitOptionId(repo.id, selectedHash, uid) : undefined}
        onkeydown={onKey}
      >
        <VirtualList count={commits.length} rowHeight={28} row={commitRow} onEndReached={loadMore} scrollToIndex={selectedIndex} />
        {#if loading && commits.length}
          <div class="pointer-events-none absolute right-3 bottom-2 rounded-md border border-line bg-surface-2 px-2 py-0.5 text-[12px] text-muted shadow-pop">
            {t('history.loadingMore')}
          </div>
        {/if}
      </div>
    {/if}
    {#if moreError}
      <div class="flex h-8 shrink-0 items-center gap-2 border-t border-line bg-surface-2 px-3 text-[12px]" role="alert">
        <TriangleAlert size={14} class="shrink-0 text-deleted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-fg" title={translateError(moreError)}>{t('history.moreFailed')}</span>
        <button
          type="button"
          class="h-[22px] shrink-0 rounded-[6px] border border-line px-2 text-[12px] text-fg hover:bg-surface-3 disabled:opacity-40"
          disabled={loading}
          onclick={() => pager.retryMore()}>{t('history.retry')}</button
        >
      </div>
    {/if}
  </div>
{/snippet}

{#snippet detailPane()}
  <CommitDetail {repo} commit={selected} />
{/snippet}

{#if detail}
  <SplitPane name="history" direction="v" initial={380} min={140} a={listPane} b={detailPane} />
{:else}
  {@render listPane()}
{/if}
{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={listEl ?? null} onclose={() => (ctx = null)} />
{/if}

<style>
  /* Unpushed commits: an orange (amber) mark on the row's left edge. */
  .unpushed {
    box-shadow: inset 3px 0 0 var(--modified);
  }
  .worktree-dot {
    justify-self: center;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--modified);
  }
  /* Ref chips: neutral fill, semantic text + icon (readable on plain, hover and selected rows). */
  .ref-chip {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: 3px;
    max-width: 180px;
    height: 20px;
    padding: 0 6px;
    border: 1px solid var(--chip-border);
    border-radius: 5px;
    background: var(--chip-bg);
    font-size: var(--fs-meta);
    font-weight: 500;
    line-height: 1;
    color: var(--text);
  }
  .ref-head {
    font-weight: 600;
  }
  .ref-head :global(svg) {
    color: var(--accent);
  }
  /* Neutral chip text; the kind is carried by the icon color. */
  .ref-branch :global(svg) {
    color: var(--added);
  }
  .ref-remote :global(svg) {
    color: var(--renamed);
  }
  .ref-tag :global(svg) {
    color: var(--modified);
  }
</style>
