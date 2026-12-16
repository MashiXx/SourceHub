<script lang="ts">
  import { ChevronRight, Cloud, FileDiff, Folder, FolderOpen, FolderTree, Archive, GitBranch, GitFork, HardDrive, History, Package, Tag } from '@lucide/svelte'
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
  import {
    baseName, extras, isOwnWorktree, lfsMenuItems, lfsPull, openExtrasDialog, openSubmodule, openWorktree, reloadExtras, remoteMenuItems, remoteTitle,
    submoduleMenuItems, updateSubmodules, worktreeMenuItems,
  } from '../git-extras.svelte'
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

  // ---- Git extras (remotes, submodules, worktrees, LFS): loaded with the refs
  $effect(() => {
    void ui.refsVersion[repo.id]
    void reloadExtras(repo)
  })
  const submodules = $derived(extras.submodules[repo.id] ?? [])
  const worktrees = $derived(extras.worktrees[repo.id] ?? [])
  const remoteList = $derived(extras.remotes[repo.id] ?? [])
  const lfs = $derived(extras.lfs[repo.id] ?? null)
  /** Linked worktrees exist (the main one alone is nothing to show). */
  const showWorktrees = $derived(repoCaps(repo).worktrees && worktrees.length > 1)
  const showSubmodules = $derived(repoCaps(repo).submodules && submodules.length > 0)
  const showLfs = $derived(repoCaps(repo).lfs && !!lfs && (lfs.tracked.length > 0 || lfs.files > 0))

  function menuAt(e: MouseEvent | KeyboardEvent, el: HTMLElement, items: ContextMenuItem[], label: string) {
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
    ctx = { x, y, items, label, from: el }
  }
  const menuKey = (e: KeyboardEvent) => (e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu'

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

  /** Configured remotes that have no remote-tracking branch yet (never fetched) still get a node. */
  function withEmptyRemotes(nodes: Node[]): Node[] {
    const have = new Set(nodes.map((n) => n.label))
    const extra = (extras.remotes[repo.id] ?? []).filter((r) => !have.has(r.name)).map((r): Node => ({ key: `r/${r.name}`, label: r.name, children: [] }))
    return extra.length ? [...nodes, ...extra].sort((a, b) => a.label.localeCompare(b.label)) : nodes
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
    { key: 'remotes', title: t('sidebar.remotes'), count: remote.length, nodes: withEmptyRemotes(buildTree(remote, 'r')), empty: t('sidebar.noRemotes') },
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
    if (key === 'remotes' && caps.remotes) items.push({ label: t('gx.remote.add'), run: () => openExtrasDialog({ repoId: repo.id, mode: 'remoteAdd' }) })
    if (key === 'worktrees' && caps.worktrees) items.push({ label: t('gx.wt.add'), run: () => openExtrasDialog({ repoId: repo.id, mode: 'worktreeAdd' }) })
    if (key === 'submodules' && caps.submodules) {
      items.push({ label: t('gx.sub.updateAll'), run: () => void updateSubmodules(repo, [], false) })
      items.push({ label: t('gx.sub.updateAllInit'), run: () => void updateSubmodules(repo, [], true) })
    }
    if (key === 'lfs' && caps.lfs) {
      items.push({ label: t('gx.lfs.track'), run: () => openExtrasDialog({ repoId: repo.id, mode: 'lfsTrack' }) })
      items.push({ label: t('gx.lfs.pull'), run: () => void lfsPull(repo) })
    }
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
        title={section === 'remotes' && depth === 0 && remoteList.find((r) => r.name === n.label) ? remoteTitle(remoteList.find((r) => r.name === n.label)!) : n.label}
        aria-expanded={open}
        aria-haspopup={section === 'remotes' && depth === 0 && caps.remotes ? 'menu' : undefined}
        onclick={() => toggle(n.key)}
        oncontextmenu={(e) => section === 'remotes' && depth === 0 && caps.remotes && menuAt(e, e.currentTarget as HTMLElement, remoteMenuItems(repo, n.label), n.label)}
        onkeydown={(e) => section === 'remotes' && depth === 0 && caps.remotes && menuKey(e) && menuAt(e, e.currentTarget as HTMLElement, remoteMenuItems(repo, n.label), n.label)}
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
  <nav class="flex flex-col gap-0.5 px-2 pt-2.5 pb-1">
    <button class="nav {view === 'changes' ? 'on' : ''}" onclick={() => setView('changes')} title={t('nav.changesTip')}>
      <FileDiff size={15} class="shrink-0" />
      <span class="truncate">{t('nav.changes')}</span>
      {#if changeCount > 0}{#key changeCount}<span class="count-pop ml-auto pill">{changeCount}</span>{/key}{/if}
    </button>
    <button class="nav {view === 'history' ? 'on' : ''}" onclick={() => setView('history')} title={t('nav.historyTip')}>
      <History size={15} class="shrink-0" />
      <span class="truncate">{t('nav.history')}</span>
    </button>
    {#if caps.explorer}
      <button class="nav {view === 'explorer' ? 'on' : ''}" onclick={() => setView('explorer')} title={t('nav.explorerTip')}>
        <FolderOpen size={15} class="shrink-0" />
        <span class="truncate">{t('nav.explorer')}</span>
      </button>
    {/if}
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
    {#snippet secHead(key: string, title: string, count: number | string)}
      {@const open = !collapsed.has(`sec:${key}`)}
      <button class="sec section-label" aria-expanded={open} onclick={() => toggle(`sec:${key}`)} oncontextmenu={(e) => openSectionMenu(e, key)}>
        <span class="grid w-4 shrink-0 place-items-center">
          <ChevronRight size={12} class="chev {open ? 'open' : ''}" />
        </span>
        <span>{title}</span>
        <span class="sec-count ml-auto tabular-nums">{count}</span>
      </button>
    {/snippet}
    {#if showSubmodules}
      {@render secHead('submodules', t('sidebar.submodules'), submodules.length)}
      {#if !collapsed.has('sec:submodules')}
        <div transition:slideT>
          {#each submodules as s (s.path)}
            <button
              type="button"
              class="row text-left"
              style="padding-left: {pad(0) + 16}px"
              title={t('gx.sub.tip', { path: s.path, state: t(`gx.sub.state.${s.state}`) })}
              aria-haspopup="menu"
              aria-keyshortcuts="Shift+F10"
              data-testid="submodule-row"
              ondblclick={() => void openSubmodule(s)}
              oncontextmenu={(e) => menuAt(e, e.currentTarget as HTMLElement, submoduleMenuItems(repo, s), s.path)}
              onkeydown={(e) => {
                if (menuKey(e)) menuAt(e, e.currentTarget as HTMLElement, submoduleMenuItems(repo, s), s.path)
                else if (e.key === 'Enter') {
                  e.preventDefault()
                  void openSubmodule(s)
                }
              }}
            >
              <Package size={14} class="shrink-0 text-muted" />
              <span class="truncate">{s.path}</span>
              {#if s.state !== 'ok'}<span class="state-{s.state} ml-auto shrink-0 text-[11px]">{t(`gx.sub.state.${s.state}`)}</span>{/if}
            </button>
          {/each}
        </div>
      {/if}
    {/if}
    {#if showWorktrees}
      {@render secHead('worktrees', t('sidebar.worktrees'), worktrees.length)}
      {#if !collapsed.has('sec:worktrees')}
        <div transition:slideT>
          {#each worktrees as w (w.path)}
            {@const own = isOwnWorktree(repo, w)}
            <button
              type="button"
              class="row text-left {own ? 'current' : ''}"
              style="padding-left: {pad(0) + 16}px"
              title={t('gx.wt.tip', { path: w.path })}
              aria-haspopup="menu"
              aria-keyshortcuts="Shift+F10"
              data-testid="worktree-row"
              ondblclick={() => !own && void openWorktree(w)}
              oncontextmenu={(e) => menuAt(e, e.currentTarget as HTMLElement, worktreeMenuItems(repo, w), baseName(w.path))}
              onkeydown={(e) => {
                if (menuKey(e)) menuAt(e, e.currentTarget as HTMLElement, worktreeMenuItems(repo, w), baseName(w.path))
                else if (e.key === 'Enter' && !own) {
                  e.preventDefault()
                  void openWorktree(w)
                }
              }}
            >
              <FolderTree size={14} class="shrink-0 {own ? 'text-accent' : 'text-muted'}" />
              <span class="truncate">{baseName(w.path)}</span>
              <span class="ml-auto shrink-0 truncate text-[11px] text-muted">{w.detached ? t('gx.wt.detached') : w.branch}{w.main ? ` · ${t('gx.wt.main')}` : ''}{w.locked ? ` · ${t('gx.wt.locked')}` : ''}</span>
              {#if own}<span class="sr-only">{t('gx.wt.current')}</span>{/if}
            </button>
          {/each}
        </div>
      {/if}
    {/if}
    {#if showLfs && lfs}
      {@render secHead('lfs', t('sidebar.lfs'), t('gx.lfs.files', { n: lfs.files }))}
      {#if !collapsed.has('sec:lfs')}
        <div transition:slideT>
          {#each lfs.tracked as p (p)}
            <button
              type="button"
              class="row text-left"
              style="padding-left: {pad(0) + 16}px"
              title={p}
              aria-haspopup="menu"
              aria-keyshortcuts="Shift+F10"
              data-testid="lfs-row"
              oncontextmenu={(e) => menuAt(e, e.currentTarget as HTMLElement, lfsMenuItems(repo, p), p)}
              onkeydown={(e) => menuKey(e) && menuAt(e, e.currentTarget as HTMLElement, lfsMenuItems(repo, p), p)}
            >
              <HardDrive size={14} class="shrink-0 text-muted" />
              <span class="truncate font-mono text-[12px]">{p}</span>
            </button>
          {:else}
            <div class="row text-[12px] italic text-muted" style="padding-left: {pad(0) + 16}px">{t('sidebar.noLfs')}</div>
          {/each}
        </div>
      {/if}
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
    height: 30px;
    padding: 0 10px;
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
    margin-top: 12px;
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
    box-shadow: inset 2px 0 0 var(--accent);
    border-top-left-radius: 2px;
    border-bottom-left-radius: 2px;
  }
  .row.current {
    font-weight: 600;
  }
  .state-uninitialized {
    color: var(--text-muted);
  }
  .state-modified {
    color: var(--modified, var(--accent));
  }
  .state-conflict {
    color: var(--deleted, #e5484d);
  }
</style>
