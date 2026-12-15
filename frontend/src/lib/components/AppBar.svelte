<script lang="ts">
  import { ArrowDown, ArrowUp, FileDiff, GitBranch, History, RefreshCw } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { refresh, ui, type View } from '../state.svelte'
  import OpsButtons from './OpsButtons.svelte'
  import ThemeToggle from './ThemeToggle.svelte'
  import { t, tn } from '../i18n/index.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const status = $derived(ui.status[repo.id])
  const view = $derived(ui.view[repo.id] ?? 'changes')
  const changeCount = $derived(status ? (status.staged?.length ?? 0) + (status.unstaged?.length ?? 0) : 0)
  let spinning = $state(false)

  const branch = $derived.by(() => {
    if (!status) return null
    if (status.detached || (!status.branch && !status.noCommits)) return { name: status.headShort || 'HEAD', detached: true }
    return { name: status.branch || 'main', detached: false }
  })

  function setView(v: View) {
    ui.view[repo.id] = v
  }

  async function doRefresh() {
    spinning = true
    ui.version[repo.id] = (ui.version[repo.id] ?? 0) + 1
    await refresh(repo.id)
    setTimeout(() => (spinning = false), 300)
  }
</script>

<header class="flex h-14 shrink-0 items-center gap-3 border-b border-line bg-surface-1 px-2">
  <div class="segmented" role="tablist" aria-label={t('appbar.viewMode')}>
    <button
      class="seg {view === 'changes' ? 'on' : ''}"
      role="tab"
      aria-selected={view === 'changes'}
      title={t('nav.changesTip')}
      onclick={() => setView('changes')}
    >
      <span class="relative">
        <FileDiff size={18} />
        {#if changeCount > 0}
          <span class="count">{changeCount > 999 ? '999+' : changeCount}</span>
        {/if}
      </span>
      <span>{t('nav.changes')}</span>
    </button>
    <button
      class="seg {view === 'history' ? 'on' : ''}"
      role="tab"
      aria-selected={view === 'history'}
      title={t('nav.historyTip')}
      onclick={() => setView('history')}
    >
      <History size={18} />
      <span>{t('nav.history')}</span>
    </button>
  </div>

  <div class="h-8 w-px bg-line"></div>

  <div class="flex items-center">
    <OpsButtons {repo} />
  </div>

  <div class="flex-1"></div>

  {#if branch}
    <div
      class="flex h-7 max-w-[280px] items-center gap-1.5 rounded-md border border-accent/30 bg-accent-soft px-2 text-[12px] font-medium text-accent"
      title={status?.upstream ? `${branch.name} → ${status.upstream}` : branch.name}
    >
      <GitBranch size={14} class="shrink-0" />
      <span class="truncate {branch.detached ? 'font-mono' : ''}">{branch.name}</span>
      {#if branch.detached}<span class="font-normal opacity-75">{t('appbar.detached')}</span>{/if}
      {#if status?.noCommits}<span class="font-normal italic opacity-75">{t('appbar.noCommits')}</span>{/if}
      {#if status && status.ahead > 0}
        <span class="flex items-center tabular-nums" title={tn('appbar.ahead', status.ahead)}><ArrowUp size={12} />{status.ahead}</span>
      {/if}
      {#if status && status.behind > 0}
        <span class="flex items-center tabular-nums" title={tn('appbar.behind', status.behind)}><ArrowDown size={12} />{status.behind}</span>
      {/if}
    </div>
  {/if}

  <div class="flex items-center">
    <button class="appbar-btn" title={t('appbar.refreshTip')} onclick={doRefresh}>
      <RefreshCw size={18} class={spinning ? 'spin' : ''} />
      <span>{t('appbar.refresh')}</span>
    </button>
    <ThemeToggle />
  </div>
</header>

<style>
  /* Square app-bar button: 18px icon above an 11px caption (UI Style). Shared with ThemeToggle. */
  :global(.appbar-btn) {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-width: 48px;
    height: 44px;
    padding: 0 6px;
    border-radius: 6px;
    color: var(--text-muted);
    font-size: 11px;
    line-height: 1;
    white-space: nowrap;
  }
  :global(.appbar-btn:hover) {
    background: var(--surface-3);
    color: var(--text);
  }
  :global(.appbar-btn:disabled) {
    opacity: 0.45;
    pointer-events: none;
  }
  :global(.spin) {
    animation: spin 0.6s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  .segmented {
    display: flex;
    gap: 2px;
    padding: 2px;
    border-radius: 8px;
    background: var(--surface-2);
  }
  .seg {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-width: 56px;
    height: 44px;
    padding: 0 10px;
    border-radius: 6px;
    color: var(--text-muted);
    font-size: 11px;
    line-height: 1;
    white-space: nowrap;
  }
  .seg:hover {
    color: var(--text);
  }
  .seg.on {
    background: var(--surface-3);
    color: var(--accent);
    font-weight: 600;
  }
  :global([data-theme='light']) .seg.on {
    background: var(--surface-1);
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.1), 0 0 0 1px var(--border);
  }
  .count {
    position: absolute;
    top: -6px;
    left: 12px;
    min-width: 16px;
    height: 14px;
    padding: 0 4px;
    border-radius: 7px;
    background: var(--accent);
    color: #fff;
    font-size: 10px;
    font-weight: 600;
    line-height: 14px;
    text-align: center;
  }
</style>
