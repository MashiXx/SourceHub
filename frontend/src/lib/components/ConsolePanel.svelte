<script lang="ts" module>
  import { api, onEvent } from '../api'
  import { consoleStore } from '../console.svelte'

  // One backend subscription however many panels are mounted.
  let attached = 0
  let detach: (() => void) | null = null

  function attach(): () => void {
    if (attached++ === 0) {
      detach = onEvent('console:lines', (ls) => consoleStore.pushLines(ls))
      // History and live events can overlap (merged by seq); a reply that races a Clear is dropped.
      const token = consoleStore.historyToken()
      api.consoleHistory().then((ls) => consoleStore.pushHistory(ls, token), (e) => console.warn('console history', e))
    }
    return () => {
      if (--attached === 0) {
        detach?.()
        detach = null
      }
    }
  }
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { ArrowDownToLine, Eye, EyeOff, Search, Trash2, X } from '@lucide/svelte'
  import VirtualList from './VirtualList.svelte'
  import { t } from '../i18n/index.svelte'
  import { ui } from '../state.svelte'
  import { consoleEvents, consoleRows, formatMillis, isErrorText, parseFileLine, visibleLines, type ConsoleLine, type FileCode } from '../console.svelte'

  /** onclose: the close button (the dock hides the console panel). */
  let { onclose }: { onclose?: () => void } = $props()

  const ROW = 20
  const store = consoleStore
  const rows = $derived(consoleRows(visibleLines(store, ui.activeId)))
  const repoNames = $derived(new Map(ui.tabs.map((r) => [r.id, r.name])))

  /** Command line of each process (for the exit announcement). */
  const commandOf = $derived.by(() => {
    const m = new Map<number, string>()
    for (const l of store.lines) if (l.kind === 'cmd') m.set(l.proc, l.text)
    return m
  })

  // Screen readers hear only finished commands (one polite announcement), never the output stream.
  const mountedAt = Date.now()
  const announcement = $derived.by(() => {
    for (let i = rows.length - 1; i >= 0; i--) {
      const l = rows[i]
      if (l.kind !== 'exit') continue
      if (l.time < mountedAt) return ''
      const p = { command: commandOf.get(l.proc) ?? '', duration: formatMillis(l.millis), code: l.code }
      return l.code === 0 ? t('console.done', p) : t('console.doneFailed', p)
    }
    return ''
  })

  onMount(attach)

  // Follow tracks the scroll position: scrolling up away from the bottom turns it off, reaching
  // the bottom turns it on. While off, the row at the top of the viewport stays put when lines are
  // added (or the oldest ones dropped by the cap).
  let list = $state<VirtualList>()
  let anchor: { seq: number; offset: number } | null = null
  function onListScroll(el: HTMLDivElement) {
    const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - ROW / 2
    if (atBottom !== store.follow) store.follow = atBottom
    const i = Math.floor(el.scrollTop / ROW)
    anchor = rows[i] ? { seq: rows[i].seq, offset: el.scrollTop - i * ROW } : null
  }
  $effect(() => {
    const r = rows
    untrack(() => {
      if (store.follow || !anchor || !list) return
      const seq = anchor.seq
      const i = r.findIndex((l) => l.seq === seq)
      if (i >= 0) list.setScrollTop(i * ROW + anchor.offset)
    })
  })

  function clearAll() {
    store.clear()
    api.consoleClear().catch((e) => console.warn('console clear', e))
  }

  const time = (ms: number) => new Date(ms).toLocaleTimeString()
  const codeClass: Record<FileCode, string> = { A: 'text-added', D: 'text-deleted', C: 'text-conflict', R: 'text-renamed', M: 'text-modified', U: 'text-modified', G: 'text-modified' }
</script>

