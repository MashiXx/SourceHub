<script lang="ts">
  import { onMount } from 'svelte'
  import { closeTab, openFolderDialog, refresh, startApp, ui } from './lib/state.svelte'
  import { dialog } from './lib/dialogs.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import Welcome from './lib/components/Welcome.svelte'
  import RepoView from './lib/components/RepoView.svelte'
  import Dialogs from './lib/components/Dialogs.svelte'
  import Toasts from './lib/components/Toasts.svelte'

  let ready = $state(false)

  onMount(() => {
    startApp().finally(() => (ready = true))
  })

  function cycle(step: number) {
    const n = ui.tabs.length
    if (n < 2) return
    const i = ui.tabs.findIndex((t) => t.id === ui.activeId)
    ui.activeId = ui.tabs[(i + step + n) % n].id
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'F5' && !dialog.current) {
      e.preventDefault()
      const id = ui.activeId
      if (id) {
        ui.version[id] = (ui.version[id] ?? 0) + 1
        refresh(id)
      }
      return
    }
    if (!e.ctrlKey || e.altKey || e.metaKey || dialog.current) return
    const k = e.key.toLowerCase()
    const id = ui.activeId
    if (k === 'o' && !e.shiftKey) {
      e.preventDefault()
      openFolderDialog()
    } else if (k === 'w' && !e.shiftKey) {
      e.preventDefault()
      if (id) closeTab(id)
    } else if (e.key === 'Tab') {
      e.preventDefault()
      cycle(e.shiftKey ? -1 : 1)
    } else if ((e.code === 'Digit1' || e.code === 'Digit2') && !e.shiftKey && id) {
      e.preventDefault()
      ui.view[id] = e.code === 'Digit1' ? 'changes' : 'history'
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="flex h-full flex-col bg-surface-0 text-fg">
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

<Dialogs />
<Toasts />
