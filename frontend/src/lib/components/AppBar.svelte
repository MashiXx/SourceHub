<script lang="ts">
  import { ArrowDown, ArrowUp, GitBranch, GitBranchPlus, RefreshCw } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { refreshAll, ui } from '../state.svelte'
  import OpsButtons from './OpsButtons.svelte'
  import ThemeToggle from './ThemeToggle.svelte'
  import { t, tn } from '../i18n/index.svelte'
  import { repoCaps, repoKind, vcsLabels } from '../vcs-ui'
  import { openRefDialog } from '../ref-actions.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const status = $derived(ui.status[repo.id])
  const caps = $derived(repoCaps(repo))
  const labels = $derived(vcsLabels(repo))
  /** SVN shows the working-copy revision (e.g. r1287) next to the branch. */
  const revision = $derived(repoKind(repo) === 'svn' && status && !status.detached ? status.headShort : '')
  let spinning = $state(false)

  const branch = $derived.by(() => {
    if (!status) return null
    if (status.detached || (!status.branch && !status.noCommits)) return { name: status.headShort || 'HEAD', detached: true }
    return { name: status.branch || 'main', detached: false }
  })

  async function doRefresh() {
    spinning = true
    await refreshAll(repo.id)
    setTimeout(() => (spinning = false), 300)
  }
</script>

<header class="flex h-[52px] shrink-0 items-center gap-2 bg-surface-0 px-2">
  <div class="flex items-center">
    <OpsButtons {repo} />
    {#if caps.branchOps}
      <button
        class="appbar-btn"
        title={t('refs.newBranchTip')}
        disabled={!!ui.mutation[repo.id]}
        onclick={() => openRefDialog({ repoId: repo.id, mode: 'branch', target: '' })}
      >
        <GitBranchPlus size={18} />
        <span>{t('refs.toolbarBranch')}</span>
      </button>
    {/if}
  </div>

  <div class="flex-1"></div>

  {#if branch}
    <div
      class="branch-chip"
      title={status?.upstream ? `${branch.name} → ${status.upstream}` : branch.name}
    >
      <GitBranch size={14} class="shrink-0 text-accent" />
      <span class="truncate {branch.detached ? 'font-mono' : ''}">{branch.name}</span>
      {#if branch.detached}<span class="font-normal text-muted">{t('appbar.detached')}</span>{/if}
      {#if status?.noCommits}<span class="font-normal italic text-muted">{t('appbar.noCommits')}</span>{/if}
      {#if revision}<span class="font-mono font-normal text-muted" title={t('appbar.revision')}>{revision}</span>{/if}
      <!-- "Ahead" only means something when commits can be pushed (not for SVN). -->
      {#if caps.push && status && status.ahead > 0}
        <span class="flex items-center text-muted tabular-nums" title={tn('appbar.ahead', status.ahead)}><ArrowUp size={12} />{status.ahead}</span>
      {/if}
      {#if status && status.behind > 0}
        <span class="flex items-center text-muted tabular-nums" title={tn(labels.behindChip, status.behind)}><ArrowDown size={12} />{status.behind}</span>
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
  /* Toolbar button: 18px icon above a 12px caption. Shared with ThemeToggle (and mirrored by OpsButtons). */
  :global(.appbar-btn) {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    min-width: 52px;
    height: 44px;
    padding: 0 6px;
    border-radius: 6px;
    color: var(--text);
    font-size: var(--fs-meta);
    line-height: 1;
    white-space: nowrap;
  }
  :global(.appbar-btn > span) {
    color: var(--text-muted);
  }
  :global(.appbar-btn:hover),
  :global(.appbar-btn[aria-expanded='true']) {
    background: var(--hover);
  }
  :global(.appbar-btn:hover > span) {
    color: var(--text);
  }
  :global(.appbar-btn:active) {
    background: var(--surface-3);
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

  .branch-chip {
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: 280px;
    height: 28px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: var(--fs-meta);
    font-weight: 500;
  }
</style>
