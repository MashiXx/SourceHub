<script lang="ts">
  import type { RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import AppBar from './AppBar.svelte'
  import OpProgress from './OpProgress.svelte'
  import Sidebar from './Sidebar.svelte'
  import SplitPane from './SplitPane.svelte'
  import LocalChanges from '../views/LocalChanges.svelte'
  import History from '../views/History.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const view = $derived(ui.view[repo.id] ?? 'changes')
  // Mount each view on first visit, then keep it alive (hidden) so selection/scroll survive switches.
  let seen = $state({ changes: false, history: false })
  $effect(() => {
    if (!seen[view]) seen[view] = true
  })
</script>

<div class="fade-in flex h-full flex-col">
  <AppBar {repo} />
  <OpProgress {repo} />
  <div class="min-h-0 flex-1">
    <SplitPane name="sidebar" direction="h" initial={240} min={180}>
      {#snippet a()}
        <Sidebar {repo} />
      {/snippet}
      {#snippet b()}
        <main class="relative h-full bg-surface-1">
          {#if seen.changes || view === 'changes'}
            <div class="fade-in absolute inset-0 {view === 'changes' ? '' : 'hidden'}"><LocalChanges {repo} /></div>
          {/if}
          {#if seen.history || view === 'history'}
            <div class="fade-in absolute inset-0 {view === 'history' ? '' : 'hidden'}"><History {repo} /></div>
          {/if}
        </main>
      {/snippet}
    </SplitPane>
  </div>
</div>
