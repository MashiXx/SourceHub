<script lang="ts">
  // Activity log: every notification of this session (errors included after their toast was
  // dismissed or pushed out of the stack), newest first.
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { t, translateError } from '../i18n/index.svelte'
  import { activity, clearActivity, MAX_ACTIVITY } from '../toast.svelte'

  let { onclose }: { onclose: () => void } = $props()

  const entries = $derived([...activity.list].reverse())
  let open = $state<Record<number, boolean>>({})

  const time = (ms: number) => new Date(ms).toLocaleTimeString()

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<svelte:window onkeydown={key} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global onclick={onclose}>
  <div
    in:dialogT|global
    class="flex max-h-[80vh] w-[560px] max-w-[92vw] flex-col rounded-xl border border-line bg-raised shadow-dialog"
    onclick={(e) => e.stopPropagation()}
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-activity-title"
    aria-describedby="sh-activity-note"
    data-activity-log
    use:focusTrap
  >
    <div class="shrink-0 border-b border-line px-5 pt-4 pb-3">
      <h2 id="sh-activity-title" class="text-[15px] font-semibold">{t('activity.title')}</h2>
      <p id="sh-activity-note" class="mt-1 text-[12px] text-muted">{t('activity.note', { n: MAX_ACTIVITY })}</p>
    </div>
    <div class="min-h-0 flex-1 overflow-y-auto px-2 py-2">
      {#if entries.length === 0}
        <p class="px-3 py-6 text-center text-[12px] text-muted">{t('activity.empty')}</p>
      {:else}
        <ul class="flex flex-col">
          {#each entries as e (e.id)}
            {@const msg = e.detail ? translateError(e.detail) : ''}
            <li class="rounded-md px-3 py-2 hover:bg-hover" data-activity-kind={e.kind}>
              <div class="flex items-baseline gap-2">
                <span
                  class="shrink-0 text-[12px] font-semibold {e.kind === 'error'
                    ? 'text-deleted'
                    : e.kind === 'success'
                      ? 'text-added'
                      : 'text-accent'}">{t(`activity.${e.kind}`)}</span
                >
                <span class="min-w-0 flex-1 font-medium break-words select-text">{e.title}</span>
                <span class="shrink-0 font-mono text-[12px] text-muted tabular-nums">{time(e.at)}</span>
              </div>
              {#if msg && msg !== e.title}
                <div class="mt-0.5 text-[12px] break-words text-muted select-text">{msg.length > 300 && !open[e.id] ? msg.slice(0, 300) + '…' : msg}</div>
              {/if}
              {#if e.detail && (e.detail !== msg || msg.length > 300)}
                <button
                  type="button"
                  class="mt-1 text-[12px] text-muted underline-offset-2 hover:text-fg hover:underline"
                  aria-expanded={!!open[e.id]}
                  onclick={() => (open[e.id] = !open[e.id])}>{open[e.id] ? t('toast.hideDetails') : t('toast.showDetails')}</button
                >
                {#if open[e.id]}
                  <pre class="mt-1 max-h-48 overflow-auto rounded bg-surface-2 p-2 font-mono text-[12px] whitespace-pre-wrap select-text">{e.detail}</pre>
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
    <div class="flex shrink-0 justify-end gap-2 border-t border-line px-5 py-3">
      <button
        type="button"
        class="h-8 rounded-md border border-line bg-surface-2 px-3 font-medium hover:bg-hover disabled:opacity-50"
        disabled={entries.length === 0}
        onclick={clearActivity}>{t('activity.clear')}</button
      >
      <button type="button" class="h-8 rounded-md bg-primary px-4 font-medium text-on-primary hover:bg-primary-hover" data-autofocus onclick={onclose}
        >{t('activity.close')}</button
      >
    </div>
  </div>
</div>
