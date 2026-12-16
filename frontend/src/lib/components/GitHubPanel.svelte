<script lang="ts">
  // The Clone dialog's GitHub tab: search + virtual list of the account's repositories.
  import { onMount } from 'svelte'
  import { Lock, RefreshCw, Search, Star } from '@lucide/svelte'
  import VirtualList from './VirtualList.svelte'
  import GitHubConnectBox from './GitHubConnectBox.svelte'
  import { gh, loadRepos, loadStatus } from '../github.svelte'
  import { filterRepos } from '../github-repos'
  import { relativeTime } from '../format'
  import { t, translateError } from '../i18n/index.svelte'
  import type { GitHubRepo } from '../api'

  let {
    ssh = $bindable(false),
    selected = '',
    disabled = false,
    onpick,
    onprotocol,
  }: {
    ssh: boolean
    /** fullName of the picked repo. */
    selected: string
    disabled?: boolean
    onpick: (r: GitHubRepo) => void
    onprotocol: (ssh: boolean) => void
  } = $props()

  const ROW = 52
  let query = $state('')
  let active = $state(-1)
  const list = $derived(filterRepos(gh.repos, query))

  onMount(async () => {
    await loadStatus()
    if (gh.status.connected) void loadRepos()
  })

  $effect(() => {
    void query
    active = list.length ? 0 : -1
  })

  function key(e: KeyboardEvent) {
    if (!list.length) return
    if (e.key === 'ArrowDown') active = Math.min(list.length - 1, active + 1)
    else if (e.key === 'ArrowUp') active = Math.max(0, active - 1)
    else if (e.key === 'Home') active = 0
    else if (e.key === 'End') active = list.length - 1
    else if ((e.key === 'Enter' || e.key === ' ') && active >= 0) onpick(list[active])
    else return
    e.preventDefault()
  }
</script>

{#if !gh.statusLoaded}
  <div class="py-6 text-center text-[12px] text-muted" role="status">{t('common.loading')}</div>
{:else if !gh.status.connected}
  <div role="tabpanel" id="sh-clone-panel-github" aria-labelledby="sh-clone-tab-github" class="py-1">
    <GitHubConnectBox onconnected={() => void loadRepos()} />
  </div>
{:else}
  <div role="tabpanel" id="sh-clone-panel-github" aria-labelledby="sh-clone-tab-github" class="flex flex-col gap-2">
    <div class="flex items-center gap-2">
      <label class="relative min-w-0 flex-1">
        <span class="sr-only">{t('gh.search')}</span>
        <Search size={14} class="pointer-events-none absolute top-2 left-2.5 text-muted" aria-hidden="true" />
        <input
          type="search"
          class="field w-full" style="padding-left: 30px"
          placeholder={t('gh.searchPlaceholder')}
          spellcheck="false"
          autocomplete="off"
          data-autofocus
          {disabled}
          bind:value={query}
          onkeydown={(e) => e.key === 'Enter' && e.preventDefault()}
        />
      </label>
      <div class="flex shrink-0 overflow-hidden rounded-md border border-line" role="radiogroup" aria-label={t('gh.protocol')}>
        {#each [false, true] as isSsh (isSsh)}
          <button
            type="button"
            role="radio"
            aria-checked={ssh === isSsh}
            {disabled}
            class="h-[30px] px-2.5 text-[12px] font-medium {ssh === isSsh ? 'bg-accent/20 text-fg' : 'text-muted hover:bg-hover'}"
            onclick={() => onprotocol(isSsh)}
          >{isSsh ? 'SSH' : 'HTTPS'}</button>
        {/each}
      </div>
      <button type="button" class="grid size-[30px] shrink-0 place-items-center rounded-md border border-line hover:bg-hover disabled:opacity-50" aria-label={t('gh.refresh')} title={t('gh.refresh')} disabled={disabled || gh.loading} onclick={() => void loadRepos(true)}>
        <RefreshCw size={14} class={gh.loading ? 'animate-spin' : ''} aria-hidden="true" />
      </button>
    </div>

    <div class="flex items-center gap-2 text-[12px] text-muted">
      <span>{t('gh.connectedAs', { login: gh.status.account.login })}</span>
      {#if gh.reposLoaded}<span class="ml-auto">{t('gh.count', { shown: list.length, total: gh.repos.length })}</span>{/if}
    </div>

    {#if gh.error}
      <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">{translateError(gh.error)}</div>
    {/if}
    {#if gh.capped}
      <div class="rounded-md border border-modified/40 bg-modified/10 px-3 py-2 text-[12px]" role="status" data-gh-capped>{t('gh.capped', { n: gh.repos.length })}</div>
    {/if}

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div
      class="h-[230px] overflow-hidden rounded-md border border-line bg-surface-1 focus-visible:outline-2"
      role="listbox"
      tabindex="0"
      aria-label={t('gh.listLabel')}
      aria-activedescendant={active >= 0 ? `sh-gh-row-${active}` : undefined}
      onkeydown={key}
    >
      {#if gh.loading && !gh.reposLoaded}
        <div class="p-4 text-center text-[12px] text-muted" role="status">{t('common.loading')}</div>
      {:else if list.length === 0}
        <div class="p-4 text-center text-[12px] text-muted">{gh.reposLoaded ? t('gh.empty') : ''}</div>
      {:else}
        <VirtualList count={list.length} rowHeight={ROW} scrollToIndex={active}>
          {#snippet row(i)}
            {@const r = list[i]}
            <div
              id="sh-gh-row-{i}"
              role="option"
              tabindex="-1"
              aria-selected={selected === r.fullName}
              class="flex h-full cursor-pointer flex-col justify-center gap-0.5 px-3 {selected === r.fullName ? 'bg-accent/15' : i === active ? 'bg-hover' : 'hover:bg-hover'}"
              onclick={() => ((active = i), onpick(r))}
              onkeydown={() => {}}
            >
              <div class="flex items-center gap-1.5">
                <span class="truncate font-medium">{r.fullName}</span>
                {#if r.private}<Lock size={12} class="shrink-0 text-muted" aria-label={t('gh.private')} />{/if}
                {#if r.fork}<span class="chip">{t('gh.fork')}</span>{/if}
                {#if r.archived}<span class="chip">{t('gh.archived')}</span>{/if}
                <span class="ml-auto flex shrink-0 items-center gap-2.5 text-[12px] text-muted">
                  {#if r.language}<span>{r.language}</span>{/if}
                  <span class="flex items-center gap-0.5"><Star size={11} aria-hidden="true" />{r.stars}</span>
                  <span>{relativeTime(r.updatedAt)}</span>
                </span>
              </div>
              <div class="truncate text-[12px] text-muted">{r.description || t('gh.noDescription')}</div>
            </div>
          {/snippet}
        </VirtualList>
      {/if}
    </div>
  </div>
{/if}

<style>
  .field {
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: 13px;
  }
  .field:focus-visible {
    border-color: var(--focus-ring);
  }
  .chip {
    flex-shrink: 0;
    border: 1px solid var(--chip-line);
    background: var(--chip);
    border-radius: 4px;
    padding: 0 5px;
    font-size: 11px;
    color: var(--text-muted);
  }
</style>
