<script lang="ts">
  // Merge options (default / --no-ff / --squash) and Reset mode (soft / mixed / hard) dialogs.
  // Hard reset asks a second, danger confirmation (in history-edit.reset) before anything runs.
  import { LoaderCircle } from '@lucide/svelte'
  import type { RepoInfo, ResetMode } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { t } from '../i18n/index.svelte'
  import { currentBranchLabel, merge, reset, type HistoryDialogRequest } from '../history-edit.svelte'

  let { repo, request, onclose }: { repo: RepoInfo; request: HistoryDialogRequest; onclose: () => void } = $props()

  type MergeMode = 'ff' | 'noff' | 'squash'
  let mergeMode = $state<MergeMode>('ff')
  let resetMode = $state<ResetMode>('mixed')
  let busy = $state(false)
  const branch = $derived(currentBranchLabel(repo.id))
  const title = $derived(
    request.mode === 'merge' ? t('op.mergeTitle', { branch }) : t('op.resetTitle', { branch, hash: request.shortHash }),
  )
  const options = $derived(
    request.mode === 'merge'
      ? (['ff', 'noff', 'squash'] as const).map((m) => ({ value: m, label: t(`op.mergeMode.${m}`), hint: t(`op.mergeMode.${m}Hint`) }))
      : (['soft', 'mixed', 'hard'] as const).map((m) => ({ value: m, label: t(`op.resetMode.${m}`), hint: t(`op.resetMode.${m}Hint`) })),
  )

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (busy) return
    busy = true
    // Read everything first: closing unmounts this component (its props go away). The result,
    // or a stop on conflicts, is reported by toasts and the banner; hard reset confirms first.
    const r = repo
    const req = request
    const opts = { noFF: mergeMode === 'noff', squash: mergeMode === 'squash' }
    const mode = resetMode
    onclose()
    if (req.mode === 'merge') await merge(r, req.ref, opts)
    else await reset(r, req.hash, req.shortHash, mode)
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="w-[480px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-history-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-history-title" class="truncate text-[15px] font-semibold" title={title}>{title}</h2>
    {#if request.mode === 'merge'}
      <p class="mt-2 text-[13px] break-words text-muted">{t('op.mergeMessage', { ref: request.ref, branch })}</p>
    {:else}
      <p class="mt-2 truncate text-[13px] text-muted" title={request.subject}><span class="font-mono">{request.shortHash}</span> {request.subject}</p>
    {/if}
    <form class="mt-4 flex flex-col gap-3" onsubmit={submit}>
      <fieldset class="flex flex-col gap-1.5" disabled={busy}>
        <legend class="mb-1.5 text-[12px] font-medium text-fg">{request.mode === 'merge' ? t('op.mergeModeLabel') : t('op.resetModeLabel')}</legend>
        {#each options as o, i (o.value)}
          <label class="opt flex cursor-pointer items-start gap-2 rounded-md border border-line px-3 py-2" class:danger={o.value === 'hard'}>
            {#if request.mode === 'merge'}
              <input type="radio" name="sh-merge-mode" value={o.value} bind:group={mergeMode} class="mt-0.5" data-autofocus={i === 0 || undefined} />
            {:else}
              <input type="radio" name="sh-reset-mode" value={o.value} bind:group={resetMode} class="mt-0.5" data-autofocus={o.value === 'mixed' || undefined} />
            {/if}
            <span class="flex min-w-0 flex-col">
              <span class="text-[13px] font-medium text-fg">{o.label}</span>
              <span class="text-[12px] text-muted">{o.hint}</span>
            </span>
          </label>
        {/each}
      </fieldset>
      <div class="mt-2 flex items-center justify-end gap-2">
        {#if busy}<LoaderCircle size={14} class="mr-auto animate-spin text-accent" aria-hidden="true" />{/if}
        <button type="button" class="btn-secondary" disabled={busy} onclick={onclose}>{t('common.cancel')}</button>
        <button type="submit" class="btn-primary" class:btn-danger={request.mode === 'reset' && resetMode === 'hard'} disabled={busy}>
          {request.mode === 'merge' ? t('op.mergeOk') : resetMode === 'hard' ? t('op.resetHardOk') + '…' : t('op.resetOk')}
        </button>
      </div>
    </form>
  </div>
</div>

<style>
  .opt:hover {
    background: var(--hover);
  }
  .opt:has(input:checked) {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .opt.danger:has(input:checked) {
    border-color: var(--deleted);
    background: var(--deleted-bg);
  }
  .opt:has(input:focus-visible) {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .btn-secondary {
    height: 32px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-2);
    font-weight: 500;
  }
  .btn-secondary:hover:not(:disabled) {
    background: var(--hover);
  }
  .btn-primary {
    height: 32px;
    padding: 0 16px;
    border-radius: 6px;
    background: var(--button-primary);
    color: var(--button-primary-text);
    font-weight: 500;
  }
  .btn-primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
  .btn-primary.btn-danger {
    background: var(--button-danger);
  }
  .btn-primary.btn-danger:hover:not(:disabled) {
    background: var(--button-danger-hover);
  }
  .btn-primary:disabled,
  .btn-secondary:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
