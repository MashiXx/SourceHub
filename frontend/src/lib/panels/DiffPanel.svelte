<script lang="ts">
  import RepoPanel from './RepoPanel.svelte'
  import DiffPane from './DiffPane.svelte'
</script>

<RepoPanel panel="diff">
  {#snippet children(repo)}<DiffPane {repo} />{/snippet}
</RepoPanel>
