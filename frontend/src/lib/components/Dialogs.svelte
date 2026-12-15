<script lang="ts">
  import { dialog, closeDialog } from '../dialogs.svelte'
  import { translateError } from '../i18n/index.svelte'

  function key(e: KeyboardEvent) {
    if (!dialog.current) return
    if (e.key === 'Escape') closeDialog(null)
  }
</script>

<svelte:window onkeydown={key} />

{#if dialog.current}
  {@const d = dialog.current}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="fixed inset-0 z-50 grid place-items-center bg-black/40" onclick={() => closeDialog(null)}>
    <div
      class="w-[440px] max-w-[90vw] rounded-lg border border-line bg-surface-1 p-5 shadow-pop"
      onclick={(e) => e.stopPropagation()}
      role="dialog"
      tabindex="-1"
      aria-modal="true"
      aria-label={d.title}
    >
      <div class="text-[15px] font-semibold">{d.title}</div>
      <div class="mt-2 text-muted leading-relaxed whitespace-pre-wrap">{d.message}</div>
      {#if d.detail}
        <pre class="mt-3 max-h-40 overflow-auto rounded-md bg-surface-2 p-2 font-mono text-[12px] whitespace-pre-wrap">{translateError(d.detail)}</pre>
      {/if}
      <div class="mt-5 flex justify-end gap-2">
        {#each d.options as o, i (o.value)}
          <!-- svelte-ignore a11y_autofocus -->
          <button
            autofocus={i === d.options.length - 1}
            class="h-8 rounded-md px-3 font-medium transition-colors
              {o.danger ? 'bg-deleted text-white hover:brightness-110' : o.primary ? 'bg-accent text-white hover:brightness-110' : 'bg-surface-2 hover:bg-surface-3'}"
            onclick={() => closeDialog(o.value)}>{o.label}</button
          >
        {/each}
      </div>
    </div>
  </div>
{/if}
