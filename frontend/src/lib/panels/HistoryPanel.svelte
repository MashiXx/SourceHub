<script lang="ts">
  import RepoPanel from './RepoPanel.svelte'
  import HistoryPane from './HistoryPane.svelte'
</script>

<RepoPanel panel="history">
  {#snippet children(repo)}<HistoryPane {repo} />{/snippet}
</RepoPanel>
