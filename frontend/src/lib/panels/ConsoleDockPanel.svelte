<script lang="ts">
  // The console is app-wide (one panel, lines of every repo; its scope filter picks the active one).
  import ConsolePanel from '../components/ConsolePanel.svelte'
  import { dock } from '../dock/dock.svelte'
</script>

<ConsolePanel onclose={() => dock.hide('console')} />
