<script lang="ts">
  import { X } from '@lucide/svelte'
  import { toasts, dismiss } from '../toast.svelte'
  import { t as tr, translateError } from '../i18n/index.svelte'

  let open = $state<Record<number, boolean>>({})
</script>

<div class="fixed bottom-4 right-4 z-40 flex w-[380px] flex-col gap-2">
  {#each toasts.list as t (t.id)}
    <div
      class="rounded-lg border bg-surface-1 p-3 shadow-pop {t.kind === 'error'
        ? 'border-deleted/60'
        : t.kind === 'success'
          ? 'border-added/60'
          : 'border-line'}"
    >
      <div class="flex items-start gap-2">
        <div class="mt-1 size-2 shrink-0 rounded-full {t.kind === 'error' ? 'bg-deleted' : t.kind === 'success' ? 'bg-added' : 'bg-accent'}"></div>
        <div class="min-w-0 flex-1">
          <div class="font-medium">{t.title}</div>
          {#if t.detail}
            <button class="mt-1 text-[12px] text-muted hover:text-fg" onclick={() => (open[t.id] = !open[t.id])}>
              {open[t.id] ? tr('toast.hideDetails') : tr('toast.showDetails')}
            </button>
            {#if open[t.id]}
              <pre class="mt-1 max-h-48 overflow-auto rounded bg-surface-2 p-2 font-mono text-[11px] whitespace-pre-wrap select-text">{translateError(t.detail)}</pre>
            {/if}
          {/if}
        </div>
        <button class="text-muted hover:text-fg" aria-label={tr('common.close')} onclick={() => dismiss(t.id)}><X size={14} /></button>
      </div>
    </div>
  {/each}
</div>
