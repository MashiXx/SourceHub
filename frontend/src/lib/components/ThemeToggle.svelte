<script lang="ts">
  import { Check, Monitor, Moon, Sun } from '@lucide/svelte'
  import { api, errText } from '../api'
  import { applyTheme, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { t } from '../i18n/index.svelte'

  type Theme = 'system' | 'dark' | 'light'
  const options: { value: Theme; key: string; icon: typeof Sun }[] = [
    { value: 'system', key: 'theme.system', icon: Monitor },
    { value: 'dark', key: 'theme.dark', icon: Moon },
    { value: 'light', key: 'theme.light', icon: Sun },
  ]

  let open = $state(false)
  let root: HTMLDivElement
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

<svelte:window onpointerdown={outside} onkeydown={(e) => open && e.key === 'Escape' && (open = false)} />

<div class="relative" bind:this={root}>
  <button
    class="appbar-btn {open ? 'bg-surface-3' : ''}"
    title={t('theme.tip', { name: t(current.key) })}
    aria-haspopup="menu"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <current.icon size={18} />
    <span>{t('theme.label')}</span>
  </button>
  {#if open}
    <div class="absolute top-full right-0 z-40 mt-1 w-44 rounded-lg border border-line bg-surface-1 p-1 shadow-pop" role="menu">
      {#each options as o (o.value)}
        <button
          class="flex h-7 w-full items-center gap-2 rounded-md px-2 text-left hover:bg-surface-2 {o.value === ui.theme
            ? 'text-accent'
            : ''}"
          role="menuitemradio"
          aria-checked={o.value === ui.theme}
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
