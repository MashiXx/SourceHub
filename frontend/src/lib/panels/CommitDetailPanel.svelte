<script lang="ts">
  import RepoPanel from './RepoPanel.svelte'
  import CommitDetailPane from './CommitDetailPane.svelte'
</script>

<RepoPanel panel="commit-detail">
  {#snippet children(repo)}<CommitDetailPane {repo} />{/snippet}
</RepoPanel>
