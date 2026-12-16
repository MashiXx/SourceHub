<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  // Keyboard Shortcuts: every command from the registry, grouped by menu, with a filter.
  import { Search, X } from '@lucide/svelte'
  import { commandLabel, commands, menus, shortcutKeys } from '../commands'
  import { t } from '../i18n/index.svelte'
  import { focusTrap } from '../a11y/focus-trap'

  let { onclose }: { onclose: () => void } = $props()
  let q = $state('')

  // Radio choices (theme/language/diff layout/layout presets) are settings, not actions, and the
  // per-panel show/hide and move commands are menu / palette lists — skip them here.
  const listed = commands.filter((c) => !c.id.match(/^view\.(theme|lang|diff|preset|panel|move)\./))

  const groups = $derived.by(() => {
    const needle = q.trim().toLowerCase()
    return menus
      .map((m) => ({
        title: t(m.labelKey),
        rows: listed
          .filter((c) => c.group === m.id)
          .map((c) => ({ id: c.id, label: commandLabel(c), keys: shortcutKeys(c.shortcut) }))
          .filter((r) => !needle || r.label.toLowerCase().includes(needle) || r.keys.join('+').toLowerCase().includes(needle)),
      }))
      .filter((g) => g.rows.length)
  })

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
<div class="fixed inset-0 z-50 flex justify-center bg-scrim pt-[12vh]" in:fadeT|global onclick={onclose}>
  <div in:dialogT|global
    class="flex h-fit max-h-[min(600px,76vh)] w-[560px] max-w-[92vw] flex-col overflow-hidden rounded-xl border border-line bg-raised shadow-dialog"
    onclick={(e) => e.stopPropagation()}
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-shortcuts-title"
    use:focusTrap
  >
    <div class="flex h-11 shrink-0 items-center gap-2 border-b border-line pr-2 pl-4">
      <h2 id="sh-shortcuts-title" class="flex-1 text-[14px] font-semibold">{t('shortcuts.title')}</h2>
      <button
        type="button"
        class="grid size-7 place-items-center rounded-md text-muted hover:bg-hover hover:text-fg"
        title={t('shortcuts.close')}
        aria-label={t('shortcuts.close')}
        onclick={onclose}><X size={16} /></button
      >
    </div>
    <div class="shrink-0 px-3 pt-3 pb-1">
      <label class="flex h-8 items-center gap-2 rounded-md border border-line-strong bg-surface-1 px-2.5 focus-within:border-focus">
        <Search size={14} class="shrink-0 text-muted" />
        <input
          data-autofocus
          aria-label={t('shortcuts.filter')}
          class="h-full min-w-0 flex-1 bg-transparent text-[13px] text-fg outline-none placeholder:text-muted"
          placeholder={t('shortcuts.filter')}
          spellcheck="false"
          bind:value={q}
        />
      </label>
    </div>
    <div class="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
      {#each groups as g (g.title)}
        <div class="section-header px-1 pt-3 pb-1">{g.title}</div>
        {#each g.rows as r (r.id)}
          <div class="flex h-7 items-center gap-3 rounded-md px-1 hover:bg-hover">
            <span class="min-w-0 flex-1 truncate">{r.label}</span>
            <span class="flex shrink-0 items-center gap-1">
              {#each r.keys as k, i (i)}
                <kbd>{k}</kbd>
              {:else}
                <span class="text-[12px] text-muted">—</span>
              {/each}
            </span>
          </div>
        {/each}
      {:else}
        <div class="py-10 text-center text-muted">{t('shortcuts.empty')}</div>
      {/each}
    </div>
  </div>
</div>

<style>
  kbd {
    display: inline-grid;
    place-items: center;
    min-width: 20px;
    height: 20px;
    padding: 0 6px;
    border-radius: 4px;
    border: 1px solid var(--border);
    border-bottom-width: 2px;
    background: var(--surface-2);
    font-family: var(--font-sans);
    font-size: 12px;
    font-weight: 500;
    color: var(--text);
    line-height: 1;
  }
</style>
