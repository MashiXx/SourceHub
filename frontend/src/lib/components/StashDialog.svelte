<script lang="ts">
  // "Stash changes" form: optional message, include untracked files, keep the index.
  import { LoaderCircle } from '@lucide/svelte'
  import { errText, type RepoInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { runMutation } from '../state.svelte'
  import { saveStash } from '../stash.svelte'
  import { toast } from '../toast.svelte'

  let { repo, onclose }: { repo: RepoInfo; onclose: () => void } = $props()

  let message = $state('')
  let untracked = $state(false)
  let keepIndex = $state(false)
  let busy = $state(false)
  let error = $state('')

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (busy) return
    busy = true
    error = ''
    try {
      const ran = await runMutation(repo.id, 'stash', () => saveStash(repo, message.trim(), untracked, keepIndex))
      if (!ran) return
      toast('success', t('stash.saved'))
      onclose()
    } catch (err) {
      error = errText(err)
    } finally {
      busy = false
    }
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
    class="w-[460px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-stash-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-stash-title" class="text-[15px] font-semibold">{t('stash.dialog.title')}</h2>
    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      <label class="flex flex-col gap-1">
        <span class="lbl">{t('stash.field.message')}</span>
        <input class="field" type="text" spellcheck="false" autocomplete="off" data-autofocus name="stash-message" disabled={busy} bind:value={message} />
      </label>
      <label class="flex items-center gap-2 text-[13px]">
        <input type="checkbox" disabled={busy} bind:checked={untracked} />{t('stash.field.untracked')}
      </label>
      <label class="flex items-center gap-2 text-[13px]">
        <input type="checkbox" disabled={busy} bind:checked={keepIndex} />{t('stash.field.keepIndex')}
      </label>

      {#if error}
        {@const detail = errorDetail(error)}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
          <div class="break-words text-fg">{translateError(error)}</div>
          {#if detail}<pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>{/if}
        </div>
      {/if}

      <div class="mt-2 flex items-center justify-end gap-2">
        {#if busy}<LoaderCircle size={14} class="mr-auto animate-spin text-accent" aria-hidden="true" />{/if}
        <button type="button" class="btn-secondary" disabled={busy} onclick={onclose}>{t('common.cancel')}</button>
        <button type="submit" class="btn-primary" disabled={busy}>{t('stash.submit')}</button>
      </div>
    </form>
  </div>
</div>

<style>
  .lbl {
    font-size: 12px;
    font-weight: 500;
    color: var(--text);
  }
  .field {
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: 13px;
  }
  .field:hover:not(:disabled) {
    border-color: var(--text-muted);
  }
  .field:focus-visible {
    border-color: var(--focus-ring);
  }
  .field:disabled {
    opacity: 0.6;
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
  .btn-primary:disabled {
    cursor: not-allowed;
    background: var(--surface-3);
    color: var(--text-muted);
  }
  .btn-secondary:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
