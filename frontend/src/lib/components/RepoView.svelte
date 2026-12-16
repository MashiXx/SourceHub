<script lang="ts">
  import type { RepoInfo } from '../api'
  import { setConsoleOpen, ui } from '../state.svelte'
  import ConsolePanel from './ConsolePanel.svelte'
  import AppBar from './AppBar.svelte'
  import OpProgress from './OpProgress.svelte'
  import OperationBanner from './OperationBanner.svelte'
  import Sidebar from './Sidebar.svelte'
  import SplitPane from './SplitPane.svelte'
  import LocalChanges from '../views/LocalChanges.svelte'
  import History from '../views/History.svelte'
  import StashView from '../views/StashView.svelte'
  import MergeEditor from '../views/MergeEditor.svelte'
  import FileHistory from '../views/FileHistory.svelte'
  import Blame from '../views/Blame.svelte'
  import RepoBrowser from '../views/RepoBrowser.svelte'
  import RevGraph from '../views/RevGraph.svelte'
  import ExplorerDirs from './ExplorerDirs.svelte'
  import ExplorerFiles from './ExplorerFiles.svelte'

  let { repo }: { repo: RepoInfo } = $props()

  const view = $derived(ui.view[repo.id] ?? 'changes')
  // Mount each view on first visit, then keep it alive (hidden) so selection/scroll survive switches.
  let seen = $state({ changes: false, history: false, stash: false, merge: false, fileHistory: false, blame: false, repoBrowser: false, revGraph: false, explorer: false })
  $effect(() => {
    if (!seen[view]) seen[view] = true
  })
</script>

<div class="fade-in flex h-full flex-col">
  <AppBar {repo} />
  <OpProgress {repo} />
  <OperationBanner {repo} />
  <!-- Temporary console host (bottom split) until the dock layout hosts ConsolePanel as a panel. -->
  <div class="min-h-0 flex-1">
    <SplitPane name="console-height" direction="v" sized="b" initial={240} min={120} solo={!ui.consoleOpen}>
      {#snippet a()}{@render workspace()}{/snippet}
      {#snippet b()}<ConsolePanel onclose={() => setConsoleOpen(false)} />{/snippet}
    </SplitPane>
  </div>
</div>

{#snippet workspace()}
  <div class="workspace h-full min-h-0 flex-1 bg-surface-0">
    <SplitPane name="sidebar" direction="h" initial={240} min={180}>
      {#snippet a()}
        <Sidebar {repo} />
      {/snippet}
      {#snippet b()}
        <main class="content-card relative h-full bg-surface-1">
          {#if seen.changes || view === 'changes'}
            <div class="fade-in absolute inset-0 {view === 'changes' ? '' : 'hidden'}"><LocalChanges {repo} /></div>
          {/if}
          {#if seen.history || view === 'history'}
            <div class="fade-in absolute inset-0 {view === 'history' ? '' : 'hidden'}"><History {repo} /></div>
          {/if}
          {#if seen.stash || view === 'stash'}
            <div class="fade-in absolute inset-0 {view === 'stash' ? '' : 'hidden'}"><StashView {repo} /></div>
          {/if}
          {#if seen.merge || view === 'merge'}
            <div class="fade-in absolute inset-0 {view === 'merge' ? '' : 'hidden'}"><MergeEditor {repo} /></div>
          {/if}
          {#if seen.fileHistory || view === 'fileHistory'}
            <div class="fade-in absolute inset-0 {view === 'fileHistory' ? '' : 'hidden'}"><FileHistory {repo} /></div>
          {/if}
          {#if seen.blame || view === 'blame'}
            <div class="fade-in absolute inset-0 {view === 'blame' ? '' : 'hidden'}"><Blame {repo} /></div>
          {/if}
          {#if seen.repoBrowser || view === 'repoBrowser'}
            <div class="fade-in absolute inset-0 {view === 'repoBrowser' ? '' : 'hidden'}"><RepoBrowser {repo} /></div>
          {/if}
          {#if seen.explorer || view === 'explorer'}
            <!-- Temporary host of the explorer panels (Task 6 moves them into dock panels). -->
            <div class="fade-in absolute inset-0 {view === 'explorer' ? '' : 'hidden'}" data-explorer>
              <SplitPane name="explorer" direction="h" initial={260} min={160}>
                {#snippet a()}
                  <ExplorerDirs {repo} shown={view === 'explorer'} />
                {/snippet}
                {#snippet b()}
                  <ExplorerFiles {repo} shown={view === 'explorer'} />
                {/snippet}
              </SplitPane>
            </div>
          {/if}
          {#if seen.revGraph || view === 'revGraph'}
            <div class="fade-in absolute inset-0 {view === 'revGraph' ? '' : 'hidden'}"><RevGraph {repo} /></div>
          {/if}
        </main>
      {/snippet}
    </SplitPane>
  </div>
{/snippet}

<style>
  /* The working area is one raised "card" (surface-1, hairline border, rounded top-left corner) set
   * into the quieter frame formed by the toolbar and sidebar (surface-0). The sidebar splitter is
   * transparent at rest: the card edge is the boundary; it still lights up on hover/drag/focus. */
  .content-card {
    border-top: 1px solid var(--border);
    border-left: 1px solid var(--border);
    border-top-left-radius: 10px;
    box-shadow: var(--shadow-card);
    overflow: hidden;
  }
  .workspace > :global(div > [role='separator']:not(:hover):not(:focus-visible):not(.bg-accent)) {
    background: transparent;
  }
</style>
