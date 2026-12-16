<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  // File > Clone Git repository: a source tab (URL now; the GitHub tab plugs in as another entry
  // of `sources`) fills `url`; the common part (parent folder, folder name, submodules) and the
  // background clone are shared. Progress and the result arrive as op:progress / op:done events
  // with repoId "" (see App.StartClone).
  import { onMount, tick, untrack } from 'svelte'
  import { FolderOpen, LoaderCircle } from '@lucide/svelte'
  import { api, errText, onEvent, type GitHubRepo, type OpDone } from '../api'
  import GitHubPanel from './GitHubPanel.svelte'
  import { cloneUrlFor } from '../github-repos'
  import { addTab } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorCode, errorDetail, t, translateError } from '../i18n/index.svelte'
  import { cloneFolderName, isValidCloneSource, isValidFolderName, joinPath } from '../clone'
  import { lastProgress } from '../ops'

  let { onclose, initialSource = 'url' }: { onclose: () => void; initialSource?: string } = $props()

  const sources = [
    { id: 'url', labelKey: 'clone.tab.url' },
    { id: 'github', labelKey: 'clone.tab.github' },
  ]
  let source = $state(untrack(() => (sources.some((s) => s.id === initialSource) ? initialSource : 'url')))
  let ssh = $state(false)
  let picked = $state('') // fullName of the repo chosen in the GitHub tab
  let pickedRepo: GitHubRepo | null = null

  let url = $state('')
  let parent = $state('')
  let name = $state('')
  let nameTouched = $state(false)
  let recursive = $state(false)
  let busy = $state(false)
  let canceling = $state(false)
  let line = $state('')
  let error = $state('')
  let cancelBtn = $state<HTMLButtonElement>()

  // The folder name follows the URL until the user edits it.
  $effect(() => {
    if (!nameTouched) name = cloneFolderName(url)
  })

  const urlBad = $derived(url.trim() !== '' && !isValidCloneSource(url))
  const nameBad = $derived(name.trim() !== '' && !isValidFolderName(name))
  const target = $derived(parent.trim() && name.trim() && !nameBad ? joinPath(parent.trim(), name.trim()) : '')
  const canSubmit = $derived(!busy && url.trim() !== '' && !urlBad && target !== '')
  const progress = $derived(busy && line ? lastProgress(line) : null)

  function pick(r: GitHubRepo) {
    pickedRepo = r
    picked = r.fullName
    url = cloneUrlFor(r, ssh)
    nameTouched = false
  }

  function setProtocol(v: boolean) {
    ssh = v
    if (pickedRepo) url = cloneUrlFor(pickedRepo, v)
    api.setGitHubSSH(v).catch((e) => toast('error', t('gh.protocolSaveFailed'), errText(e)))
  }

  function tabKey(e: KeyboardEvent) {
    const i = sources.findIndex((s) => s.id === source)
    const next = e.key === 'ArrowRight' ? i + 1 : e.key === 'ArrowLeft' ? i - 1 : null
    if (next === null || busy) return
    e.preventDefault()
    source = sources[(next + sources.length) % sources.length].id
    void tick().then(() => document.getElementById(`sh-clone-tab-${source}`)?.focus())
  }

  onMount(() => {
    api.getSettings().then((s) => (ssh = !!s.githubSSH)).catch(() => {})
    const offs = [
      onEvent('op:progress', (p) => {
        if (busy && p.repoId === '') line = p.line
      }),
      onEvent('op:done', (p) => {
        if (busy && p.repoId === '' && p.kind === 'clone') finished(p)
      }),
    ]
    return () => offs.forEach((off) => off())
  })

  // The focused field/button gets disabled while cloning: keep focus inside the dialog (on Cancel)
  // so Escape still reaches it.
  $effect(() => {
    if (busy) void tick().then(() => cancelBtn?.focus())
  })

  const isCanceled = (msg: string) => msg === 'canceled' || errorCode(msg) === 'canceled'

  function finished(p: OpDone) {
    busy = false
    canceling = false
    line = ''
    if (!p.error && p.repo) {
      addTab(p.repo)
      toast('success', t('clone.done', { name: p.repo.name }))
      onclose()
    } else if (isCanceled(p.error)) {
      toast('info', t('clone.canceled'))
    } else {
      error = p.error
    }
  }

  async function browse() {
    try {
      const p = await api.pickFolder()
      if (p) parent = p
    } catch (e) {
      toast('error', t('toast.pickFolderFailed'), errText(e))
    }
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!canSubmit) return
    busy = true
    canceling = false
    error = ''
    line = ''
    try {
      const opId = await api.startClone(url.trim(), target, recursive)
      if (!opId && busy) {
        busy = false
        error = t('clone.busy')
      }
    } catch (err) {
      busy = false
      error = errText(err)
    }
  }

  async function cancelClone() {
    if (canceling) return
    canceling = true
    try {
      await api.cancelClone()
    } catch (e) {
      canceling = false
      toast('error', t('ops.cancelFailed'), errText(e))
    }
  }

  function dismiss() {
    if (busy) cancelClone()
    else onclose()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      dismiss()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div in:dialogT|global
    class="w-[560px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-clone-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-clone-title" class="text-[15px] font-semibold">{t('clone.title')}</h2>

    <div class="mt-3 flex gap-1 border-b border-line" role="tablist" aria-label={t('clone.tabs')}>
      {#each sources as s (s.id)}
        <button
          type="button"
          role="tab"
          id="sh-clone-tab-{s.id}"
          aria-selected={source === s.id}
          aria-controls="sh-clone-panel-{s.id}"
          tabindex={source === s.id ? 0 : -1}
          disabled={busy}
          class="-mb-px h-8 border-b-2 px-3 text-[13px] font-medium {source === s.id ? 'border-accent text-fg' : 'border-transparent text-muted hover:text-fg'}"
          onkeydown={tabKey}
          onclick={() => (source = s.id)}
        >{t(s.labelKey)}</button>
      {/each}
    </div>

    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      {#if source === 'github'}
        <GitHubPanel bind:ssh selected={picked} disabled={busy} onpick={pick} onprotocol={setProtocol} />
        {#if picked}
          <div class="truncate font-mono text-[12px] text-muted" title={url}>{url}</div>
        {/if}
      {:else if source === 'url'}
        <div role="tabpanel" id="sh-clone-panel-url" aria-labelledby="sh-clone-tab-url" class="flex flex-col gap-1">
          <label class="lbl" for="sh-clone-url">{t('clone.url')}</label>
          <input
            id="sh-clone-url"
            class="field font-mono"
            type="text"
            placeholder="https://github.com/user/repo.git"
            spellcheck="false"
            autocomplete="off"
            data-autofocus
            required
            aria-invalid={urlBad}
            aria-describedby="sh-clone-url-hint"
            disabled={busy}
            bind:value={url}
          />
          <span id="sh-clone-url-hint" class="text-[12px] {urlBad ? 'text-deleted' : 'text-muted'}">{urlBad ? t('clone.urlInvalid') : t('clone.urlHint')}</span>
        </div>
      {/if}

      <div class="flex flex-col gap-1">
        <label class="lbl" for="sh-clone-parent">{t('clone.parent')}</label>
        <div class="flex gap-2">
          <input id="sh-clone-parent" class="field min-w-0 flex-1" type="text" spellcheck="false" autocomplete="off" required disabled={busy} bind:value={parent} />
          <button type="button" class="btn-secondary flex shrink-0 items-center gap-1.5" aria-label={t('clone.browseAria')} disabled={busy} onclick={browse}>
            <FolderOpen size={14} aria-hidden="true" />{t('clone.browse')}
          </button>
        </div>
      </div>

      <div class="flex flex-col gap-1">
        <label class="lbl" for="sh-clone-name">{t('clone.name')}</label>
        <input
          id="sh-clone-name"
          class="field"
          type="text"
          spellcheck="false"
          autocomplete="off"
          required
          aria-invalid={nameBad}
          disabled={busy}
          bind:value={name}
          oninput={() => (nameTouched = true)}
        />
        {#if nameBad}
          <span class="text-[12px] text-deleted">{t('clone.nameInvalid')}</span>
        {:else if target}
          <span class="truncate text-[12px] text-muted" title={target}>{t('clone.target', { path: target })}</span>
        {/if}
      </div>

      <label class="flex items-center gap-2 text-[13px]">
        <input type="checkbox" disabled={busy} bind:checked={recursive} />{t('clone.recursive')}
      </label>

      {#if error}
        {@const detail = errorDetail(error)}
        <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
          <div class="font-medium text-fg">{t('clone.failed')}</div>
          <div class="mt-0.5 break-words text-muted">{translateError(error)}</div>
          {#if detail}
            <pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>
          {/if}
        </div>
      {/if}

      <div class="mt-2 flex items-center justify-end gap-2">
        {#if busy}
          <div class="mr-auto flex min-w-0 flex-1 items-center gap-2 text-[12px] text-muted" role="status">
            <LoaderCircle size={14} class="shrink-0 animate-spin text-accent" aria-hidden="true" />
            <span class="shrink-0 font-medium text-fg">{t('clone.running')}</span>
            <span class="min-w-0 flex-1 truncate" title={progress?.phase ?? ''}>{progress?.phase ?? t('clone.starting')}</span>
            {#if progress?.percent != null}
              <span class="w-8 shrink-0 text-right font-mono tabular-nums">{progress.percent}%</span>
            {/if}
          </div>
          <button type="button" class="btn-secondary" bind:this={cancelBtn} disabled={canceling} onclick={cancelClone}>
            {canceling ? t('ops.canceling') : t('common.cancel')}
          </button>
        {:else}
          <button type="button" class="btn-secondary" onclick={onclose}>{t('common.cancel')}</button>
        {/if}
        <button type="submit" class="btn-primary" disabled={!canSubmit}>{t('clone.submit')}</button>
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
  .field::placeholder {
    color: var(--text-muted);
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
