<script lang="ts">
  // Project explorer, folders panel: the working copy's folder tree with the number of files below
  // each folder "(n)" and a dot when something below changed. Selecting a folder lists its files
  // (recursively) in ExplorerFiles. Self-contained: reads the shared explorer store.
  import { untrack } from 'svelte'
  import { ChevronRight, Folder, FolderOpen, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { api, errText, type FileChange, type RepoInfo } from '../api'
  import { t, translateError } from '../i18n/index.svelte'
  import { toast } from '../toast.svelte'
  import { ui } from '../state.svelte'
  import { repoCaps, repoKind } from '../vcs-ui'
  import { ignoreFiles } from '../file-ops.svelte'
  import { explorers, loadTree, noteVersion, selectDir, setExpanded, setExplorerVisible } from '../explorer.svelte'
  import { flattenDirs, type DirRow } from '../explorer-filter'
  import { moveIndex } from '../views/repo-browser-logic'
  import ContextMenu, { type ContextMenuItem } from './ContextMenu.svelte'
  import VirtualList from './VirtualList.svelte'

  let { repo, shown = true }: { repo: RepoInfo; /** The panel is on screen (loads the snapshot only then). */ shown?: boolean } = $props()

  const uid = $props.id()
  const st = $derived(explorers[repo.id])
  const caps = $derived(repoCaps(repo))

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

  const rows = $derived(st?.tree ? flattenDirs(st.tree, new Set(st.expanded)) : [])
  const selIndex = $derived(st ? rows.findIndex((r) => r.node.path === st.dir) : -1)
  const rowId = (i: number) => `${uid}-dir-${i}`
  const label = (r: DirRow) => (r.node.path === '' ? repo.name : r.node.name)

  function pick(r: DirRow) {
    selectDir(repo.id, r.node.path)
  }
  function toggle(r: DirRow) {
    if (r.hasChildren) setExpanded(repo.id, r.node.path, !r.expanded)
  }

  // ---- context menu
  let ctx = $state<{ x: number; y: number; items: ContextMenuItem[]; label: string; from: HTMLElement | null } | null>(null)

  async function reveal(path: string) {
    try {
      if (path === '') await api.openInExplorer(repo.id)
      else await api.revealPath(repo.id, path)
    } catch (e) {
      toast('error', t('explorer.revealFailed'), translateError(errText(e)))
    }
  }

  function menuItems(r: DirRow): ContextMenuItem[] {
    const items: ContextMenuItem[] = [{ label: t('explorer.menu.reveal'), run: () => void reveal(r.node.path) }]
    const e = st?.byPath.get(r.node.path)
    if (r.node.path && e?.local === 'untracked' && caps.fileOps && caps.ignore && !ui.mutation[repo.id]) {
      const fc = { path: r.node.path, oldPath: '', kind: 'untracked', staged: false } as FileChange
      items.push({ label: t(repoKind(repo) === 'svn' ? 'fileops.svn.ignore' : 'fileops.ignore'), run: () => void ignoreFiles(repo, [fc]) })
    }
    // "Update this folder" (SVN) needs an update with a path, which the backend does not offer: not shown.
    return items
  }

  function openMenu(e: MouseEvent | KeyboardEvent, r: DirRow, el: HTMLElement) {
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
    ctx = { x, y, items: menuItems(r), label: label(r), from: el }
  }

  function onKey(e: KeyboardEvent) {
    if (!rows.length || e.ctrlKey || e.metaKey || e.altKey) return
    const cur = rows[selIndex]
    switch (e.key) {
      case 'ArrowDown': pick(rows[moveIndex(selIndex, 1, rows.length)]); break
      case 'ArrowUp': pick(rows[moveIndex(selIndex, -1, rows.length)]); break
      case 'Home': pick(rows[0]); break
      case 'End': pick(rows[rows.length - 1]); break
      case 'ArrowRight':
        if (cur?.hasChildren) {
          if (!cur.expanded) setExpanded(repo.id, cur.node.path, true)
          else pick(rows[moveIndex(selIndex, 1, rows.length)])
        }
        break
      case 'ArrowLeft':
        if (cur?.expanded) setExpanded(repo.id, cur.node.path, false)
        else if (cur && cur.depth > 0) {
          for (let i = selIndex - 1; i >= 0; i--) if (rows[i].depth < cur.depth) { pick(rows[i]); break }
        }
        break
      case 'Enter':
      case ' ':
        if (cur) toggle(cur)
        break
      case 'F10':
        if (!e.shiftKey) return
        if (cur) openMenu(e, cur, document.getElementById(rowId(selIndex)) ?? (e.currentTarget as HTMLElement))
        return
      case 'ContextMenu':
        if (cur) openMenu(e, cur, document.getElementById(rowId(selIndex)) ?? (e.currentTarget as HTMLElement))
        return
      default:
        return
    }
    e.preventDefault()
  }
</script>

{#snippet row(i: number)}
  {@const r = rows[i]}
  {@const sel = st?.dir === r.node.path}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div
    id={rowId(i)}
    role="treeitem"
    tabindex="-1"
    aria-level={r.depth + 1}
    aria-selected={sel}
    aria-expanded={r.hasChildren ? r.expanded : undefined}
    aria-label={t('explorer.dirCount', { name: label(r), n: r.node.count }) + (r.node.changed ? `, ${t('explorer.dirChanged')}` : '')}
    class="drow {sel ? 'sel' : ''}"
    style="padding-left: {6 + r.depth * 16}px"
    title={r.node.path || repo.name}
    data-dir={r.node.path}
    onclick={() => pick(r)}
    ondblclick={() => toggle(r)}
    oncontextmenu={(e) => openMenu(e, r, e.currentTarget as HTMLElement)}
  >
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <span
      class="grid w-4 shrink-0 place-items-center text-muted"
      onclick={(e) => {
        e.stopPropagation()
        pick(r)
        toggle(r)
      }}
    >
      {#if r.hasChildren}<ChevronRight size={12} class="chev {r.expanded ? 'open' : ''}" aria-hidden="true" />{/if}
    </span>
    {#if r.expanded}<FolderOpen size={14} class="shrink-0" style="color: var(--graph-2)" aria-hidden="true" />{:else}<Folder size={14} class="shrink-0" style="color: var(--graph-2)" aria-hidden="true" />{/if}
    <span class="truncate {r.depth === 0 ? 'font-medium' : ''}">{label(r)}</span>
    <span class="shrink-0 text-[11px] tabular-nums text-muted" aria-hidden="true">({r.node.count})</span>
    {#if r.node.changed}<span class="dot shrink-0" aria-hidden="true"></span>{/if}
  </div>
{/snippet}

<div class="flex h-full min-h-0 flex-col bg-surface-1" data-explorer-dirs>
  {#if !caps.explorer}
    <div class="flex flex-1 items-center justify-center p-6 text-center text-[12px] text-muted">{t('explorer.unsupported')}</div>
  {:else if st?.error && !st.tree}
    <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-[12px]" role="alert">
      <TriangleAlert size={16} class="text-deleted" aria-hidden="true" />
      <div class="font-medium text-fg">{t('explorer.failed')}</div>
      <div class="line-clamp-3 break-words text-muted">{translateError(st.error)}</div>
      <button type="button" class="h-[24px] rounded-[6px] border border-line px-2 text-[12px] text-fg hover:bg-hover" onclick={() => void loadTree(repo)}>{t('explorer.retry')}</button>
    </div>
  {:else if !st?.tree}
    <div class="flex flex-1 items-center justify-center gap-2 text-[12px] text-muted" role="status">
      <LoaderCircle size={16} class="animate-spin motion-reduce:animate-none" aria-hidden="true" />{t('explorer.loading')}
    </div>
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div
      class="min-h-0 flex-1 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--focus-ring)]"
      role="tree"
      tabindex="0"
      aria-label={t('explorer.dirsAria')}
      aria-keyshortcuts="Shift+F10"
      aria-activedescendant={selIndex >= 0 ? rowId(selIndex) : undefined}
      onkeydown={onKey}
    >
      <VirtualList count={rows.length} rowHeight={26} {row} scrollToIndex={selIndex} />
    </div>
  {/if}
</div>

{#if ctx}
  <ContextMenu x={ctx.x} y={ctx.y} items={ctx.items} label={ctx.label} returnFocus={ctx.from?.closest('[role="tree"]') as HTMLElement | null} onclose={() => (ctx = null)} />
{/if}

<style>
  .drow {
    display: flex;
    height: 26px;
    align-items: center;
    gap: 6px;
    padding-right: 8px;
    font-size: 12.5px;
    color: var(--text);
    cursor: default;
    white-space: nowrap;
  }
  .drow:hover {
    background: var(--hover);
  }
  .drow.sel {
    background: var(--selection);
    color: var(--selection-text);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 9999px;
    background: var(--modified);
  }
  [data-explorer-dirs] :global(.chev) {
    transition: transform 120ms ease;
  }
  [data-explorer-dirs] :global(.chev.open) {
    transform: rotate(90deg);
  }
</style>
