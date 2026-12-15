<script lang="ts">
  import { ChevronDown, ChevronRight, Cloud, FileDiff, Folder, GitBranch, History, Tag } from '@lucide/svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { api, errText, type Branch, type RepoInfo } from '../api'
  import { ui, type View } from '../state.svelte'
  import { t, translateError } from '../i18n/index.svelte'
  import { withAuthRetry } from '../auth.svelte'
  import { repoCaps, repoKind } from '../vcs-ui'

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
      <div
        class="row {b.current ? 'font-semibold' : ''}"
        style="padding-left: {pad(depth) + 16}px"
        title={b.upstream ? `${b.name} → ${b.upstream}` : b.name}
      >
        {#if section === 'tags'}
          <Tag size={14} class="shrink-0 text-muted" />
        {:else}
          <GitBranch size={14} class="shrink-0 {b.current ? 'text-accent' : 'text-muted'}" />
        {/if}
        <span class="truncate">{n.label}</span>
        {#if b.current}
          <span class="ml-auto mr-1 size-1.5 shrink-0 rounded-full bg-accent" title={t('sidebar.currentBranch')}></span>
        {/if}
      </div>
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
          {#if open}<ChevronDown size={12} />{:else}<ChevronRight size={12} />{/if}
        </span>
        {#if section === 'remotes' && depth === 0}
          <Cloud size={14} class="shrink-0 text-muted" />
        {:else}
          <Folder size={14} class="shrink-0 text-muted" />
        {/if}
        <span class="truncate">{n.label}</span>
      </button>
      {#if open}
        {@render tree(n.children, depth + 1, section)}
      {/if}
    {/if}
  {/each}
{/snippet}

<aside class="flex h-full flex-col bg-surface-0">
  <nav class="flex flex-col gap-px p-2">
    <button class="nav {view === 'changes' ? 'on' : ''}" onclick={() => setView('changes')} title={t('nav.changesTip')}>
      <FileDiff size={15} class="shrink-0" />
      <span class="truncate">{t('nav.changes')}</span>
      {#if changeCount > 0}<span class="ml-auto pill">{changeCount}</span>{/if}
    </button>
    <button class="nav {view === 'history' ? 'on' : ''}" onclick={() => setView('history')} title={t('nav.historyTip')}>
      <History size={15} class="shrink-0" />
      <span class="truncate">{t('nav.history')}</span>
    </button>
  </nav>

  <div class="mx-2 h-px bg-line"></div>

  <div class="min-h-0 flex-1 overflow-y-auto pt-1 pb-3">
    {#if loadError}
      <div class="px-3 py-2 text-[12px] text-deleted" title={translateError(loadError)}>{t('sidebar.loadFailed')}</div>
    {/if}
    {#each sections as s (s.key)}
      {@const open = !collapsed.has(`sec:${s.key}`)}
      <button
        class="sec section-header"
        aria-expanded={open}
        onclick={() => toggle(`sec:${s.key}`)}
      >
        <span class="grid w-4 shrink-0 place-items-center">
          {#if open}<ChevronDown size={12} />{:else}<ChevronRight size={12} />{/if}
        </span>
        <span>{s.title}</span>
        <span class="ml-auto font-medium tabular-nums">{loaded ? s.count : ''}</span>
      </button>
      {#if open}
        {#if s.nodes.length}
          {@render tree(s.nodes, 0, s.key)}
        {:else if loaded && !loadError}
          <div class="row text-[12px] italic text-muted" style="padding-left: {pad(0) + 16}px">{s.empty}</div>
        {/if}
      {/if}
    {/each}
  </div>
</aside>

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
  }
  .nav.on :global(svg) {
    color: var(--accent);
  }
  .pill {
    min-width: 20px;
    height: 18px;
    padding: 0 6px;
    border-radius: 9px;
    background: var(--surface-3);
    color: var(--text);
    font-size: var(--fs-label);
    font-weight: 600;
    line-height: 18px;
    text-align: center;
  }
  .nav.on .pill {
    background: var(--badge-bg);
    color: var(--badge-text);
  }
  .sec {
    display: flex;
    align-items: center;
    gap: 4px;
    width: 100%;
    height: 28px;
    margin-top: 8px;
    padding: 0 14px 0 14px;
    text-align: left;
  }
  .sec:hover {
    color: var(--text);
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
</style>
