<script lang="ts">
  import { onMount } from 'svelte'
  import { CloudDownload, Download, FolderGit2, FolderOpen, Cloud, FolderPlus, GitFork, TriangleAlert } from '@lucide/svelte'
  import { command, host, shortcutText } from '../commands'
  import AppLogo from './AppLogo.svelte'
  import { api, type RecentRepo } from '../api'
  import { initRepoDialog, openFolderDialog, openPath, ui } from '../state.svelte'
  import { relativeTime } from '../format'
  import { t, translateError } from '../i18n/index.svelte'

  let recent = $state<RecentRepo[]>([])
  let loaded = $state(false)

  onMount(() => {
    api
      .recentRepos()
      .then((r) => (recent = r ?? []))
      .catch(() => (recent = []))
      .finally(() => (loaded = true))
  })
</script>

<div class="fade-in grid h-full place-items-center overflow-auto bg-surface-0 p-6">
  <div class="w-[860px] max-w-full -translate-y-[4vh]">
    {#if ui.git && !ui.git.ok}
      <div class="mb-4 flex items-start gap-3 rounded-lg border border-modified/40 bg-modified/10 p-3">
        <TriangleAlert size={18} class="mt-0.5 shrink-0 text-modified" />
        <div class="min-w-0 flex-1">
          <div class="font-semibold">{t('welcome.gitMissing.title')}</div>
          <div class="mt-0.5 text-[12px] leading-relaxed text-muted">{translateError(ui.git.error) || t('welcome.gitMissing.detail')}</div>
        </div>
        <button
          class="flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-line bg-surface-1 px-2.5 text-[12px] font-medium hover:bg-hover"
          onclick={() => api.openURL('https://git-scm.com/download/win')}
        >
          <Download size={14} />{t('welcome.downloadGit')}
        </button>
      </div>
    {/if}

    <div class="overflow-hidden rounded-[12px] border border-line bg-surface-1 shadow-card">
      <div class="flex items-center gap-3.5 px-6 pt-6 pb-5">
        <AppLogo size={44} />
        <div>
          <div class="text-[20px] leading-tight font-semibold tracking-tight">SourceHub</div>
          <div class="mt-1 text-[13px] text-muted">{t('welcome.tagline')}</div>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2 px-6 pb-6">
        <button
          class="flex h-8 items-center gap-2 rounded-md bg-primary px-3 font-medium text-on-primary hover:bg-primary-hover"
          onclick={openFolderDialog}
        >
          <FolderOpen size={16} />
          {t('welcome.openFolder')}
          <kbd class="ml-1 rounded bg-white/20 px-1 font-sans text-[12px] text-on-primary">{shortcutText(command('file.open').shortcut)}</kbd>
        </button>
        <button
          class="flex h-8 items-center gap-2 rounded-md border border-line bg-surface-1 px-3 font-medium hover:bg-hover"
          onclick={() => host.showClone()}
        >
          <GitFork size={16} class="text-muted" />
          {t('welcome.clone')}
        </button>
        <button
          class="flex h-8 items-center gap-2 rounded-md border border-line bg-surface-1 px-3 font-medium hover:bg-hover"
          onclick={() => host.showClone('github')}
        >
          <Cloud size={16} class="text-muted" />
          {t('welcome.cloneGithub')}
        </button>
        <button
          class="flex h-8 items-center gap-2 rounded-md border border-line bg-surface-1 px-3 font-medium hover:bg-hover"
          onclick={() => void initRepoDialog()}
        >
          <FolderPlus size={16} class="text-muted" />
          {t('welcome.init')}
        </button>
        <button
          class="flex h-8 items-center gap-2 rounded-md border border-line bg-surface-1 px-3 font-medium hover:bg-hover"
          onclick={() => host.showCheckout()}
        >
          <CloudDownload size={16} class="text-muted" />
          {t('welcome.checkoutSvn')}
        </button>
      </div>

      {#if loaded}<div class="border-t border-line px-3 pt-3 pb-3">
        <div class="section-header px-3 pb-1.5">{t('welcome.recent')}</div>
        {#if recent.length === 0}
          <div class="px-3 py-3 text-[12px] text-muted">{t('welcome.noRecent')}</div>
        {/if}
        <div class="max-h-[280px] overflow-y-auto">
          {#each recent as r (r.path)}
            <button
              class="group flex h-12 w-full items-center gap-3 rounded-lg px-3 text-left hover:bg-hover"
              title={r.path}
              onclick={() => openPath(r.path)}
            >
              <span class="grid size-8 shrink-0 place-items-center rounded-md border border-chip-line bg-chip text-muted group-hover:text-accent"><FolderGit2 size={16} /></span>
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium">{r.name}</div>
                <div class="truncate text-[12px] text-muted">{r.path}</div>
              </div>
              {#if r.openedAt}
                <div class="shrink-0 text-[12px] text-muted">{relativeTime(r.openedAt)}</div>
              {/if}
            </button>
          {/each}
        </div>
      </div>{/if}
    </div>
  </div>
</div>
