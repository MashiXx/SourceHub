<script lang="ts">
  import { X, Copy, Check } from '@lucide/svelte'
  import { flip } from 'svelte/animate'
  import { flipOpts, toastT } from '../motion'
  import { toasts, dismiss, type Toast } from '../toast.svelte'
  import * as i18nNs from '../i18n/index.svelte'
  import { host } from '../commands'

  const { t: tr, translateError } = i18nNs

  /** Raw detail (e.g. git stderr) of a structured backend error, via i18n's errorDetail when available. */
  function rawDetail(msg: string): string | undefined {
    const fn = (i18nNs as Record<string, unknown>).errorDetail as ((m: string) => string | undefined) | undefined
    if (fn) return fn(msg) || undefined
    try {
      const v = JSON.parse(msg)
      return typeof v?.detail === 'string' && v.detail ? v.detail : undefined
    } catch {
      return undefined
    }
  }

  const LONG = 160

  let open = $state<Record<number, boolean>>({})
  let copied = $state<Record<number, boolean>>({})

  const errors = $derived(toasts.list.filter((x) => x.kind === 'error'))
  const others = $derived(toasts.list.filter((x) => x.kind !== 'error'))

  function view(x: Toast) {
    const raw = x.detail ? rawDetail(x.detail) : undefined
    const translated = x.detail ? translateError(x.detail) : ''
    // A structured error that couldn't be translated: don't show its JSON, just the raw detail.
    const message = raw && translated === x.detail ? '' : translated
    // Long plain messages (raw git output) collapse; structured errors keep the raw text behind the toggle.
    const extra = raw && raw !== message ? raw : message.length > LONG || message.includes('\n') ? message : ''
    return { message, extra }
  }

  async function copy(x: Toast) {
    const v = view(x)
    const text = [x.title, v.message, v.extra && v.extra !== v.message ? v.extra : ''].filter(Boolean).join('\n\n')
    try {
      await navigator.clipboard.writeText(text)
      copied[x.id] = true
      setTimeout(() => (copied[x.id] = false), 1500)
    } catch {
      /* clipboard unavailable */
    }
  }
</script>

{#snippet item(x: Toast)}
  {@const v = view(x)}
  <div
    class="pointer-events-auto rounded-lg border bg-raised p-3 shadow-pop {x.kind === 'error'
      ? 'border-deleted/60'
      : x.kind === 'success'
        ? 'border-added/60'
        : 'border-line'}"
  >
    <div class="flex items-start gap-2">
      <div
        class="mt-1.5 size-2 shrink-0 rounded-full {x.kind === 'error' ? 'bg-deleted' : x.kind === 'success' ? 'bg-added' : 'bg-accent'}"
        aria-hidden="true"
      ></div>
      <div class="min-w-0 flex-1">
        <div class="font-medium">{x.title}</div>
        {#if v.message && v.message !== x.title}
          <div class="mt-0.5 line-clamp-3 text-[12px] leading-snug break-words text-muted select-text">{v.message}</div>
        {/if}
        {#if x.kind === 'error' && x.detail}
          <div class="mt-1.5 flex items-center gap-3">
            {#if v.extra}
              <button
                type="button"
                class="text-[12px] text-muted underline-offset-2 hover:text-fg hover:underline"
                aria-expanded={!!open[x.id]}
                onclick={() => (open[x.id] = !open[x.id])}
              >
                {open[x.id] ? tr('toast.hideDetails') : tr('toast.showDetails')}
              </button>
            {/if}
            <button
              type="button"
              class="inline-flex items-center gap-1 text-[12px] text-muted underline-offset-2 hover:text-fg hover:underline"
              onclick={() => copy(x)}
            >
              {#if copied[x.id]}<Check size={12} aria-hidden="true" />{tr('toast.copied')}{:else}<Copy size={12} aria-hidden="true" />{tr('toast.copyDetails')}{/if}
            </button>
          </div>
          {#if open[x.id] && v.extra}
            <pre class="mt-1.5 max-h-48 overflow-auto rounded bg-surface-2 p-2 font-mono text-[12px] whitespace-pre-wrap select-text">{v.extra}</pre>
          {/if}
        {/if}
      </div>
      <button
        type="button"
        class="grid size-6 shrink-0 place-items-center rounded-md text-muted hover:bg-hover hover:text-fg"
        aria-label={tr('toast.dismiss', { title: x.title })}
        title={tr('toast.dismissShort')}
        onclick={() => dismiss(x.id)}><X size={14} aria-hidden="true" /></button
      >
    </div>
  </div>
{/snippet}

<div class="pointer-events-none fixed right-4 bottom-10 z-40 flex w-[380px] max-w-[calc(100vw-2rem)] flex-col gap-2">
  <!-- Live regions stay mounted so additions are announced: errors assertively, the rest politely. -->
  <div role="alert" aria-live="assertive" class="flex flex-col gap-2">
    {#each errors as x (x.id)}<div animate:flip={flipOpts()} in:toastT out:toastT>{@render item(x)}</div>{/each}
  </div>
  {#if toasts.overflow > 0}
    <button
      type="button"
      class="pointer-events-auto self-end rounded-md border border-line bg-raised px-2.5 py-1 text-[12px] text-muted shadow-pop hover:bg-hover hover:text-fg"
      title={tr('activity.open')}
      onclick={() => host.showActivity()}>{tr('activity.more', { n: toasts.overflow })}</button
    >
  {/if}
  <div role="status" aria-live="polite" class="flex flex-col gap-2">
    {#each others as x (x.id)}<div animate:flip={flipOpts()} in:toastT out:toastT>{@render item(x)}</div>{/each}
  </div>
</div>
