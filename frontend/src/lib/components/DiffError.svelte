<script lang="ts">
  // Persistent inline diff failure for the selected file: translated message, raw detail
  // behind a toggle, and Retry. Replaces the diff area instead of "Select a file".
  import { TriangleAlert } from '@lucide/svelte'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'

  let { path, error, retrying = false, onretry }: { path: string; error: string; retrying?: boolean; onretry: () => void } = $props()

  const name = $derived(path.split('/').pop() || path)
  const translated = $derived(translateError(error))
  /** Long or multi-line raw output (e.g. git stderr) shows its first line; the rest is behind Details. */
  const long = $derived(translated.includes('\n') || translated.length > 200)
  const message = $derived(long ? translated.split('\n')[0].slice(0, 200) + '…' : translated)
  const detail = $derived.by(() => {
    const raw = errorDetail(error)
    if (raw && raw !== translated) return raw
    return long ? translated : ''
  })
  let open = $state(false)
</script>

<div class="flex h-full items-center justify-center bg-surface-1 p-6" data-diff-error>
  <div class="w-full max-w-[520px] rounded-lg border border-line bg-surface-2 p-4 shadow-card" role="alert">
    <div class="flex items-start gap-2.5">
      <TriangleAlert size={16} class="mt-0.5 shrink-0 text-deleted" aria-hidden="true" />
      <div class="min-w-0 flex-1">
        <div class="font-medium break-words text-fg" title={path}>{t('diffError.title', { name })}</div>
        <div class="mt-1 text-[12px] break-words text-muted select-text">{message}</div>
        <div class="mt-3 flex items-center gap-3">
          <button
            type="button"
            class="h-7 rounded-md border border-line bg-surface-1 px-3 text-[12px] font-medium text-fg hover:bg-hover disabled:opacity-50"
            disabled={retrying}
            onclick={onretry}>{retrying ? t('diffError.retrying') : t('diffError.retry')}</button
          >
          {#if detail}
            <button
              type="button"
              class="text-[12px] text-muted underline-offset-2 hover:text-fg hover:underline"
              aria-expanded={open}
              onclick={() => (open = !open)}>{open ? t('diffError.hideDetails') : t('diffError.showDetails')}</button
            >
          {/if}
        </div>
        {#if open && detail}
          <pre class="mt-2 max-h-48 overflow-auto rounded bg-surface-1 p-2 font-mono text-[12px] whitespace-pre-wrap select-text">{detail}</pre>
        {/if}
      </div>
    </div>
  </div>
</div>
