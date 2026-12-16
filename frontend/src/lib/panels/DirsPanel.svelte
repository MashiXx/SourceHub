<script lang="ts">
  // Explorer folders. The snapshot loads only while the panel is on screen (spec §8.5).
  import RepoPanel from './RepoPanel.svelte'
  import ExplorerDirs from '../components/ExplorerDirs.svelte'
  import { dock } from '../dock/dock.svelte'
  import { repoCaps } from '../vcs-ui'
  import { t } from '../i18n/index.svelte'
</script>

<RepoPanel panel="dirs" unavailable={(r) => (repoCaps(r).explorer ? null : t('dock.noExplorer'))}>
  {#snippet children(repo)}<ExplorerDirs {repo} shown={dock.isOnScreen('dirs')} />{/snippet}
</RepoPanel>
