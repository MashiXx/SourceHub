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

  async function reload() {
    const g = ++gen
    // Re-fetch at least as many commits as were shown, so the list doesn't jump back.
    const limit = Math.max(PAGE, Math.ceil(commits.length / PAGE) * PAGE)
    loading = true
    error = ''
    try {
      const page = (await api.log(repo.id, 0, limit)) ?? []
      if (g !== gen) return
      now = Date.now() / 1000
      commits = page
      done = page.length < limit
      if (!selectedHash || !page.some((c) => c.hash === selectedHash)) selectedHash = page[0]?.hash ?? null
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
      commits.push(...page)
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

  // Full reload when the repo changes on disk (or a different repo is shown).
  $effect(() => {
    repo.id
    ui.version[repo.id]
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

  const chipVar: Record<RefKind, string> = {
    head: 'var(--accent)',
    branch: 'var(--added)',
    remote: 'var(--renamed)',
    tag: 'var(--modified)',
  }
  function chipStyle(kind: RefKind) {
    const c = chipVar[kind]
    return `color:${c};background:color-mix(in srgb, ${c} 18%, transparent);border-color:color-mix(in srgb, ${c} 40%, transparent)`
  }
</script>

{#snippet commitRow(i: number)}
  {@const c = commits[i]}
  {#if c}
    {@const sel = c.hash === selectedHash}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      role="row"
      tabindex="-1"
      aria-selected={sel}
      class="grid h-7 cursor-default items-center gap-3 px-3 {sel ? 'bg-accent-soft' : 'hover:bg-surface-2'}"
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
            class="inline-flex h-[18px] max-w-[180px] shrink-0 items-center gap-1 rounded-[4px] border px-1.5 text-[11px] leading-none {chip.kind === 'head' ? 'font-semibold' : 'font-medium'}"
            style={chipStyle(chip.kind)}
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
      <div class="truncate font-mono text-[11.5px] text-muted">{c.shortHash}</div>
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
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div bind:this={listEl} class="relative min-h-0 flex-1 outline-none" tabindex="0" role="grid" aria-label={t('history.aria')} onkeydown={onKey}>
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
