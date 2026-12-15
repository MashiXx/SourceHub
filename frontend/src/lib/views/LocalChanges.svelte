<script lang="ts">
  import type { RepoInfo } from '../api'
  let { repo }: { repo: RepoInfo } = $props()
</script>

<div class="p-4 text-muted">LocalChanges (đang xây dựng) — {repo.name}</div>
