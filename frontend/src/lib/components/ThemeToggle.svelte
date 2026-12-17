<script lang="ts">
  import { fadeT, popT } from '../motion'
  import { Check, Monitor, Moon, Sun } from '@lucide/svelte'
  import { api, errText } from '../api'
  import { applyTheme, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { t } from '../i18n/index.svelte'
  import { popupMenu } from '../a11y/menu'

  /** compact: a small icon-only button for the title bar. */
  let { compact = false }: { compact?: boolean } = $props()

  type Theme = 'system' | 'dark' | 'light'
  const options: { value: Theme; key: string; icon: typeof Sun }[] = [
    { value: 'system', key: 'theme.system', icon: Monitor },
    { value: 'dark', key: 'theme.dark', icon: Moon },
    { value: 'light', key: 'theme.light', icon: Sun },
  ]

  let open = $state(false)
  let root: HTMLDivElement
  let trigger = $state<HTMLButtonElement>()
  const current = $derived(options.find((o) => o.value === ui.theme) ?? options[0])

  async function pick(theme: Theme) {
    open = false
    applyTheme(theme)
    try {
      await api.setTheme(theme)
    } catch (e) {
      toast('error', t('theme.saveFailed'), errText(e))
    }
  }

  function outside(e: PointerEvent) {
    if (open && !root.contains(e.target as Node)) open = false
  }
</script>

<!-- Keys inside the menu (arrows, Escape → back to the button) are handled by popupMenu. -->
<svelte:window onpointerdown={outside} />

<div class="relative" bind:this={root}>
  <button
    class={compact ? 'tb-theme' : 'appbar-btn'}
    aria-label={compact ? t('theme.label') : undefined}
    title={t('theme.tip', { name: t(current.key) })}
    aria-haspopup="menu"
    aria-expanded={open}
    bind:this={trigger}
    onclick={() => (open = !open)}
  >
    <current.icon size={compact ? 14 : 18} />
    {#if !compact}<span>{t('theme.label')}</span>{/if}
  </button>
  {#if open}
    <div class="absolute top-full right-0 z-40 mt-1 w-44 origin-top-right rounded-lg border border-line bg-surface-1 p-1 shadow-pop" in:popT out:fadeT role="menu" aria-label={t('theme.label')} use:popupMenu={{ trigger, onclose: () => (open = false) }}>
      {#each options as o (o.value)}
        <button
          class="flex h-7 w-full items-center gap-2 rounded-md px-2 text-left hover:bg-hover focus-visible:bg-selection focus-visible:text-selection-fg focus-visible:outline-none {o.value === ui.theme
            ? 'text-accent'
            : ''}"
          role="menuitemradio"
          aria-checked={o.value === ui.theme}
          tabindex="-1"
          onclick={() => pick(o.value)}
        >
          <o.icon size={14} />
          <span class="flex-1">{t(o.key)}</span>
          {#if o.value === ui.theme}<Check size={14} />{/if}
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .tb-theme {
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    color: var(--text);
    outline: none;
  }
  .tb-theme:hover,
  .tb-theme[aria-expanded='true'] {
    background: color-mix(in srgb, var(--text) 8%, transparent);
  }
  .tb-theme:focus-visible {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
</style>
