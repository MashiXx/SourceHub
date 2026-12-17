<script lang="ts">
  import { Archive, GitBranchPlus, GitCommitHorizontal, RefreshCw } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { refreshAll, ui } from '../state.svelte'
  import OpsButtons from './OpsButtons.svelte'
  import ThemeToggle from './ThemeToggle.svelte'
  import { t } from '../i18n/index.svelte'
  import { repoCaps } from '../vcs-ui'
  import { openRefDialog } from '../ref-actions.svelte'
  import { command, shortcutText } from '../commands'

  let { repo }: { repo: RepoInfo } = $props()

  const caps = $derived(repoCaps(repo))
  // The daily loop on the toolbar (SmartGit): Commit (to the commit message) and Stash, as the menu commands.
  const commitCmd = command('repo.commit')
  const stashCmd = command('repo.stash')
  const busy = $derived(!!ui.mutation[repo.id])
  let spinning = $state(false)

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
    <span class="appbar-sep" aria-hidden="true"></span>
    <button class="appbar-btn" title={t('appbar.commitTip', { key: shortcutText(commitCmd.shortcut ?? '') })} disabled={busy} onclick={() => commitCmd.run()}>
      <GitCommitHorizontal size={18} />
      <span>{t('appbar.commit')}</span>
    </button>
    {#if caps.stash}
      <button class="appbar-btn" title={t('appbar.stashTip')} disabled={busy} onclick={() => stashCmd.run()}>
        <Archive size={18} />
        <span>{t('appbar.stash')}</span>
      </button>
    {/if}
  </div>

  <div class="flex-1"></div>

  <div class="flex items-center">
    <button class="appbar-btn" title={t('appbar.refreshTip')} onclick={doRefresh}>
      <RefreshCw size={18} class={spinning ? 'spin' : ''} />
      <span>{t('appbar.refresh')}</span>
    </button>
    <ThemeToggle />
  </div>
</header>

<style>
  .appbar-sep {
    width: 1px;
    height: 28px;
    margin: 0 4px;
    background: var(--border-panel);
  }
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

</style>
