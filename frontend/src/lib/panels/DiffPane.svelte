<script lang="ts">
  // The diff panel of one repo: the selected change's diff, or the three-way merge editor while the
  // repo's view is "merge" (kept mounted once opened, so unsaved resolutions survive a switch).
  import type { RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import ChangesDiff from '../views/ChangesDiff.svelte'
  import MergeEditor from '../views/MergeEditor.svelte'

  let { repo }: { repo: RepoInfo } = $props()
  const merge = $derived((ui.view[repo.id] ?? 'changes') === 'merge')
  let seenMerge = $state(false)
  $effect(() => {
    if (merge) seenMerge = true
  })
</script>

{#if seenMerge || merge}
  <div class="fade-in absolute inset-0 {merge ? '' : 'hidden'}"><MergeEditor {repo} /></div>
{/if}
<div class="absolute inset-0 {merge ? 'hidden' : ''}"><ChangesDiff {repo} /></div>
