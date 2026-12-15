<script lang="ts">
  import { onMount } from 'svelte'
  import { startApp, ui } from './lib/state.svelte'
  import { applyStoredZoom, handleShortcut, host } from './lib/commands'
  import TitleBar from './lib/components/TitleBar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import RepoView from './lib/components/RepoView.svelte'
  import Dialogs from './lib/components/Dialogs.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import ShortcutsDialog from './lib/components/ShortcutsDialog.svelte'
  import AboutDialog from './lib/components/AboutDialog.svelte'
  import CheckoutDialog from './lib/components/CheckoutDialog.svelte'
  import SignInDialog from './lib/components/SignInDialog.svelte'
  import { signIn } from './lib/auth.svelte'

  let ready = $state(false)
  let modal = $state<'shortcuts' | 'about' | 'checkout' | null>(null)

  host.showShortcuts = () => (modal = 'shortcuts')
  host.showAbout = () => (modal = 'about')
  host.showCheckout = () => (modal = 'checkout')
  host.modalOpen = () => modal !== null || signIn.current !== null

  applyStoredZoom()

  onMount(() => {
    startApp().finally(() => (ready = true))
  })

  // All app shortcuts live in lib/commands.ts (shared with the menu bar).
  function onKey(e: KeyboardEvent) {
    handleShortcut(e)
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="flex h-full flex-col bg-surface-0 text-fg">
  <TitleBar />
  <TabBar />
  <div class="relative min-h-0 flex-1">
    {#if ui.tabs.length === 0}
      {#if ready}<Welcome />{/if}
    {:else}
      {#each ui.tabs as repo (repo.id)}
        <div class="absolute inset-0 {repo.id === ui.activeId ? '' : 'hidden'}">
          <RepoView {repo} />
        </div>
      {/each}
    {/if}
  </div>
</div>

{#if modal === 'shortcuts'}<ShortcutsDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'about'}<AboutDialog onclose={() => (modal = null)} />{/if}
{#if modal === 'checkout'}<CheckoutDialog onclose={() => (modal = null)} />{/if}
{#if signIn.current}
  {#key signIn.current}<SignInDialog request={signIn.current} />{/key}
{/if}
<Dialogs />
<Toasts />
