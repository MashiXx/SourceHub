<script lang="ts">
  import { Archive, GitBranchPlus, GitCommitHorizontal, GitMerge, RefreshCw } from '@lucide/svelte'
  import { api, errText, type Branch, type RepoInfo } from '../api'
  import { refreshAll, ui } from '../state.svelte'
  import OpsButtons from './OpsButtons.svelte'
  import { t } from '../i18n/index.svelte'
  import { repoCaps } from '../vcs-ui'
  import { openRefDialog } from '../ref-actions.svelte'
  import { command, shortcutText } from '../commands'
  import { openMerge } from '../history-edit.svelte'
  import { operationOf } from '../operation'
  import { popupMenu } from '../a11y/menu'
  import { fadeT, popT } from '../motion'
  import { toast } from '../toast.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const caps = $derived(repoCaps(repo))
  // The daily loop on the toolbar (SmartGit): Commit (to the commit message) and Stash, as the menu commands.
  const commitCmd = command('repo.commit')
  const stashCmd = command('repo.stash')
  const busy = $derived(!!ui.mutation[repo.id])
  let spinning = $state(false)

  // Merge…: pick the branch to merge into the current one, then the merge dialog (Git only).
  let mergeOpen = $state(false)
  let mergeBtn = $state<HTMLButtonElement>()
  let mergeable = $state<Branch[]>([])
  const stopped = $derived(operationOf(ui.status[repo.id]))
  const mergeBlocked = $derived(busy || !!ui.ops[repo.id] || !!stopped)

  async function toggleMerge() {
    if (mergeOpen) {
      mergeOpen = false
      return
    }
    try {
      const all = (await api.branches(repo.id)) ?? []
      mergeable = all.filter((b) => !b.tag && !b.current && !b.name.endsWith('/HEAD'))
      mergeOpen = true
    } catch (e) {
      toast('error', t('appbar.merge'), errText(e))
    }
  }
  function pickMerge(b: Branch) {
    mergeOpen = false
    openMerge(repo, b.name)
  }
  $effect(() => {
    if (!mergeOpen) return
    const onDown = (e: PointerEvent) => {
      if (!(e.target as Element)?.closest?.('[data-merge-menu]')) mergeOpen = false
    }
    window.addEventListener('pointerdown', onDown, true)
    return () => window.removeEventListener('pointerdown', onDown, true)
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
    {#if caps.historyEdit}
      <div class="relative" data-merge-menu>
        <button
          class="appbar-btn"
          title={stopped ? t('op.blocked', { op: t(`op.name.${stopped}`) }) : t('appbar.mergeTip')}
          aria-haspopup="menu"
          aria-expanded={mergeOpen}
          disabled={mergeBlocked}
          bind:this={mergeBtn}
          onclick={toggleMerge}
        >
          <GitMerge size={18} />
          <span>{t('appbar.merge')}</span>
        </button>
        {#if mergeOpen}
          <div class="merge-menu" in:popT out:fadeT role="menu" aria-label={t('appbar.merge')} use:popupMenu={{ trigger: mergeBtn, onclose: () => (mergeOpen = false) }}>
            {#each mergeable as b (b.remote + b.name)}
              <button
                class="flex h-7 w-full items-center rounded-[4px] px-2 text-left text-[13px] text-fg hover:bg-hover focus-visible:bg-selection focus-visible:text-selection-fg focus-visible:outline-none"
                role="menuitem"
                tabindex="-1"
                onclick={() => pickMerge(b)}>{b.name}</button
              >
            {:else}
              <div class="px-2 py-1.5 text-[12px] text-muted" role="menuitem" aria-disabled="true">{t('appbar.mergeNone')}</div>
            {/each}
          </div>
        {/if}
      </div>
    {/if}
  </div>

  <div class="flex-1"></div>

  <div class="flex items-center">
    <button class="appbar-btn" title={t('appbar.refreshTip')} onclick={doRefresh}>
      <RefreshCw size={18} class={spinning ? 'spin' : ''} />
      <span>{t('appbar.refresh')}</span>
    </button>
  </div>
</header>

<style>
  .merge-menu {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 50;
    min-width: 210px;
    max-height: 320px;
    overflow-y: auto;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface-1);
    box-shadow: var(--shadow-pop);
  }
  .appbar-sep {
    width: 1px;
    height: 28px;
    margin: 0 4px;
    background: var(--border-panel);
  }
  /* Toolbar button: 18px icon above a 12px caption. Mirrored by OpsButtons. */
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
