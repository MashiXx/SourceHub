<script lang="ts">
  // Stopped merge / rebase / cherry-pick / revert: what is going on, how many conflicts are
  // left, and Continue / Skip / Abort. Continue stays disabled until every conflict is staged.
  import { CircleCheck, GitMerge, TriangleAlert } from '@lucide/svelte'
  import type { RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import { t, tn } from '../i18n/index.svelte'
  import { operationBanner } from '../operation'
  import { abortOp, continueOp, skipOp } from '../history-edit.svelte'
  import { openConflict } from '../merge-editor.svelte'
  import { repoCaps } from '../vcs-ui'

  let { repo }: { repo: RepoInfo } = $props()

  // A remote op (pull/fetch/push) or a local mutation running: actions wait.
  const busy = $derived(!!ui.mutation[repo.id] || !!ui.ops[repo.id])
  const b = $derived(operationBanner(ui.status[repo.id], busy))
</script>

{#if b}
  <div
    class="op-banner flex min-h-9 shrink-0 flex-wrap items-center gap-x-3 gap-y-1 border-b px-3 py-1.5 text-[12px]"
    class:conflicted={b.conflicts > 0}
    role="region"
    aria-label={t('op.banner.aria')}
    data-operation={b.op}
  >
    <GitMerge size={15} class="shrink-0 op-icon" aria-hidden="true" />
    <span class="font-semibold text-fg">
      {t(`op.banner.${b.op}`)}{#if b.step}<span class="ml-1 font-normal text-muted">· {t('op.banner.step', { step: b.step })}</span>{/if}
    </span>
    <span class="flex min-w-0 flex-1 items-center gap-1.5" role="status">
      {#if b.conflicts > 0}
        <TriangleAlert size={13} class="shrink-0 text-conflict" aria-hidden="true" />
        <span class="truncate text-fg">{tn('op.banner.conflicts', b.conflicts)}</span>
      {:else}
        <CircleCheck size={13} class="shrink-0 text-added" aria-hidden="true" />
        <span class="truncate text-muted">{t('op.banner.resolved')}</span>
      {/if}
    </span>
    <div class="flex shrink-0 items-center gap-1.5">
      {#if b.conflicts > 0 && repoCaps(repo).conflicts3}
        <button type="button" class="op-btn" title={t('op.resolveTip')} onclick={() => void openConflict(repo)}>{t('op.resolve')}</button>
      {/if}
      <button
        type="button"
        class="op-btn primary"
        disabled={!b.canContinue}
        title={b.conflicts > 0 ? t('op.continueTip') : ''}
        onclick={() => void continueOp(repo)}>{t('op.continue')}</button
      >
      {#if b.op !== 'merge'}
        <button type="button" class="op-btn" disabled={!b.canSkip} title={t('op.skipTip')} onclick={() => void skipOp(repo)}>{t('op.skip')}</button>
      {/if}
      <button type="button" class="op-btn danger" disabled={!b.canAbort} title={t('op.abortTip')} onclick={() => void abortOp(repo)}>{t('op.abort')}</button>
    </div>
  </div>
{/if}

<style>
  .op-banner {
    background: var(--modified-bg);
    border-color: color-mix(in srgb, var(--modified) 35%, transparent);
  }
  .op-banner.conflicted {
    background: var(--conflict-bg);
    border-color: color-mix(in srgb, var(--conflict) 35%, transparent);
  }
  .op-banner :global(.op-icon) {
    color: var(--modified);
  }
  .op-banner.conflicted :global(.op-icon) {
    color: var(--conflict);
  }
  .op-btn {
    height: 24px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-weight: 500;
  }
  .op-btn:hover:not(:disabled) {
    background: var(--hover);
  }
  .op-btn:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .op-btn.primary {
    border-color: transparent;
    background: var(--button-primary);
    color: var(--button-primary-text);
  }
  .op-btn.primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
  .op-btn.danger {
    color: var(--deleted);
  }
  .op-btn:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
