<script lang="ts">
  // Repository browser (SVN): the repository tree at one revision, listed folder by folder as you
  // expand it, with a read-only preview of the selected file (syntax highlight, image view) and a
  // context menu: copy URL, show log, branch / tag from here, checkout here.
  import { untrack } from 'svelte'
  import { ChevronRight, File, Folder, FolderOpen, Lock, LoaderCircle, RotateCw, TriangleAlert, Link, FileClock } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { errorCode, t, translateError } from '../i18n/index.svelte'
  import { host } from '../commands'
  import { copyText } from '../clipboard'
  import { toast } from '../toast.svelte'
  import { fullDateTime, relativeTime } from '../format'
  import { ui } from '../state.svelte'
  import { showRevisionInfo } from '../rev-info.svelte'
  import { openSvnDialog } from '../svn-ops.svelte'
  import { repoCaps } from '../vcs-ui'
  import { formatBytes } from '../components/image-diff'
  import ContextMenu, { type ContextMenuItem } from '../components/ContextMenu.svelte'
  import DiffError from '../components/DiffError.svelte'
  import DiffView from '../components/DiffView.svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import VirtualList from '../components/VirtualList.svelte'
  import { browsers, cancelBrowser, collapseDir, expandDir, loadDir, loadPreview, openBrowser, reloadBrowser, selectEntry, setBrowseRev, toggleDir } from '../repo-browser.svelte'
  import { crumbs, flatten, moveIndex, repoPath, type RemoteEntry, type TreeRow } from './repo-browser-logic'

  let { repo }: { repo: RepoInfo } = $props()

  const uid = $props.id()
  const st = $derived(browsers[repo.id])
  const rows = $derived(st?.root ? flatten(st.root, st.dirs, new Set(st.expanded)) : [])
  const selectedIndex = $derived(st ? rows.findIndex((r) => r.type === 'entry' && r.url === st.selected) : -1)
  const caps = $derived(repoCaps(repo))
  const rootDir = $derived(st?.root ? st.dirs[st.root] : undefined)

  const shown = $derived((ui.view[repo.id] ?? 'changes') === 'repoBrowser')
  $effect(() => {
    const r = repo
    if (shown) untrack(() => void openBrowser(r)) // also relists folders whose read was cancelled
  })
  $effect(() => {
    const r = repo
    return () => untrack(() => cancelBrowser(r.id))
  })

  let revText = $state('')
  let revBad = $state(false)
  $effect(() => {
    revText = st?.rev ?? ''
  })

  function submitRev(e: SubmitEvent) {
    e.preventDefault()
    revBad = !setBrowseRev(repo, revText)
  }

  const rowId = (i: number) => `${uid}-row-${i}`
  const btn =
    'inline-flex h-[24px] shrink-0 items-center gap-1 rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'

  function pick(r: TreeRow & { type: 'entry' }) {
    void selectEntry(repo, r.url, r.entry)
  }

  function onRowClick(r: TreeRow & { type: 'entry' }) {
    pick(r)
    if (r.isDir) toggleDir(repo, r.url)
  }

  // ---- context menu
  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string; from: HTMLElement | null } | null>(null)

  function menuItems(url: string, entry: RemoteEntry | null, isDir: boolean): ContextMenuItem[] {
    const items: ContextMenuItem[] = [
      { label: t('browser.copyUrl'), run: () => void copyUrl(url) },
      { label: t('browser.showLog'), run: () => showLog(entry), disabled: !entry && !st?.root },
    ]
    if (isDir && caps.svnBranch) {
      items.push({ label: t('browser.branchFromHere'), run: () => openSvnDialog({ repoId: repo.id, mode: 'branch', source: url, rev: st?.rev ?? '' }), separator: true })
      items.push({ label: t('browser.tagFromHere'), run: () => openSvnDialog({ repoId: repo.id, mode: 'tag', source: url, rev: st?.rev ?? '' }) })
    }
    if (isDir) items.push({ label: t('browser.checkoutHere'), run: () => host.showCheckout(url), separator: !caps.svnBranch })
    return items
  }

  async function copyUrl(url: string) {
    try {
      await copyText(url)
      toast('success', t('browser.urlCopied'), url)
    } catch {
      toast('error', t('browser.urlCopyFailed'))
    }
  }

  /** Opens the revision that last changed the entry, read for the entry's own URL (not through the working copy's history, which may not contain it). */
  function showLog(entry: RemoteEntry | null) {
    const rev = entry?.rev || st?.rev
    const url = entry?.url || st?.root
    if (rev && url) showRevisionInfo(repo.id, url, rev)
    else toast('info', t('browser.noRevision'))
  }

  function openMenu(e: MouseEvent | KeyboardEvent, r: TreeRow & { type: 'entry' }, el: HTMLElement) {
    e.preventDefault()
    e.stopPropagation()
    pick(r)
    let x: number, y: number
    if (e instanceof MouseEvent && e.type === 'contextmenu' && (e.clientX || e.clientY)) {
      x = e.clientX
      y = e.clientY
    } else {
      const b = el.getBoundingClientRect()
      x = b.left + 24
      y = b.bottom
    }
    ctx = { x, y, items: menuItems(r.url, r.entry, r.isDir), label: r.name, from: el }
  }

  function onKey(e: KeyboardEvent) {
    if (!rows.length || e.ctrlKey || e.metaKey || e.altKey) return
    const cur = rows[selectedIndex]
    const entryAt = (i: number) => {
      const r = rows[i]
      return r?.type === 'entry' ? r : undefined
    }
    const move = (delta: number) => {
      let i = selectedIndex
      for (let n = 0; n < rows.length; n++) {
        i = moveIndex(i, delta, rows.length)
        const r = entryAt(i)
        if (r) return pick(r)
        if (i === 0 || i === rows.length - 1) return
      }
    }
    switch (e.key) {
      case 'ArrowDown': move(1); break
      case 'ArrowUp': move(-1); break
      case 'Home': { const r = entryAt(0); if (r) pick(r); break }
      case 'End': { for (let i = rows.length - 1; i >= 0; i--) { const r = entryAt(i); if (r) { pick(r); break } } break }
      case 'ArrowRight':
        if (cur?.type === 'entry' && cur.isDir) {
          if (!cur.expanded) expandDir(repo, cur.url)
          else move(1)
        }
        break
      case 'ArrowLeft':
        if (cur?.type === 'entry' && cur.isDir && cur.expanded) collapseDir(repo, cur.url)
        break
      case 'Enter':
      case ' ':
        if (cur?.type === 'entry' && cur.isDir) toggleDir(repo, cur.url)
        break
      case 'F10':
        if (!e.shiftKey) return
        if (cur?.type === 'entry') openMenu(e, cur, document.getElementById(rowId(selectedIndex)) ?? (e.currentTarget as HTMLElement))
        return
      case 'ContextMenu':
        if (cur?.type === 'entry') openMenu(e, cur, document.getElementById(rowId(selectedIndex)) ?? (e.currentTarget as HTMLElement))
        return
      default:
        return
    }
    e.preventDefault()
  }

  const path = $derived(st?.selected && st.root ? repoPath(st.root, st.selected) : '/')
  const crumbList = $derived(st?.root ? crumbs(st.root, st.selected || st.root) : [])
  const entry = $derived(st?.selectedEntry ?? null)
  const preview = $derived(st?.preview ?? null)
  const meta = $derived.by(() => {
    if (!entry) return ''
    const parts = [path, `r${entry.rev}`]
    if (entry.author) parts.push(entry.author)
    if (entry.time) parts.push(relativeTime(entry.time))
    if (entry.kind === 'file') parts.push(formatBytes(entry.size))
    if (entry.lock) parts.push(t('browser.lockedBy', { owner: entry.lock }))
    return parts.join(' · ')
  })
