<script lang="ts">
  // Body of a repo-scoped dock panel: renders `children` for every kept-alive repo (only the active
  // one visible), or an explained empty state when no repo is open / the repo can't use the panel.
  // A repo's view is mounted the first time the panel is on screen while that repo is active (like
  // the views of the old single main area), then kept so selection and scroll survive switches.
  import type { Snippet } from 'svelte'
  import type { RepoInfo } from '../api'
  import { ui } from '../state.svelte'
  import { keptRepos } from '../dock/keep.svelte'
  import { t } from '../i18n/index.svelte'
  import { dock } from '../dock/dock.svelte'
  import type { PanelId } from '../dock/layouts'

  let { panel, children, unavailable }: { panel: PanelId; children: Snippet<[RepoInfo]>; /** Why this repo can't use the panel (null: it can). */ unavailable?: (r: RepoInfo) => string | null } = $props()

  const kept = $derived(keptRepos())
  const active = $derived(kept.some((r) => r.id === ui.activeId))
  let seen = $state<Record<string, boolean>>({})
  $effect(() => {
    const id = ui.activeId
    if (id && dock.isOnScreen(panel) && !seen[id]) seen[id] = true
  })
</script>

<div class="relative h-full min-h-0 bg-surface-1">
  {#each kept as repo (repo.id)}
    {@const why = unavailable?.(repo) ?? null}
    <div class="absolute inset-0 {repo.id === ui.activeId ? '' : 'hidden'}" hidden={repo.id !== ui.activeId}>
      {#if why}
        <div class="flex h-full items-center justify-center px-4 text-center text-[12px] text-muted">{why}</div>
      {:else if seen[repo.id]}
        {@render children(repo)}
      {/if}
    </div>
  {/each}
  {#if !active}
    <div class="flex h-full items-center justify-center px-4 text-center text-[12px] text-muted">{t('dock.noRepo')}</div>
  {/if}
</div>
