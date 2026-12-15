<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  import { dialog, closeDialog, initialFocusIndex, cappedItems } from '../dialogs.svelte'
  import { t, translateError } from '../i18n/index.svelte'
  import { focusTrap } from '../a11y/focus-trap'

  const titleId = 'sh-dialog-title'
  const descId = 'sh-dialog-desc'

  function key(e: KeyboardEvent) {
    if (!dialog.current) return
    if (e.key === 'Escape') {
      e.preventDefault()
      closeDialog(null)
    }
  }
</script>

<svelte:window onkeydown={key} />

{#if dialog.current}
  {@const d = dialog.current}
  {@const focusAt = initialFocusIndex(d.options)}
  {@const list = d.items?.length ? cappedItems(d.items) : null}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="fixed inset-0 z-50 grid place-items-center bg-[rgb(12_16_22/0.36)]" in:fadeT onclick={() => closeDialog(null)}>
    <div in:dialogT
      class="w-[460px] max-w-[90vw] rounded-xl border border-line bg-surface-1 p-5 shadow-dialog"
      onclick={(e) => e.stopPropagation()}
      role={d.options.some((o) => o.danger) ? 'alertdialog' : 'dialog'}
      tabindex="-1"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={descId}
      use:focusTrap
    >
      <div id={titleId} class="text-[15px] font-semibold">{d.title}</div>
      <div id={descId}>
        <div class="mt-2 text-muted leading-relaxed whitespace-pre-wrap">{d.message}</div>
        {#if d.warning}
          <div class="mt-2 font-medium leading-relaxed text-deleted">{d.warning}</div>
        {/if}
        {#if list}
          <ul class="mt-3 max-h-48 overflow-auto rounded-md border border-line bg-surface-2 px-2.5 py-1.5 font-mono text-[12px] leading-[20px]">
            {#each list.shown as item, i (i)}
              <li class="truncate" title={item}>{item}</li>
            {/each}
            {#if list.more > 0}
              <li class="font-sans text-muted">{t('dialog.andMore', { n: list.more })}</li>
            {/if}
          </ul>
        {/if}
      </div>
      {#if d.detail}
        <pre class="mt-3 max-h-40 overflow-auto rounded-md bg-surface-2 p-2 font-mono text-[12px] whitespace-pre-wrap">{translateError(d.detail)}</pre>
      {/if}
      <div class="mt-5 flex justify-end gap-2">
        {#each d.options as o, i (o.value)}
          <button
            type="button"
            data-autofocus={i === focusAt ? '' : undefined}
            class="h-8 rounded-md px-3 font-medium transition-colors
              {o.danger ? 'bg-danger text-on-primary hover:bg-danger-hover' : o.primary ? 'bg-primary text-on-primary hover:bg-primary-hover' : 'bg-surface-2 hover:bg-hover border border-line'}"
            onclick={() => closeDialog(o.value)}>{o.label}</button
          >
        {/each}
      </div>
    </div>
  </div>
{/if}
