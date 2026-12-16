<script lang="ts">
  import { ChevronRight, Cloud, FileDiff, Folder, FolderTree, Archive, GitBranch, GitFork, History, Tag } from '@lucide/svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { api, errText, type Branch, type RepoInfo, type Stash } from '../api'
  import { ui, type View } from '../state.svelte'
  import { t, translateError } from '../i18n/index.svelte'
  import { withAuthRetry } from '../auth.svelte'
  import { repoCaps, repoKind } from '../vcs-ui'
  import { slideT } from '../motion'
  import ContextMenu, { type ContextMenuItem } from './ContextMenu.svelte'
  import { checkoutBranch, openRefDialog, refMenuItems } from '../ref-actions.svelte'
  import { branchUrl, loadLayout, openSvnDialog, startSwitchTo, svnLayouts, svnRefItems } from '../svn-ops.svelte'
  import { openStashDialog, showStash, stashMenuItems, stashState, stashTitle } from '../stash.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  interface Node {
    key: string
    label: string
    branch?: Branch
    children: Node[]
  }

  let branches = $state<Branch[]>([])
  let loadError = $state('')
  let loaded = $state(false)
  const collapsed = new SvelteSet<string>()

  const status = $derived(ui.status[repo.id])
  const view = $derived(ui.view[repo.id] ?? 'changes')
  const changeCount = $derived(status ? (status.staged?.length ?? 0) + (status.unstaged?.length ?? 0) : 0)

  let seq = 0
  $effect(() => {
    void ui.refsVersion[repo.id] // branches change only with refs
    const id = repo.id
    const my = ++seq
    if (!repoCaps(repo).branches) {
      branches = []
      loaded = true
      return
    }
    if (repoCaps(repo).svnBranch) void loadLayout(id)
    withAuthRetry(id, () => api.branches(id), { background: true })
      .then((list) => {
        if (my !== seq) return
        branches = list ?? []
        loadError = ''
      })
      .catch((e) => {
        if (my === seq) loadError = errText(e)
      })
      .finally(() => {
        if (my === seq) loaded = true
      })
  })

  // ---- stashes (Git): loaded with the refs, newest first (stash@{0})
  let stashError = $state('')
  let stashLoaded = $state(false)
  let stashSeq = 0
  const stashes = $derived(stashState.list[repo.id] ?? [])
  $effect(() => {
    void ui.refsVersion[repo.id]
    const id = repo.id
    const my = ++stashSeq
    if (!repoCaps(repo).stash) {
      stashLoaded = true
      return
    }
    withAuthRetry(id, () => api.stashList(id), { background: true })
      .then((list) => {
        if (my !== stashSeq) return
        stashState.list[id] = list ?? []
        stashError = ''
        // A selected stash that is gone (popped/dropped elsewhere): leave its view.
        const sel = stashState.selected[id]
        if (sel && !stashState.list[id].some((s) => s.hash === sel)) {
          stashState.selected[id] = null
          if (ui.view[id] === 'stash') ui.view[id] = 'changes'
        }
      })
      .catch((e) => {
        if (my === stashSeq) stashError = errText(e)
      })
      .finally(() => {
        if (my === stashSeq) stashLoaded = true
      })
  })

  function openStashMenu(e: MouseEvent | KeyboardEvent, s: Stash, el: HTMLElement) {
    e.preventDefault()
    e.stopPropagation()
    let x: number, y: number
    if (e instanceof MouseEvent && e.type === 'contextmenu' && (e.clientX || e.clientY)) {
      x = e.clientX
      y = e.clientY
    } else {
      const r = el.getBoundingClientRect()
      x = r.left + 24
      y = r.bottom
    }
    ctx = { x, y, items: stashMenuItems(repo, s), label: stashTitle(s), from: el }
  }

  function stashKey(e: KeyboardEvent, s: Stash) {
    if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') openStashMenu(e, s, e.currentTarget as HTMLElement)
  }

  /** Split names on "/" into a tree; groups first, then leaves, each alphabetical. */
  function buildTree(list: Branch[], prefix: string): Node[] {
    const root: Node = { key: prefix, label: '', children: [] }
    for (const b of list) {
      const parts = b.name.split('/')
      let cur = root
      parts.forEach((p, i) => {
        const key = `${cur.key}/${p}`
        if (i === parts.length - 1) {
          cur.children.push({ key, label: p, branch: b, children: [] })
          return
        }
        let next = cur.children.find((c) => !c.branch && c.label === p)
        if (!next) {
          next = { key, label: p, children: [] }
          cur.children.push(next)
        }
        cur = next
      })
    }
    const sort = (ns: Node[]) => {
      ns.sort((a, b) => (!a.branch === !b.branch ? a.label.localeCompare(b.label) : a.branch ? 1 : -1))
      ns.forEach((n) => sort(n.children))
    }
    sort(root.children)
    return root.children
  }

  const local = $derived(branches.filter((b) => !b.remote && !b.tag))
  const remote = $derived(branches.filter((b) => b.remote))
  const tags = $derived(branches.filter((b) => b.tag))
  const caps = $derived(repoCaps(repo))
  const svn = $derived(repoKind(repo) === 'svn')
  const layout = $derived(svnLayouts[repo.id] ?? null)
  /** SVN has no remotes; repos without branch support show no ref sections at all. */
  const showRemotes = $derived(repoKind(repo) !== 'svn' || remote.length > 0)
  const allSections = $derived([
    { key: 'branches', title: t('sidebar.branches'), count: local.length, nodes: buildTree(local, 'l'), empty: t('sidebar.noBranches') },
    { key: 'remotes', title: t('sidebar.remotes'), count: remote.length, nodes: buildTree(remote, 'r'), empty: t('sidebar.noRemotes') },
    {
      key: 'tags',
      title: t('sidebar.tags'),
      count: tags.length,
      nodes: [...tags].sort((a, b) => b.name.localeCompare(a.name, undefined, { numeric: true })).map((b) => ({ key: `t/${b.name}`, label: b.name, branch: b, children: [] })),
      empty: t('sidebar.noTags'),
    },
  ])
  const sections = $derived(caps.branches ? allSections.filter((s) => s.key !== 'remotes' || showRemotes) : [])

  // ---- ref context menu (right click, Menu key / Shift+F10) and double-click checkout
  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string; from: HTMLElement } | null>(null)

  function openRefMenu(e: MouseEvent | KeyboardEvent, b: Branch, el: HTMLElement) {
    const items = svn ? svnRefItems(repo, b, layout) : refMenuItems(repo, b, branches)
    if (!items.length) return
    e.preventDefault()
    e.stopPropagation()
    let x: number, y: number
    if (e instanceof MouseEvent && e.type === 'contextmenu' && (e.clientX || e.clientY)) {
      x = e.clientX
      y = e.clientY
    } else {
      const r = el.getBoundingClientRect()
      x = r.left + 24
      y = r.bottom
    }
    ctx = { x, y, items, label: b.name, from: el }
  }

  function openSectionMenu(e: MouseEvent, key: string) {
    const items: ContextMenuItem[] = []
    if (key === 'branches' && caps.branchOps)
      items.push({ label: t('refs.newBranch'), run: () => openRefDialog({ repoId: repo.id, mode: 'branch', target: '' }) })
    if (key === 'branches' && caps.svnBranch)
      items.push({ label: t('svn.sidebar.newBranch'), run: () => openSvnDialog({ repoId: repo.id, mode: 'branch' }) })
    if (key === 'tags' && caps.svnBranch)
      items.push({ label: t('svn.sidebar.newTag'), run: () => openSvnDialog({ repoId: repo.id, mode: 'tag' }) })
    if (key === 'stashes' && caps.stash) items.push({ label: t('cmd.repo.stash'), run: () => openStashDialog(repo.id) })
    if (key === 'tags' && caps.tags) items.push({ label: t('refs.newTag'), run: () => openRefDialog({ repoId: repo.id, mode: 'tag', target: '' }) })
    if (!items.length) return
    e.preventDefault()
    ctx = { x: e.clientX, y: e.clientY, items, label: t(`sidebar.${key}`), from: e.currentTarget as HTMLElement }
  }

  function refKey(e: KeyboardEvent, b: Branch) {
    const el = e.currentTarget as HTMLElement
    if ((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu') openRefMenu(e, b, el)
    else if (e.key === 'Enter' && !b.tag && caps.branchOps) {
      e.preventDefault()
      void checkoutBranch(repo, b)
    } else if (e.key === 'Enter' && svn) {
      e.preventDefault()
      switchTo(b)
    }
  }

  /** SVN: switch the working copy to a listed branch / tag / trunk (standard layout only). */
  function switchTo(b: Branch) {
    const url = branchUrl(layout, b)
    if (url && !b.current && caps.svnBranch) void startSwitchTo(repo, url)
  }

  function toggle(key: string) {
    if (collapsed.has(key)) collapsed.delete(key)
    else collapsed.add(key)
  }

  function setView(v: View) {
    ui.view[repo.id] = v
  }

  /** Row indent: 8px base + 16px per level. */
  const pad = (depth: number) => 8 + depth * 16
</script>

{#snippet tree(nodes: Node[], depth: number, section: string)}
  {#each nodes as n (n.key)}
    {#if n.branch}
      {@const b = n.branch}
      <button
        type="button"
        class="row text-left {b.current ? 'current' : ''}"
        style="padding-left: {pad(depth) + 16}px"
        title={b.upstream ? `${b.name} → ${b.upstream}` : b.name}
        aria-haspopup={caps.branchOps || caps.tags || caps.svnBranch ? 'menu' : undefined}
        aria-keyshortcuts="Shift+F10"
        oncontextmenu={(e) => openRefMenu(e, b, e.currentTarget as HTMLElement)}
        onkeydown={(e) => refKey(e, b)}
        ondblclick={() => (svn ? switchTo(b) : !b.tag && caps.branchOps && void checkoutBranch(repo, b))}
      >
        {#if section === 'tags'}
          <Tag size={14} class="shrink-0 text-muted" />
        {:else}
          <GitBranch size={14} class="shrink-0 {b.current ? 'text-accent' : 'text-muted'}" />
        {/if}
        <span class="truncate">{n.label}</span>
        {#if b.current}<span class="sr-only">{t('sidebar.currentBranch')}</span>{/if}
      </button>
    {:else}
      {@const open = !collapsed.has(n.key)}
      <button
        class="row text-left"
        style="padding-left: {pad(depth)}px"
        title={n.label}
        aria-expanded={open}
        onclick={() => toggle(n.key)}
      >
        <span class="grid w-4 shrink-0 place-items-center text-muted">
          <ChevronRight size={12} class="chev {open ? 'open' : ''}" />
        </span>
        {#if section === 'remotes' && depth === 0}
          <Cloud size={14} class="shrink-0 text-muted" />
        {:else}
          <Folder size={14} class="shrink-0 text-muted" />
        {/if}
        <span class="truncate">{n.label}</span>
      </button>
      {#if open}
        <div transition:slideT>{@render tree(n.children, depth + 1, section)}</div>
      {/if}
    {/if}
  {/each}
{/snippet}

<aside class="flex h-full flex-col bg-surface-0">
  <nav class="flex flex-col gap-px p-2">
    <button class="nav {view === 'changes' ? 'on' : ''}" onclick={() => setView('changes')} title={t('nav.changesTip')}>
      <FileDiff size={15} class="shrink-0" />
      <span class="truncate">{t('nav.changes')}</span>
      {#if changeCount > 0}{#key changeCount}<span class="count-pop ml-auto pill">{changeCount}</span>{/key}{/if}
    </button>
    <button class="nav {view === 'history' ? 'on' : ''}" onclick={() => setView('history')} title={t('nav.historyTip')}>
      <History size={15} class="shrink-0" />
      <span class="truncate">{t('nav.history')}</span>
    </button>
    {#if caps.repoBrowser}
      <button class="nav {view === 'repoBrowser' ? 'on' : ''}" onclick={() => setView('repoBrowser')} title={t('nav.browserTip')}>
        <FolderTree size={15} class="shrink-0" />
        <span class="truncate">{t('nav.browser')}</span>
      </button>
      <button class="nav {view === 'revGraph' ? 'on' : ''}" onclick={() => setView('revGraph')} title={t('nav.graphTip')}>
        <GitFork size={15} class="shrink-0" />
        <span class="truncate">{t('nav.graph')}</span>
      </button>
    {/if}
  </nav>

  <div class="mx-2 h-px bg-line"></div>

  <div class="min-h-0 flex-1 overflow-y-auto pt-1 pb-3">
    {#if loadError}
      <div class="px-3 py-2 text-[12px] text-deleted" title={translateError(loadError)}>{t('sidebar.loadFailed')}</div>
    {/if}
    {#each sections as s (s.key)}
      {@const open = !collapsed.has(`sec:${s.key}`)}
      <button
        class="sec section-label"
        aria-expanded={open}
        onclick={() => toggle(`sec:${s.key}`)}
        oncontextmenu={(e) => openSectionMenu(e, s.key)}
      >
        <span class="grid w-4 shrink-0 place-items-center">
          <ChevronRight size={12} class="chev {open ? 'open' : ''}" />
        </span>
        <span>{s.title}</span>
        <span class="sec-count ml-auto tabular-nums">{loaded ? s.count : ''}</span>
      </button>
      {#if open}
        <div transition:slideT>
          {#if s.nodes.length}
            {@render tree(s.nodes, 0, s.key)}
          {:else if loaded && !loadError}
            <div class="row text-[12px] italic text-muted" style="padding-left: {pad(0) + 16}px">{s.empty}</div>
          {/if}
        </div>
      {/if}
    {/each}
    {#if svn && layout && !layout.standard && loaded}
      <div class="px-3 pt-2 text-[12px] italic text-muted" data-testid="svn-nonstandard-note">{t('svn.sidebar.nonStandard')}</div>
    {/if}
    {#if caps.stash}
      {@const open = !collapsed.has('sec:stashes')}
      <button
        class="sec section-label"
        aria-expanded={open}
        onclick={() => toggle('sec:stashes')}
        oncontextmenu={(e) => openSectionMenu(e, 'stashes')}
      >
        <span class="grid w-4 shrink-0 place-items-center">
          <ChevronRight size={12} class="chev {open ? 'open' : ''}" />
        </span>
        <span>{t('sidebar.stashes')}</span>
        <span class="sec-count ml-auto tabular-nums">{stashLoaded ? stashes.length : ''}</span>
      </button>
      {#if open}
        <div transition:slideT>
          {#each stashes as s (s.hash)}
            <button
              type="button"
              class="row text-left {view === 'stash' && stashState.selected[repo.id] === s.hash ? 'sel' : ''}"
              style="padding-left: {pad(0) + 16}px"
              title={t('stash.tip', { message: stashTitle(s) })}
              aria-haspopup="menu"
              aria-keyshortcuts="Shift+F10"
              aria-current={view === 'stash' && stashState.selected[repo.id] === s.hash ? 'true' : undefined}
              onclick={() => showStash(repo.id, s)}
              oncontextmenu={(e) => openStashMenu(e, s, e.currentTarget as HTMLElement)}
              onkeydown={(e) => stashKey(e, s)}
            >
              <Archive size={14} class="shrink-0 text-muted" />
              <span class="truncate">{stashTitle(s)}</span>
            </button>
          {:else}
            {#if stashLoaded && !stashError}
              <div class="row text-[12px] italic text-muted" style="padding-left: {pad(0) + 16}px">{t('sidebar.noStashes')}</div>
            {/if}
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</aside>

{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={ctx.from} onclose={() => (ctx = null)} />
{/if}

<style>
  .nav {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 28px;
    padding: 0 8px;
    border-radius: 6px;
    color: var(--text);
    text-align: left;
  }
  .nav:hover {
    background: var(--hover);
  }
  .nav.on {
    background: var(--selection);
    color: var(--selection-text);
    font-weight: 600;
    box-shadow: inset 2px 0 0 var(--accent);
    border-top-left-radius: 2px;
    border-bottom-left-radius: 2px;
  }
  .nav.on :global(svg) {
    color: var(--accent);
  }
  .count-pop {
    animation: sh-pop var(--dur) var(--ease-out);
  }
  .pill {
    min-width: 20px;
    height: 18px;
    padding: 0 6px;
    border-radius: 9px;
    background: var(--surface-1);
    box-shadow: inset 0 0 0 1px var(--border);
    color: var(--text);
    font-size: var(--fs-badge);
    font-weight: 600;
    line-height: 18px;
    text-align: center;
  }
  .nav.on .pill {
    background: var(--badge-bg);
    color: var(--badge-text);
    box-shadow: none;
  }
  .sec {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
    height: 28px;
    margin-top: 10px;
    padding: 0 14px 0 10px;
    text-align: left;
  }
  .sec-count {
    font-weight: 400;
  }
  .sec:hover {
    color: var(--text);
  }
  aside :global(.chev) {
    transition: transform var(--dur-fast) var(--ease-out);
  }
  aside :global(.chev.open) {
    transform: rotate(90deg);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    margin: 0 6px;
    padding-right: 8px;
    border-radius: 6px;
    color: var(--text);
    white-space: nowrap;
  }
  button.row {
    width: calc(100% - 12px);
  }
  .row:hover {
    background: var(--hover);
  }
  /* Current branch: one indicator — semibold label with the accent branch icon (no extra dot). */
  .row.sel {
    background: var(--selection);
    color: var(--selection-text);
  }
  .row.current {
    font-weight: 600;
  }
</style>
