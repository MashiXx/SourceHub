<script lang="ts">
  // File history: the commits that changed one file (renames followed) on the left, that file's
  // diff at the selected commit on the right. Shares the History view's pager, virtual list and
  // row look; the diff pane is the same DiffView used for commits.
  import { untrack } from 'svelte'
  import { ArrowLeft, FileClock, GitCommitHorizontal, TriangleAlert, UserSearch } from '@lucide/svelte'
  import { api, errText, type Commit, type FileDiff, type RepoInfo } from '../api'
  import { withAuthRetry } from '../auth.svelte'
  import { fileViews, closeFileView, openBlame, jumpToCommit } from '../file-views.svelte'
  import { fullDateTime, relativeTime, baseName } from '../format'
  import { t, translateError } from '../i18n/index.svelte'
  import { ui } from '../state.svelte'
  import { repoCaps } from '../vcs-ui'
  import { commitOptionId } from '../a11y/labels'
  import DiffView from '../components/DiffView.svelte'
  import DiffError from '../components/DiffError.svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import VirtualList from '../components/VirtualList.svelte'
  import { HistoryPager } from './history-store.svelte'

  const uid = $props.id()
  let { repo }: { repo: RepoInfo } = $props()

  const path = $derived(fileViews.history[repo.id]?.path ?? '')

  // A fresh pager per shown file; reloaded when refs/history change.
  let pager = $state<HistoryPager<Commit>>(newPager(''))
  function newPager(p: string) {
    const id = repo.id
    return new HistoryPager<Commit>((skip, limit) => withAuthRetry(id, () => api.fileLog(id, p, skip, limit), { background: true }), 200)
  }

  let shownPath = ''
  let shownRefs = -1
  $effect(() => {
    const p = path
    const v = ui.refsVersion[repo.id] ?? 0
    untrack(() => {
      if (!p) return
      if (p !== shownPath) {
        shownPath = p
        pager = newPager(p)
      } else if (v === shownRefs) return
      shownRefs = v
      void pager.reload()
    })
  })

  const commits = $derived(pager.commits)
  const selectedHash = $derived(pager.selectedHash)
  const selectedIndex = $derived(selectedHash ? commits.findIndex((c) => c.hash === selectedHash) : -1)
  const selected = $derived(selectedIndex >= 0 ? commits[selectedIndex] : null)
  const cols = 'minmax(0,1fr) 108px 84px 58px'
  let listEl = $state<HTMLDivElement>()

  function move(delta: number) {
    if (!commits.length) return
    const i = Math.max(0, Math.min(commits.length - 1, (selectedIndex < 0 ? -1 : selectedIndex) + delta))
    pager.selectedHash = commits[i].hash
  }
  function onKey(e: KeyboardEvent) {
    const page = Math.max(1, Math.floor((listEl?.clientHeight ?? 280) / 28) - 2)
    const keys: Record<string, number> = { ArrowDown: 1, ArrowUp: -1, PageDown: page, PageUp: -page, Home: -Infinity, End: Infinity }
    const d = keys[e.key]
    if (d === undefined) return
    e.preventDefault()
    if (d === -Infinity) pager.selectedHash = commits[0]?.hash ?? null
    else if (d === Infinity) pager.selectedHash = commits[commits.length - 1]?.hash ?? null
    else move(d)
  }

  // ---- diff of the file at the selected commit
  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  let diffError = $state('')
  let diffRetry = $state(0)
  let lastRetry = 0
  let gen = 0
  $effect(() => {
    const c = selected
    const id = repo.id
    const retry = diffRetry
    untrack(async () => {
      const g = ++gen
      if (!c) {
        diff = null
        diffError = ''
        diffLoading = false
        return
      }
      if (retry === lastRetry) diffError = ''
      lastRetry = retry
      diffLoading = true
      try {
        // The path the file had at this commit (differs from the current one across renames).
        const d = await withAuthRetry(id, () => api.fileDiff(id, { path: c.path || path, oldPath: c.oldPath, commit: c.hash }), { background: true })
        if (g === gen) {
          diff = d
          diffError = ''
        }
      } catch (e) {
        if (g === gen) {
          diff = null
          diffError = errText(e)
        }
      } finally {
        if (g === gen) diffLoading = false
      }
    })
  })

  const btn =
    'inline-flex h-[24px] shrink-0 items-center gap-1 rounded-[6px] border border-line bg-surface-1 px-2 text-[12px] font-medium text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]'
</script>

