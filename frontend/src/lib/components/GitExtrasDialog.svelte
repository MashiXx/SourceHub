<script lang="ts">
  // Small forms of the Git extras: add/edit/rename a remote, add a worktree, track a path with LFS.
  import { LoaderCircle } from '@lucide/svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { runMutation } from '../state.svelte'
  import { addWorktree, remoteByName, saveLfsTrack, saveRemoteAdd, saveRemoteRename, saveRemoteUrl, type ExtrasDialogRequest } from '../git-extras.svelte'
  import { toast } from '../toast.svelte'

  let { repo, request, onclose }: { repo: RepoInfo; request: ExtrasDialogRequest; onclose: () => void } = $props()

  // The dialog is mounted per request ({#key}), so reading the props once is intended.
  /* svelte-ignore state_referenced_locally */
  const mode = request.mode
  /* svelte-ignore state_referenced_locally */
  const remote = request.target ? remoteByName(repo.id, request.target) : undefined

  /* svelte-ignore state_referenced_locally */
  let name = $state(mode === 'remoteRename' ? (request.target ?? '') : '')
  /* svelte-ignore state_referenced_locally */
  let url = $state(mode === 'remoteEdit' ? (remote?.fetchUrl ?? '') : '')
  /* svelte-ignore state_referenced_locally */
  let pushUrl = $state(mode === 'remoteEdit' ? (remote?.pushUrl ?? remote?.fetchUrl ?? '') : '')
  let path = $state('')
  let branch = $state('')
  let newBranch = $state(true)
  let pattern = $state('')
  let busy = $state(false)
  let error = $state('')

  const title = $derived(
    mode === 'remoteAdd' ? t('gx.remote.addTitle')
    : mode === 'remoteEdit' ? t('gx.remote.editTitle', { name: request.target ?? '' })
    : mode === 'remoteRename' ? t('gx.remote.renameTitle', { name: request.target ?? '' })
    : mode === 'worktreeAdd' ? t('gx.wt.addTitle')
    : t('gx.lfs.trackTitle'),
  )
  const submitLabel = $derived(mode === 'remoteAdd' ? t('gx.remote.addSubmit') : mode === 'worktreeAdd' ? t('gx.wt.addSubmit') : mode === 'lfsTrack' ? t('gx.lfs.trackSubmit') : t('gx.save'))
  const valid = $derived(
    mode === 'remoteAdd' ? !!name.trim() && !!url.trim()
    : mode === 'remoteEdit' ? !!url.trim() && !!pushUrl.trim()
    : mode === 'remoteRename' ? !!name.trim() && name.trim() !== request.target
    : mode === 'worktreeAdd' ? !!path.trim() && !!branch.trim()
    : !!pattern.trim(),
  )

  async function browse() {
    try {
      const p = await api.pickFolder()
      if (p) path = p
    } catch (e) {
      error = errText(e)
    }
  }

  async function perform() {
    const n = name.trim()
    switch (mode) {
      case 'remoteAdd':
        await saveRemoteAdd(repo, n, url.trim())
        toast('success', t('gx.remote.added', { name: n }))
        break
      case 'remoteRename':
        await saveRemoteRename(repo, request.target ?? '', n)
        toast('success', t('gx.remote.renamed', { name: n }))
        break
      case 'remoteEdit': {
        // Only the URLs that changed are written (an unchanged, credential-free display value must not
        // overwrite a stored URL that carries credentials).
        const name0 = request.target ?? ''
        if (url.trim() !== (remote?.fetchUrl ?? '')) await saveRemoteUrl(repo, name0, url.trim(), false)
        if (pushUrl.trim() !== (remote?.pushUrl ?? remote?.fetchUrl ?? '')) await saveRemoteUrl(repo, name0, pushUrl.trim(), true)
        toast('success', t('gx.remote.updated', { name: name0 }))
        break
      }
      case 'worktreeAdd':
        await addWorktree(repo, path.trim(), branch.trim(), newBranch)
        toast('success', t('gx.wt.added', { path: path.trim() }))
        break
      case 'lfsTrack':
        await saveLfsTrack(repo, pattern.trim())
        toast('success', t('gx.lfs.tracked', { pattern: pattern.trim() }))
        break
    }
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (busy || !valid) return
    busy = true
    error = ''
    try {
      const ran = await runMutation(repo.id, mode === 'lfsTrack' ? 'fileops' : 'refs', perform)
      if (!ran) return
      onclose()
    } catch (err) {
      error = errText(err)
    } finally {
      busy = false
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape' && !busy) {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="w-[480px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-extras-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-extras-title" class="text-[15px] font-semibold">{title}</h2>
    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      {#if mode === 'remoteAdd' || mode === 'remoteRename'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.remote.name')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" data-autofocus name="remote-name" disabled={busy} bind:value={name} />
        </label>
      {/if}
      {#if mode === 'remoteAdd'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.remote.url')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" name="remote-url" placeholder="https://host/owner/repo.git" disabled={busy} bind:value={url} />
        </label>
      {/if}
      {#if mode === 'remoteEdit'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.remote.fetchUrl')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" data-autofocus name="remote-fetch-url" disabled={busy} bind:value={url} />
        </label>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.remote.pushUrl')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" name="remote-push-url" disabled={busy} bind:value={pushUrl} />
        </label>
        <p class="text-[12px] text-muted">{t('gx.remote.credentialsHidden')}</p>
      {/if}
      {#if mode === 'worktreeAdd'}
        <div class="flex flex-col gap-1">
          <label class="lbl" for="sh-wt-path">{t('gx.wt.path')}</label>
          <div class="flex gap-2">
            <input id="sh-wt-path" class="field min-w-0 flex-1" type="text" spellcheck="false" autocomplete="off" data-autofocus name="worktree-path" disabled={busy} bind:value={path} />
            <button type="button" class="btn-secondary" disabled={busy} onclick={browse}>{t('gx.wt.browse')}</button>
          </div>
        </div>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.wt.branch')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" name="worktree-branch" disabled={busy} bind:value={branch} />
        </label>
        <label class="flex items-center gap-2 text-[13px]">
          <input type="checkbox" disabled={busy} bind:checked={newBranch} />{t('gx.wt.newBranch')}
        </label>
      {/if}
      {#if mode === 'lfsTrack'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('gx.lfs.pattern')}</span>
          <input class="field" type="text" spellcheck="false" autocomplete="off" data-autofocus name="lfs-pattern" placeholder="*.psd" disabled={busy} bind:value={pattern} />
        </label>
        <p class="text-[12px] text-muted">{t('gx.lfs.trackHint')}</p>
      {/if}

      {#if error}
        {@const detail = errorDetail(error)}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
          <div class="break-words text-fg">{translateError(error)}</div>
          {#if detail}<pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>{/if}
        </div>
      {/if}

      <div class="mt-2 flex items-center justify-end gap-2">
        {#if busy}<LoaderCircle size={14} class="mr-auto animate-spin text-accent" aria-hidden="true" />{/if}
        <button type="button" class="btn-secondary" disabled={busy} onclick={onclose}>{t('common.cancel')}</button>
        <button type="submit" class="btn-primary" disabled={busy || !valid}>{submitLabel}</button>
      </div>
    </form>
  </div>
</div>

<style>
  .lbl {
    font-size: 12px;
    font-weight: 500;
    color: var(--text);
  }
  .field {
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface-1);
    color: var(--text);
    font-size: 13px;
  }
  .field:hover:not(:disabled) {
    border-color: var(--text-muted);
  }
  .field:focus-visible {
    border-color: var(--focus-ring);
  }
  .field:disabled {
    opacity: 0.6;
  }
  .btn-secondary {
    height: 32px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-2);
    font-weight: 500;
  }
  .btn-secondary:hover:not(:disabled) {
    background: var(--hover);
  }
  .btn-primary {
    height: 32px;
    padding: 0 16px;
    border-radius: 6px;
    background: var(--button-primary);
    color: var(--button-primary-text);
    font-weight: 500;
  }
  .btn-primary:hover:not(:disabled) {
    background: var(--button-primary-hover);
  }
  .btn-primary:disabled {
    cursor: not-allowed;
    background: var(--surface-3);
    color: var(--text-muted);
  }
  .btn-secondary:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
