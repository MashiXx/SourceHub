<script lang="ts">
  // One SVN revision read from the repository itself (log entry + changed paths), for a repository path the
  // user was looking at in the browser or the revision graph. It works for revisions outside the working
  // copy's history (other branches); "Show in History" is only for revisions that are in that history.
  import { onDestroy, onMount, untrack } from 'svelte'
  import { LoaderCircle } from '@lucide/svelte'
  import { api, errText, type RepoInfo, type RevisionInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { fullDateTime } from '../format'
  import { withAuthRetry } from '../auth.svelte'
  import { jumpToCommit } from '../file-views.svelte'
  import type { RevInfoRequest } from '../rev-info.svelte'

  let { repo, request, onclose }: { repo: RepoInfo; request: RevInfoRequest; onclose: () => void } = $props()

  const rev = untrack(() => request.rev)
  const url = untrack(() => request.url)
  let info = $state<RevisionInfo | null>(null)
  let loading = $state(true)
  let error = $state('')

  const token = `revinfo-${untrack(() => repo.id)}-${Date.now()}`
  let done = false
  onMount(() => {
    void (async () => {
      try {
        info = await withAuthRetry(repo.id, () => api.svnRevisionInfo(repo.id, url, rev, token))
      } catch (e) {
        error = errText(e)
      } finally {
        loading = false
        done = true
      }
    })()
  })
  // Closing the dialog stops a slow read.
  onDestroy(() => {
    if (!done) void api.svnBrowseCancel(token).catch(() => {})
  })

  const ACTION: Record<string, string> = { A: 'text-added', M: 'text-modified', D: 'text-deleted', R: 'text-modified' }

  function showInHistory() {
    jumpToCommit(repo.id, rev)
    onclose()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="w-[640px] max-w-[94vw] max-h-[92vh] overflow-y-auto rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-revinfo-title"
    aria-busy={loading}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-revinfo-title" class="text-[15px] font-semibold">{t('revinfo.title', { rev })}</h2>
    <p class="mt-1 font-mono text-[12px] break-all text-muted">{t('revinfo.path', { path: info?.selection || url })}</p>

    <div class="mt-3 flex flex-col gap-3">
      {#if loading}
        <LoaderCircle size={14} class="animate-spin text-accent" aria-hidden="true" />
      {:else if info}
        <div data-revinfo-commit>
          <div class="text-[13px] font-semibold break-words select-text">{info.commit.subject}</div>
          <div class="mt-0.5 text-[12px] text-muted">{info.commit.author}{info.commit.time ? ' · ' + fullDateTime(info.commit.time) : ''}</div>
          {#if info.commit.body}<pre class="mt-2 max-h-32 overflow-auto font-mono text-[12px] whitespace-pre-wrap select-text">{info.commit.body}</pre>{/if}
        </div>
        <div>
          <span class="text-[12px] font-medium">{t('revinfo.paths')}</span>
          {#if info.paths.length === 0}
            <p class="mt-1 text-[12px] text-muted">{t('revinfo.none')}</p>
          {:else}
            <ul class="mt-1 max-h-64 overflow-auto rounded-md border border-line bg-surface-1 py-1" data-revinfo-paths>
              {#each info.paths as p (p.path + p.action)}
                <li class="flex gap-2 px-2.5 py-0.5 font-mono text-[12px] {p.inSelection ? '' : 'opacity-60'}" data-in-selection={p.inSelection}>
                  <span class="w-3 shrink-0 font-semibold {ACTION[p.action] ?? ''}">{p.action}</span>
                  <span class="min-w-0 break-all select-text">
                    {p.path}
                    {#if p.copyFromPath}<span class="text-muted"> ({t('revinfo.copiedFrom', { path: p.copyFromPath, rev: p.copyFromRev })})</span>{/if}
                    {#if !p.inSelection}<span class="text-muted"> — {t('revinfo.outside')}</span>{/if}
                  </span>
                </li>
              {/each}
            </ul>
            {#if info.morePaths}<p class="mt-1 text-[12px] text-muted" data-revinfo-more>{t('revinfo.more', { n: info.morePaths })}</p>{/if}
          {/if}
        </div>
      {/if}
      {#if error}
        {@const detail = errorDetail(error)}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
          <div class="break-words text-fg">{translateError(error)}</div>
          {#if detail}<pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>{/if}
        </div>
      {/if}
    </div>

    <div class="mt-4 flex items-center justify-end gap-2">
      <button type="button" class="btn-secondary" disabled={!info} onclick={showInHistory} title={t('revinfo.showInHistoryTip')}>{t('revinfo.showInHistory')}</button>
      <button type="button" class="btn-secondary" onclick={onclose}>{t('common.close')}</button>
    </div>
  </div>
</div>

<style>
  .btn-secondary {
    height: 28px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-2);
    font-weight: 500;
  }
  .btn-secondary:hover:not(:disabled) {
    background: var(--hover);
  }
  .btn-secondary:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
