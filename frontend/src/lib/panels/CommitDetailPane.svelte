<script lang="ts">
  // The commit selected in the history panel (shared per-repo history store), with its files and diff.
  import type { RepoInfo } from '../api'
  import { repoHistory } from '../views/history-pager'
  import CommitDetail from '../views/CommitDetail.svelte'

  let { repo }: { repo: RepoInfo } = $props()
  const pager = $derived(repoHistory(repo))
  const commit = $derived(pager.selectedHash ? (pager.commits.find((c) => c.hash === pager.selectedHash) ?? null) : null)
</script>

<CommitDetail {repo} {commit} />
