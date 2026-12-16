<script lang="ts">
  // The history panel of one repo hosts the history-family views (spec §8.2): the commit list,
  // stashes, file history, blame, repository browser and revision graph. Each is mounted on first
  // visit and then kept (hidden) so selection and scroll survive switches.
  import type { RepoInfo } from '../api'
  import { historyModeOf } from '../dock/keep.svelte'
  import { dock } from '../dock/dock.svelte'
  import History from '../views/History.svelte'
  import StashView from '../views/StashView.svelte'
  import FileHistory from '../views/FileHistory.svelte'
  import Blame from '../views/Blame.svelte'
  import RepoBrowser from '../views/RepoBrowser.svelte'
  import RevGraph from '../views/RevGraph.svelte'

  let { repo }: { repo: RepoInfo } = $props()
  const mode = $derived(historyModeOf(repo.id))
  let seen = $state<Record<string, boolean>>({})
  $effect(() => {
    if (!seen[mode]) seen[mode] = true
  })
  /** The commit list shows the selected commit under it unless the commit-detail panel is in the dock. */
  const detail = $derived(!dock.isVisible('commit-detail'))
</script>

{#snippet pane(name: string, body: import('svelte').Snippet)}
  {#if seen[name] || mode === name}
    <div class="fade-in absolute inset-0 {mode === name ? '' : 'hidden'}">{@render body()}</div>
  {/if}
{/snippet}

{#snippet history()}<History {repo} {detail} />{/snippet}
{#snippet stash()}<StashView {repo} />{/snippet}
{#snippet fileHistory()}<FileHistory {repo} />{/snippet}
{#snippet blame()}<Blame {repo} />{/snippet}
{#snippet repoBrowser()}<RepoBrowser {repo} />{/snippet}
{#snippet revGraph()}<RevGraph {repo} />{/snippet}

{@render pane('history', history)}
{@render pane('stash', stash)}
{@render pane('fileHistory', fileHistory)}
{@render pane('blame', blame)}
{@render pane('repoBrowser', repoBrowser)}
{@render pane('revGraph', revGraph)}
