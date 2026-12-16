<script lang="ts">
  import RepoPanel from './RepoPanel.svelte'
  import Sidebar from '../components/Sidebar.svelte'
</script>

<RepoPanel panel="sidebar">
  {#snippet children(repo)}<Sidebar {repo} />{/snippet}
</RepoPanel>
