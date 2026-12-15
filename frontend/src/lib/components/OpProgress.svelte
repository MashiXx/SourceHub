<script lang="ts">
  import { LoaderCircle } from '@lucide/svelte'
  import { errText, type RepoInfo } from '../api'
  import { cancelOp, ui } from '../state.svelte'
  import { lastProgress } from '../ops'
  import { toast } from '../toast.svelte'
  import { t } from '../i18n/index.svelte'
  import { vcsLabels } from '../vcs-ui'

  let { repo }: { repo: RepoInfo } = $props()

  const op = $derived(ui.ops[repo.id])
  const progress = $derived(op ? lastProgress(op.line) : null)
  let canceling = $state(false)

  // Reset once the op is gone (a cancel requested while pending survives the id arriving).
  $effect(() => {
    if (!op) canceling = false
  })

  async function cancel() {
    if (!op) return
    canceling = true
    try {
      await cancelOp(repo.id)
    } catch (e) {
      canceling = false
      toast('error', t('ops.cancelFailed'), errText(e))
    }
  }
</script>

{#if op && progress}
  <div class="flex h-7 shrink-0 items-center gap-2 border-b border-line bg-surface-0 px-3 text-[12px]" role="status">
    <LoaderCircle size={14} class="shrink-0 animate-spin text-accent" />
    <span class="shrink-0 font-medium text-fg">{t(vcsLabels(repo).running[op.kind])}</span>
    <span class="min-w-0 flex-1 truncate text-muted" title={progress.phase}>{progress.phase}</span>
    <div class="track h-1 w-40 shrink-0 overflow-hidden rounded-full bg-surface-3">
      {#if progress.percent === null}
        <div class="indeterminate h-full w-1/3 rounded-full bg-accent"></div>
      {:else}
        <div class="h-full rounded-full bg-accent transition-[width] duration-200" style="width:{progress.percent}%"></div>
      {/if}
    </div>
    <span class="w-8 shrink-0 text-right font-mono text-[11px] text-muted tabular-nums">
      {progress.percent === null ? '' : `${progress.percent}%`}
    </span>
    <button
      class="h-[22px] shrink-0 rounded-md border border-line bg-surface-1 px-2.5 text-[12px] text-fg hover:bg-hover disabled:opacity-50"
      disabled={canceling}
      onclick={cancel}
    >
      {canceling ? t('ops.canceling') : t('common.cancel')}
    </button>
  </div>
{/if}

<style>
  .indeterminate {
    animation: sh-indeterminate 1.2s ease-in-out infinite;
  }
  @keyframes sh-indeterminate {
    0% {
      transform: translateX(-100%);
    }
    100% {
      transform: translateX(300%);
    }
  }
</style>