{#snippet line(i: number)}
  {@const l = rows[i] as ConsoleLine}
  {#if l.kind === 'cmd'}
    <div class="row cmd" data-kind="cmd">
      <span class="text-muted">{time(l.time)}</span>
      {#if l.repoId && repoNames.get(l.repoId)}<span class="repo">{repoNames.get(l.repoId)}</span>{/if}
      <span class="truncate font-semibold" title={l.text}>{l.text}</span>
    </div>
  {:else if l.kind === 'exit'}
    <div class="row exit" data-kind="exit" data-code={l.code}>
      {#if l.code === 0}
        <span class="text-added" aria-hidden="true">✓</span><span class="text-muted">{t('console.ok', { duration: formatMillis(l.millis) })}</span>
      {:else}
        <span class="text-conflict" aria-hidden="true">✗</span><span class="text-conflict">{t('console.failed', { code: l.code, duration: formatMillis(l.millis) })}</span>
      {/if}
    </div>
  {:else}
    {@const f = parseFileLine(l.text)}
    {#if f}
      <button type="button" class="row out file {codeClass[f.code]}" data-kind={l.kind} data-code={f.code} title={t('console.openFile', { path: f.path })} onclick={() => consoleEvents.onFileClick(l.repoId, f.path)}>
        <span class="truncate">{l.text}</span>
      </button>
    {:else}
      <div class="row out {l.kind === 'err' && isErrorText(l.text) ? 'text-conflict' : l.kind === 'err' ? 'text-muted' : ''}" data-kind={l.kind}>
        <span class="truncate">{l.text}</span>
      </div>
    {/if}
  {/if}
{/snippet}

<section class="console flex h-full min-h-0 flex-col bg-surface-1" aria-label={t('console.title')} data-console>
  <div class="panel-head pr-1.5 pl-3" role="toolbar" aria-label={t('console.toolbar')}>
    <span class="section-header shrink-0">{t('console.title')}</span>
    <label class="search relative min-w-0 flex-1">
      <span class="sr-only">{t('console.search')}</span>
      <Search size={13} class="pointer-events-none absolute top-1.5 left-2 text-muted" aria-hidden="true" />
      <input type="search" placeholder={t('console.search')} spellcheck="false" autocomplete="off" bind:value={store.query} />
    </label>
    <!-- Follow is the one labelled action; Clear and Background are icons (name + tooltip), then the scope. -->
    <button type="button" class="tb icon" aria-label={t('console.clear')} title={t('console.clear')} onclick={clearAll}><Trash2 size={14} aria-hidden="true" /></button>
    <button type="button" class="tb {store.follow ? 'on' : ''}" aria-pressed={store.follow} onclick={() => (store.follow = !store.follow)}>
      <ArrowDownToLine size={13} aria-hidden="true" />{t('console.follow')}
    </button>
    <button
      type="button"
      class="tb icon {store.showBackground ? 'on' : ''}"
      aria-pressed={store.showBackground}
      aria-label={t('console.background')}
      title={t('console.backgroundHint')}
      onclick={() => (store.showBackground = !store.showBackground)}
    >
      {#if store.showBackground}<Eye size={14} aria-hidden="true" />{:else}<EyeOff size={14} aria-hidden="true" />{/if}
    </button>
    <span class="sep" aria-hidden="true"></span>
    <div class="seg-track" role="group" aria-label={t('console.scope')}>
      <button type="button" class="seg {store.scope === 'repo' ? 'on' : ''}" aria-pressed={store.scope === 'repo'} onclick={() => (store.scope = 'repo')}>{t('console.scope.repo')}</button>
      <button type="button" class="seg {store.scope === 'all' ? 'on' : ''}" aria-pressed={store.scope === 'all'} onclick={() => (store.scope = 'all')}>{t('console.scope.all')}</button>
    </div>
    {#if onclose}
      <button type="button" class="tb icon" aria-label={t('console.close')} title={t('console.close')} onclick={onclose}><X size={14} aria-hidden="true" /></button>
    {/if}
  </div>
  <div class="sr-only" role="log" aria-live="polite">{announcement}</div>
  <div class="lines min-h-0 flex-1" role="region" aria-label={t('console.lines')}>
    {#if rows.length === 0}
      <p class="p-3 text-muted" data-console-empty>{store.lines.length === 0 ? t('console.empty') : t('console.noMatch')}</p>
    {:else}
      <VirtualList bind:this={list} count={rows.length} rowHeight={ROW} row={line} scrollToIndex={store.follow ? rows.length - 1 : -1} onscroll={onListScroll} />
    {/if}
  </div>
</section>

<style>
  .lines {
    font-family: var(--font-mono);
    font-size: var(--fs-meta);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 20px;
    padding: 0 12px;
    white-space: pre;
    text-align: left;
  }
  /* A command starts a block: a short accent mark at the left edge and the bold command text, no
     full-width rule or band (repeated for every background command they made the log look striped). */
  .row.cmd {
    box-shadow: inset 2px 0 0 color-mix(in srgb, var(--accent) 70%, transparent);
  }
  .row.out {
    padding-left: 24px;
  }
  .row.exit {
    gap: 6px;
    padding-left: 24px;
  }
  .row.file:hover {
    background: var(--hover);
  }
  .repo {
    flex-shrink: 0;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--chip-bg);
    font-family: var(--font-sans);
  }
  .search input {
    width: 100%;
    max-width: 260px;
    height: 26px;
    padding: 0 8px 0 26px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-1);
    font-size: var(--fs-meta);
  }
  .tb {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: 5px;
    height: 26px;
    padding: 0 8px;
    border-radius: 6px;
    font-size: var(--fs-meta);
    color: var(--text-muted);
    white-space: nowrap;
  }
  .tb.icon {
    width: 28px;
    justify-content: center;
    padding: 0;
  }
  .sep {
    width: 1px;
    height: 16px;
    flex-shrink: 0;
    background: var(--border-panel);
  }
  .tb:hover {
    background: var(--hover);
    color: var(--text);
  }
  .tb.on {
    background: var(--accent-soft);
    color: var(--text);
  }
</style>
