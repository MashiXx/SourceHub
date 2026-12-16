<script lang="ts">
  import RepoPanel from './RepoPanel.svelte'
  import LocalChanges from '../views/LocalChanges.svelte'
</script>

<RepoPanel panel="changes">
  {#snippet children(repo)}<LocalChanges {repo} />{/snippet}
</RepoPanel>
