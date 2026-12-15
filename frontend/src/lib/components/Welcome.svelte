<script lang="ts">
  import { onMount } from 'svelte'
  import { Download, FolderGit2, FolderOpen, GitBranch, TriangleAlert } from '@lucide/svelte'
  import { api, type RecentRepo } from '../api'
  import { openFolderDialog, openPath, ui } from '../state.svelte'
  import { relativeTime } from '../format'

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

<div class="grid h-full place-items-center overflow-auto bg-surface-0 p-6">
  <div class="w-[520px] max-w-full">
    {#if ui.git && !ui.git.ok}
      <div class="mb-4 flex items-start gap-3 rounded-lg border border-modified/40 bg-modified/10 p-3">
        <TriangleAlert size={18} class="mt-0.5 shrink-0 text-modified" />
        <div class="min-w-0 flex-1">
          <div class="font-semibold">Chưa dùng được Git</div>
          <div class="mt-0.5 text-[12px] leading-relaxed text-muted">{ui.git.error || 'Không tìm thấy Git (cần phiên bản ≥ 2.30).'}</div>
        </div>
        <button
          class="flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-line bg-surface-1 px-2.5 text-[12px] font-medium hover:bg-surface-2"
          onclick={() => api.openURL('https://git-scm.com/download/win')}
        >
          <Download size={14} />Tải Git
        </button>
      </div>
    {/if}

    <div class="rounded-lg border border-line bg-surface-1 shadow-[0_1px_2px_rgb(0_0_0/0.06)]">
      <div class="flex items-center gap-3 px-6 pt-6 pb-5">
        <div class="grid size-11 place-items-center rounded-lg bg-accent text-white">
          <GitBranch size={22} />
        </div>
        <div>
          <div class="text-[20px] leading-tight font-semibold tracking-tight">SourceHub</div>
          <div class="mt-0.5 text-[12px] text-muted">Quản lý mã nguồn Git — nhanh, gọn, trên máy của bạn</div>
        </div>
      </div>

      <div class="px-6 pb-5">
        <button
          class="flex h-8 items-center gap-2 rounded-md bg-accent px-3 font-medium text-white hover:brightness-110 active:brightness-95"
          onclick={openFolderDialog}
        >
          <FolderOpen size={16} />
          Mở thư mục…
          <kbd class="ml-1 rounded bg-white/20 px-1 font-sans text-[11px]">Ctrl+O</kbd>
        </button>
      </div>

      {#if loaded}<div class="border-t border-line px-3 pt-3 pb-2">
        <div class="section-header px-3 pb-1">Gần đây</div>
        {#if recent.length === 0}
          <div class="px-3 py-3 text-[12px] text-muted">Chưa có repo nào. Mở một thư mục để bắt đầu.</div>
        {/if}
        <div class="max-h-[280px] overflow-y-auto">
          {#each recent as r (r.path)}
            <button
              class="group flex h-11 w-full items-center gap-3 rounded-md px-3 text-left hover:bg-surface-2"
              title={r.path}
              onclick={() => openPath(r.path)}
            >
              <FolderGit2 size={16} class="shrink-0 text-muted group-hover:text-accent" />
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium">{r.name}</div>
                <div class="truncate text-[12px] text-muted">{r.path}</div>
              </div>
              {#if r.openedAt}
                <div class="shrink-0 text-[11px] text-muted">{relativeTime(r.openedAt)}</div>
              {/if}
            </button>
          {/each}
        </div>
      </div>{/if}
    </div>
  </div>
</div>
