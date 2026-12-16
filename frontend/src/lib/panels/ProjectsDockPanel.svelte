<script lang="ts">
  // The projects panel (list navigation). With no repo open the welcome screen shows its own copy
  // (the dock is covered then), so this one is mounted only while a repo is open.
  import ProjectsPanel from '../components/ProjectsPanel.svelte'
  import { ui } from '../state.svelte'
</script>

{#if ui.tabs.length}<ProjectsPanel />{/if}