</script>

{#snippet row(i: number)}
  {@const r = rows[i]}
  {#if r.type === 'entry'}
    {@const sel = st?.selected === r.url}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      id={rowId(i)}
      role="treeitem"
      tabindex="-1"
      aria-level={r.depth + 1}
      aria-selected={sel}
      aria-expanded={r.isDir ? r.expanded : undefined}
      class="brow {sel ? 'sel' : ''}"
      style="padding-left: {8 + r.depth * 16}px"
      title={r.entry ? `${r.name}${r.entry.rev ? ' · r' + r.entry.rev : ''}${r.entry.author ? ' · ' + r.entry.author : ''}` : r.url}
      onclick={() => onRowClick(r)}
      oncontextmenu={(e) => openMenu(e, r, e.currentTarget as HTMLElement)}
    >
      <span class="grid w-4 shrink-0 place-items-center text-muted">
        {#if r.isDir}<ChevronRight size={12} class="chev {r.expanded ? 'open' : ''}" aria-hidden="true" />{/if}
      </span>
      {#if r.isDir}
        {#if r.expanded}<FolderOpen size={14} class="shrink-0 text-accent" aria-hidden="true" />{:else}<Folder size={14} class="shrink-0 text-muted" aria-hidden="true" />{/if}
      {:else}
        <File size={14} class="shrink-0 text-muted" aria-hidden="true" />
      {/if}
      <span class="truncate">{r.entry ? r.name : t('browser.root')}</span>
      {#if r.entry?.lock}<Lock size={12} class="shrink-0 text-modified" aria-label={t('browser.lockedBy', { owner: r.entry.lock })} />{/if}
      {#if r.entry && !r.isDir}<span class="ml-auto shrink-0 text-[11px] tabular-nums text-muted">{formatBytes(r.entry.size)}</span>{/if}
    </div>
  {:else if r.type === 'loading'}
    <div role="none" class="brow text-muted" style="padding-left: {8 + r.depth * 16 + 20}px">
      <LoaderCircle size={13} class="animate-spin" aria-hidden="true" /><span role="status">{t('browser.loading')}</span>
    </div>
  {:else if r.type === 'empty'}
    <div role="none" class="brow italic text-muted" style="padding-left: {8 + r.depth * 16 + 20}px">{t('browser.empty')}</div>
  {:else}
    <div role="none" class="brow text-deleted" style="padding-left: {8 + r.depth * 16 + 20}px" title={translateError(r.error)}>
      <TriangleAlert size={13} class="shrink-0" aria-hidden="true" />
      <span class="truncate" role="alert">{errorCode(r.error) === 'svn_auth_required' ? t('browser.authNeeded') : translateError(r.error)}</span>
      <button type="button" class="{btn} ml-auto" onclick={() => loadDir(repo, r.url)}>{t('browser.retry')}</button>
    </div>
  {/if}
{/snippet}

{#snippet treePane()}
  <div class="flex h-full min-h-0 flex-col bg-surface-1">
    {#if st?.error}
      <div class="flex flex-1 items-center justify-center p-6 text-center text-[12px] text-muted" role="alert">{t('browser.noRoot')}</div>
    {:else if !st?.root || (rootDir?.loading && !rootDir.entries)}
      <div class="flex flex-1 items-center justify-center gap-2 text-muted" role="status">
        <LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{t('browser.loading')}
      </div>
    {:else}
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="min-h-0 flex-1 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--focus-ring)]"
        role="tree"
        tabindex="0"
        aria-label={t('browser.treeAria')}
        aria-keyshortcuts="Shift+F10"
        aria-activedescendant={selectedIndex >= 0 ? rowId(selectedIndex) : undefined}
        data-browser-tree
        onkeydown={onKey}
      >
        <VirtualList count={rows.length} rowHeight={28} {row} scrollToIndex={selectedIndex} />
      </div>
    {/if}
  </div>
{/snippet}

{#snippet previewPane()}
  <div class="flex h-full min-h-0 flex-col bg-surface-1" data-browser-preview>
    {#if !entry}
      <div class="flex flex-1 items-center justify-center p-6 text-center text-muted">{t('browser.selectFile')}</div>
    {:else}
      <div class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line px-3 py-1.5">
        <div class="min-w-0 flex-1">
          <div class="truncate text-[13px] font-semibold text-fg" title={path}>{entry.name}</div>
          <div class="truncate text-[12px] text-muted" title={`${entry.url}${entry.time ? '\n' + fullDateTime(entry.time) : ''}`}>
            {meta}
          </div>
        </div>
        <button type="button" class={btn} onclick={() => copyUrl(entry.url)}><Link size={13} aria-hidden="true" />{t('browser.copyUrl')}</button>
        <button type="button" class={btn} onclick={() => showLog(entry)}><FileClock size={13} aria-hidden="true" />{t('browser.showLog')}</button>
      </div>
      <div class="min-h-0 flex-1">
        {#if entry.kind !== 'file'}
          <div class="flex h-full items-center justify-center p-6 text-center text-muted">{t('browser.folderHint')}</div>
        {:else if preview?.error}
          <DiffError path={entry.name} error={preview.error} retrying={preview.loading} onretry={() => loadPreview(repo, entry)} />
        {:else}
          <DiffView diff={preview?.diff ?? null} loading={!!preview?.loading} />
        {/if}
      </div>
    {/if}
  </div>
{/snippet}

<section class="flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('browser.aria')} data-repo-browser>
  <div class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line px-2 py-1.5">
    <nav class="min-w-0 flex-1 truncate text-[12px] text-muted" aria-label={t('browser.path')}>
      {#each crumbList as c, i (c.url)}
        {#if i > 1}<span aria-hidden="true">/</span>{/if}
        <span class={i === crumbList.length - 1 ? 'font-semibold text-fg' : ''}>{c.label}</span>
      {/each}
    </nav>
    <form class="flex items-center gap-1.5" onsubmit={submitRev}>
      <label class="text-[12px] text-muted" for="{uid}-rev">{t('browser.revision')}</label>
      <input
        id="{uid}-rev"
        class="field h-[24px] w-[84px] font-mono"
        type="text"
        inputmode="numeric"
        spellcheck="false"
        placeholder="HEAD"
        aria-invalid={revBad}
        aria-describedby={revBad ? `${uid}-revbad` : undefined}
        bind:value={revText}
        oninput={() => (revBad = false)}
      />
      <button type="submit" class={btn}>{t('browser.go')}</button>
      {#if revBad}<span id="{uid}-revbad" class="text-[12px] text-deleted" role="alert">{t('browser.revInvalid')}</span>{/if}
    </form>
    <button type="button" class={btn} disabled={!st?.root} onclick={() => reloadBrowser(repo)} title={t('browser.reload')} aria-label={t('browser.reload')}>
      <RotateCw size={14} aria-hidden="true" />
    </button>
  </div>
  <div class="min-h-0 flex-1">
    <SplitPane name="repobrowser" direction="h" initial={340} min={200}>
      {#snippet a()}{@render treePane()}{/snippet}
      {#snippet b()}{@render previewPane()}{/snippet}
    </SplitPane>
  </div>
</section>

{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={ctx.from} onclose={() => (ctx = null)} />
{/if}

<style>
  .brow {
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
  }
  .brow:hover {
    background: var(--hover);
  }
  .brow.sel {
    background: var(--selection);
    color: var(--selection-text);
  }
  section :global(.chev) {
    transition: transform var(--dur-fast) var(--ease-out);
  }
  section :global(.chev.open) {
    transform: rotate(90deg);
  }
</style>
