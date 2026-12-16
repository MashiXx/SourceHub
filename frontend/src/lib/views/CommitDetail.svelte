<script lang="ts">
  import { untrack } from 'svelte'
  import { Check, Copy } from '@lucide/svelte'
  import { api, errText, type Commit, type FileChange, type FileDiff, type RepoInfo } from '../api'
  import { fullDateTime } from '../format'
  import { toast } from '../toast.svelte'
  import { t, translateError } from '../i18n/index.svelte'
  import SplitPane from '../components/SplitPane.svelte'
  import FileList from '../components/FileList.svelte'
  import DiffView from '../components/DiffView.svelte'
  import DiffError from '../components/DiffError.svelte'
  import { withAuthRetry } from '../auth.svelte'

  let { repo, commit }: { repo: RepoInfo; commit: Commit | null } = $props()

  let files = $state<FileChange[]>([])
  let filesError = $state('')
  let selectedPath = $state<string | null>(null)
  let diff = $state<FileDiff | null>(null)
  let diffLoading = $state(false)
  /** Diff load failure of the selected file: shown inline with Retry (the selection stays). */
  let diffError = $state('')
  let diffRetry = $state(0)
  let copied = $state(false)
  let fileGen = 0
  let diffGen = 0
  let lastRetry = 0

  const hash = $derived(commit?.hash ?? '')
  const selectedFile = $derived(files.find((f) => f.path === selectedPath) ?? null)

  // Load the file list whenever the selected commit changes.
  $effect(() => {
    const h = hash
    const id = repo.id
    untrack(async () => {
      const g = ++fileGen
      files = []
      filesError = ''
      selectedPath = null
      diff = null
      if (!h) return
      try {
        const fs = (await withAuthRetry(id, () => api.commitFiles(id, h), { background: true })) ?? []
        if (g !== fileGen) return
        files = fs
        selectedPath = fs[0]?.path ?? null
      } catch (e) {
        if (g === fileGen) filesError = errText(e)
      }
    })
  })

  // Load the diff of the selected file.
  $effect(() => {
    const f = selectedFile
    const h = hash
    const id = repo.id
    const retry = diffRetry
    untrack(async () => {
      const g = ++diffGen
      if (!f || !h) {
        diff = null
        diffError = ''
        diffLoading = false
        return
      }
      if (retry === lastRetry) diffError = '' // a new file/commit: no stale error; Retry keeps it until done
      lastRetry = retry
      diffLoading = true
      try {
        const d = await withAuthRetry(id, () => api.fileDiff(id, { path: f.path, oldPath: f.oldPath, commit: h }), { background: true })
        if (g === diffGen) {
          diff = d
          diffError = ''
        }
      } catch (e) {
        if (g === diffGen) {
          diff = null
          diffError = errText(e)
        }
      } finally {
        if (g === diffGen) diffLoading = false
      }
    })
  })

  async function copyHash() {
    if (!commit) return
    try {
      await navigator.clipboard.writeText(commit.hash)
      copied = true
      setTimeout(() => (copied = false), 1200)
    } catch (e) {
      toast('error', t('history.copyFailed'), errText(e))
    }
  }

  const body = $derived(commit?.body?.trim() ?? '')
</script>

{#snippet filesPane()}
  <div class="flex h-full flex-col bg-surface-1">
    {#if filesError}
      <div class="p-3 text-[12px] text-deleted select-text">{translateError(filesError)}</div>
    {:else}
      <FileList {files} selected={selectedPath} onSelect={(f: FileChange) => (selectedPath = f.path)} />
    {/if}
  </div>
{/snippet}

{#snippet diffPane()}
  {#if diffError && selectedFile}
    <DiffError path={selectedFile.path} error={diffError} retrying={diffLoading} onretry={() => diffRetry++} />
  {:else}
    <DiffView {diff} loading={diffLoading} />
  {/if}
{/snippet}

{#if !commit}
  <div class="flex h-full items-center justify-center bg-surface-1 text-muted">{t('history.selectCommit')}</div>
{:else}
  <div class="flex h-full min-h-0 flex-col bg-surface-1">
    <div class="shrink-0 border-b border-line px-3 pt-2.5 pb-2">
      <div class="text-[14px] font-semibold leading-5 text-fg select-text">{commit.subject}</div>
      {#if body}
        <div class="mt-1 max-h-24 overflow-y-auto text-[12px] leading-[18px] whitespace-pre-wrap text-fg select-text">{body}</div>
      {/if}
      <div class="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-muted">
        <span class="select-text">
          <span class="text-fg">{commit.author}</span>
          {#if commit.email}<span>&lt;{commit.email}&gt;</span>{/if}
        </span>
        <span>{fullDateTime(commit.time)}</span>
        <span class="flex items-center gap-1">
          <span class="font-mono text-[12px] text-fg select-text">{commit.hash}</span>
          <button
            class="grid h-5 w-5 place-items-center rounded-[4px] text-muted hover:bg-hover hover:text-fg"
            title={t('history.copyHash')}
            onclick={copyHash}
          >
            {#if copied}<Check size={12} class="text-added" />{:else}<Copy size={12} />{/if}
          </button>
        </span>
        {#if commit.parents?.length}
          <span class="flex items-center gap-1">
            {commit.parents.length > 1 ? t('history.parentsMerge') : t('history.parent')}
            {#each commit.parents as p (p)}
              <span class="font-mono text-[12px] text-fg select-text" title={p}>{p.slice(0, 7)}</span>
            {/each}
          </span>
        {/if}
      </div>
    </div>
    <div class="min-h-0 flex-1">
      <SplitPane name="commit-detail" direction="h" initial={320} min={160} a={filesPane} b={diffPane} />
    </div>
  </div>
{/if}