{#snippet row(i: number)}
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
      class="grid h-7 cursor-default items-center gap-3 px-3 {sel ? 'bg-selection text-selection-fg' : 'hover:bg-hover'}"
      style="grid-template-columns: {cols}"
      onclick={() => {
        pager.selectedHash = c.hash
        listEl?.focus()
      }}
      ondblclick={() => jumpToCommit(repo.id, c.hash)}
    >
      <div class="flex min-w-0 items-center gap-1.5">
        <span class="truncate" title={c.subject}>{c.subject}</span>
        {#if c.oldPath}
          <span class="shrink-0 truncate text-[11px] text-muted" title="{c.oldPath} → {c.path}">{baseName(c.oldPath)} → {baseName(c.path)}</span>
        {/if}
      </div>
      <div class="truncate text-[12px] text-muted" title={c.author}>{c.author}</div>
      <div class="truncate text-[12px] text-muted" title={fullDateTime(c.time)}>{relativeTime(c.time, pager.now)}</div>
      <div class="truncate font-mono text-[12px] text-muted">{c.shortHash}</div>
    </div>
  {/if}
{/snippet}

{#snippet listPane()}
  <div class="flex h-full flex-col bg-surface-1">
    <div class="section-header grid h-8 shrink-0 items-center gap-3 border-b border-line bg-surface-2 px-3" style="grid-template-columns: {cols}">
      <div class="truncate">{t('history.subject')}</div>
      <div class="truncate">{t('history.author')}</div>
      <div class="truncate">{t('history.date')}</div>
      <div class="truncate">{t('history.commit')}</div>
    </div>
    {#if pager.error && !commits.length}
      <div class="flex flex-1 flex-col items-start gap-2 p-4 text-[12px]" role="alert">
        <div class="text-deleted select-text">{t('history.loadFailed', { error: translateError(pager.error) })}</div>
        <button type="button" class={btn} onclick={() => pager.reload()}>{t('history.retry')}</button>
      </div>
    {:else if pager.loaded && !commits.length}
      <div class="flex flex-1 items-center justify-center p-4 text-center text-muted">{t('fileHistory.empty')}</div>
    {:else}
      <div
        bind:this={listEl}
        class="relative min-h-0 flex-1 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus"
        tabindex="0"
        role="listbox"
        aria-label={t('fileHistory.listAria', { name: baseName(path) })}
        aria-busy={pager.loading}
        aria-activedescendant={selectedIndex >= 0 && selectedHash ? commitOptionId(repo.id, selectedHash, uid) : undefined}
        onkeydown={onKey}
      >
        <VirtualList count={commits.length} rowHeight={28} {row} onEndReached={() => pager.loadMore()} scrollToIndex={selectedIndex} />
      </div>
    {/if}
    {#if pager.moreError}
      <div class="flex h-8 shrink-0 items-center gap-2 border-t border-line bg-surface-2 px-3 text-[12px]" role="alert">
        <TriangleAlert size={14} class="shrink-0 text-deleted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-fg" title={translateError(pager.moreError)}>{t('history.moreFailed')}</span>
        <button type="button" class={btn} disabled={pager.loading} onclick={() => pager.retryMore()}>{t('history.retry')}</button>
      </div>
    {/if}
  </div>
{/snippet}

{#snippet diffPane()}
  {#if !selected}
    <div class="flex h-full items-center justify-center bg-surface-1 text-muted">{t('history.selectCommit')}</div>
  {:else if diffError}
    <DiffError path={selected.path || path} error={diffError} retrying={diffLoading} onretry={() => diffRetry++} />
  {:else}
    <DiffView {diff} loading={diffLoading} />
  {/if}
{/snippet}

<section class="flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('fileHistory.aria', { path })} data-file-history>
  <div class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line px-2 py-1.5">
    <button type="button" class={btn} onclick={() => closeFileView(repo.id)} aria-label={t('fileHistory.back')} title={t('fileHistory.back')}>
      <ArrowLeft size={14} aria-hidden="true" />
    </button>
    <FileClock size={15} class="shrink-0 text-muted" aria-hidden="true" />
    <div class="min-w-0 flex-1">
      <div class="truncate text-[13px] font-semibold text-fg" title={path}>{baseName(path) || t('fileHistory.title')}</div>
      <div class="truncate text-[12px] text-muted">{path}</div>
    </div>
    {#if selected}
      <button type="button" class={btn} onclick={() => jumpToCommit(repo.id, selected.hash)} title={t('fileHistory.showInHistory')}>
        <GitCommitHorizontal size={14} aria-hidden="true" />{t('fileHistory.showInHistory')}
      </button>
    {/if}
    {#if repoCaps(repo).blame}
      <button type="button" class={btn} onclick={() => openBlame(repo, path)}>
        <UserSearch size={14} aria-hidden="true" />{t('fileHistory.blame')}
      </button>
    {/if}
  </div>
  <div class="min-h-0 flex-1">
    <SplitPane name="file-history" direction="h" initial={560} min={220} a={listPane} b={diffPane} />
  </div>
</section>
