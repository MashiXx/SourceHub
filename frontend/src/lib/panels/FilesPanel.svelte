<script lang="ts">
  // Explorer files table. The snapshot loads only while the panel is on screen (spec §8.5).
  import RepoPanel from './RepoPanel.svelte'
  import ExplorerFiles from '../components/ExplorerFiles.svelte'
  import { dock } from '../dock/dock.svelte'
  import { repoCaps } from '../vcs-ui'
  import { t } from '../i18n/index.svelte'
</script>

<RepoPanel panel="files" unavailable={(r) => (repoCaps(r).explorer ? null : t('dock.noExplorer'))}>
  {#snippet children(repo)}<ExplorerFiles {repo} shown={dock.isOnScreen('files')} />{/snippet}
</RepoPanel>
