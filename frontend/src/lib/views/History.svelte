<script lang="ts">
  import { untrack } from 'svelte'
  import { Cloud, GitBranch, Tag } from '@lucide/svelte'
  import { api, errText, type Commit, type RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import { fullDateTime, relativeTime } from '../format'
  import { refChip, type RefKind } from '../ops'
  import SplitPane from '../components/SplitPane.svelte'
  import VirtualList from '../components/VirtualList.svelte'
  import CommitDetail from './CommitDetail.svelte'
  import { appendPage, mergeFirstPage } from './history-logic'
  import { t, translateError } from '../i18n/index.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const PAGE = 500

  let commits = $state<Commit[]>([])
  let loading = $state(false)
  let loaded = $state(false)
  let done = $state(false)
  let error = $state('')
  let selectedHash = $state<string | null>(null)
  let remotes = $state<string[]>(['origin', 'upstream'])
  let listEl = $state<HTMLDivElement>()
  /** Bumped on every reset so late responses from an older load are dropped. */
  let gen = 0

  const selectedIndex = $derived(selectedHash ? commits.findIndex((c) => c.hash === selectedHash) : -1)
  const selected = $derived(selectedIndex >= 0 ? commits[selectedIndex] : null)
  let now = $state(Date.now() / 1000)

  /** Repo whose commits are in `commits` (a different repo starts from scratch). */
  let loadedFor = ''

  async function reload() {
    const g = ++gen
    const id = repo.id
    // Only the first page is re-fetched; the loaded tail below it is kept when unchanged
    // (see mergeFirstPage), and paging continues from there.
    loading = true
    error = ''
    try {
      const page = (await api.log(id, 0, PAGE)) ?? []
      if (g !== gen) return
      now = Date.now() / 1000
      const merged = mergeFirstPage(loadedFor === id ? commits : [], page, PAGE)
      loadedFor = id
      commits = merged.list
      if (merged.done !== null) done = merged.done
      // Keep the selected commit (and so the scroll anchor) when it still exists.
      if (!selectedHash || !commits.some((c) => c.hash === selectedHash)) selectedHash = commits[0]?.hash ?? null
    } catch (e) {
      if (g !== gen) return
      error = errText(e)
      commits = []
      done = true
    } finally {
      if (g === gen) {
        loading = false
        loaded = true
      }
    }
  }

  async function loadMore() {
    if (loading || done || !loaded) return
    const g = gen
    loading = true
    try {
      const page = (await api.log(repo.id, commits.length, PAGE)) ?? []
      if (g !== gen) return
      commits = appendPage(commits, page)
      done = page.length < PAGE
    } catch (e) {
      if (g !== gen) return
      error = errText(e)
      done = true
    } finally {
      if (g === gen) loading = false
    }
  }

  async function loadRemotes() {
    try {
      const bs = (await api.branches(repo.id)) ?? []
      const names = new Set<string>()
      for (const b of bs) if (b.remote && b.name.includes('/')) names.add(b.name.slice(0, b.name.indexOf('/')))
      if (names.size) remotes = [...names]
    } catch {
      /* keep defaults */
    }
  }

  // Reload when refs/history may have changed (repo:changed with refs: true, manual refresh)
  // or a different repo is shown. Working-tree-only changes don't touch history.
  $effect(() => {
    repo.id
    ui.refsVersion[repo.id]
    untrack(() => {
      reload()
      loadRemotes()
    })
  })

  function move(delta: number) {
    if (!commits.length) return
    const i = Math.max(0, Math.min(commits.length - 1, (selectedIndex < 0 ? -1 : selectedIndex) + delta))
    selectedHash = commits[i].hash
  }

  function onKey(e: KeyboardEvent) {
    const page = Math.max(1, Math.floor((listEl?.clientHeight ?? 280) / 28) - 2)
    const keys: Record<string, number> = {
      ArrowDown: 1, ArrowUp: -1, PageDown: page, PageUp: -page, Home: -Infinity, End: Infinity,
    }
    const d = keys[e.key]
    if (d === undefined) return
    e.preventDefault()
    if (d === -Infinity) selectedHash = commits[0]?.hash ?? null
    else if (d === Infinity) selectedHash = commits[commits.length - 1]?.hash ?? null
    else move(d)
  }

</script>

{#snippet commitRow(i: number)}
  {@const c = commits[i]}
  {#if c}
    {@const sel = c.hash === selectedHash}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_interactive_supports_focus -->
    <div
      role="option"
      id="commit-{repo.id.length}-{c.hash}"
      aria-selected={sel}
      aria-posinset={i + 1}
      aria-setsize={commits.length}
      class="grid h-7 cursor-default items-center gap-3 px-3 {sel ? 'bg-selection text-selection-fg' : 'hover:bg-hover'}"
      style="grid-template-columns: minmax(0,1fr) 160px 104px 72px"
      onclick={() => {
        selectedHash = c.hash
        listEl?.focus()
      }}
    >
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
    <div
      class="section-header grid h-7 shrink-0 items-center gap-3 border-b border-line px-3"
      style="grid-template-columns: minmax(0,1fr) 160px 104px 72px"
    >
      <div class="truncate">{t('history.subject')}</div>
      <div class="truncate">{t('history.author')}</div>
      <div class="truncate">{t('history.date')}</div>
      <div class="truncate">{t('history.commit')}</div>
    </div>
    <div
      bind:this={listEl}
      class="relative min-h-0 flex-1 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus"
      tabindex="0"
      role="listbox"
      aria-label={t('history.aria')}
      aria-activedescendant={selectedHash ? `commit-${repo.id.length}-${selectedHash}` : undefined}
      onkeydown={onKey}
    >
      {#if error && !commits.length}
        <div class="p-4 text-[12px] text-deleted select-text">{t('history.loadFailed', { error: translateError(error) })}</div>
      {:else if loaded && !commits.length}
        <div class="flex h-full items-center justify-center text-muted">{t('history.empty')}</div>
      {:else}
        <VirtualList count={commits.length} rowHeight={28} row={commitRow} onEndReached={loadMore} scrollToIndex={selectedIndex} />
        {#if loading && commits.length}
          <div class="pointer-events-none absolute right-3 bottom-2 rounded-md border border-line bg-surface-2 px-2 py-0.5 text-[11px] text-muted shadow-pop">
            {t('history.loadingMore')}
          </div>
        {/if}
      {/if}
    </div>
  </div>
{/snippet}

{#snippet detailPane()}
  <CommitDetail {repo} commit={selected} />
{/snippet}

<SplitPane name="history" direction="v" initial={380} min={140} a={listPane} b={detailPane} />

<style>
  /* Ref chips: neutral fill, semantic text + icon (readable on plain, hover and selected rows). */
  .ref-chip {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: 3px;
    max-width: 180px;
    height: 18px;
    padding: 0 5px;
    border: 1px solid var(--chip-border);
    border-radius: 4px;
    background: var(--chip-bg);
    font-size: var(--fs-label);
    font-weight: 500;
    line-height: 1;
  }
  .ref-head {
    color: var(--accent);
    font-weight: 600;
    border-color: color-mix(in srgb, var(--accent) 45%, var(--chip-border));
  }
  .ref-branch {
    color: var(--added);
  }
  .ref-remote {
    color: var(--renamed);
  }
  .ref-tag {
    color: var(--modified);
  }
</style>
