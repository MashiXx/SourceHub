<script lang="ts">
  // Detail of the stash selected in the sidebar: header with Apply / Pop / Drop, files and diff.
  import type { RepoInfo } from '../api'
  import { t } from '../i18n/index.svelte'
  import { selectedStash } from '../stash.svelte'
  import CommitDetail from './CommitDetail.svelte'

  let { repo }: { repo: RepoInfo } = $props()
  const stash = $derived(selectedStash(repo.id))
</script>

{#if stash}
  <CommitDetail {repo} commit={null} {stash} />
{:else}
  <div class="flex h-full items-center justify-center bg-surface-1 text-muted">{t('stash.select')}</div>
{/if}
