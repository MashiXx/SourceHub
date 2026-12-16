<script lang="ts">
  // SVN dialogs of phase 3: branch / tag copy, switch, merge (with a dry-run preview), lock and
  // "add to changelist". Client checks are an instant pre-check (svn-ops-logic.ts); the backend
  // validates again and its refusal (e.g. the destination already exists) is shown inside the dialog.
  import { onMount, untrack } from 'svelte'
  import { LoaderCircle } from '@lucide/svelte'
  import { api, errText, type Branch, type MergeEntry, type RepoInfo, type SVNLayout } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, tn, translateError } from '../i18n/index.svelte'
  import { revisionProblem } from '../file-ops-logic'
  import { runMutation, startOp, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { branchUrl, loadLayout, lockFiles, startSwitchTo, svnLayouts, type SvnDialogRequest } from '../svn-ops.svelte'
  import {
    changelistNames,
    copySource,
    mergeRevProblem,
    mergeRevsArg,
    refNameProblem,
    refUrl,
    urlProblem,
    type MergeMode,
  } from '../svn-ops-logic'

  let { repo, request, onclose }: { repo: RepoInfo; request: SvnDialogRequest; onclose: () => void } = $props()

  // Re-created for every request ({#key} in App.svelte): initial values are read once.
  const mode = untrack(() => request.mode)
  const paths = untrack(() => request.paths ?? [])
  const isCopy = mode === 'branch' || mode === 'tag'

  let busy = $state(false)
  let error = $state('')
  const layout = $derived<SVNLayout | null>(svnLayouts[repo.id] ?? null)
  let layoutLoading = $state(true)
  let known = $state<Branch[]>([])

  // branch / tag
  let name = $state('')
  let fullUrl = $state('')
  let rev = $state(untrack(() => ''))
  let message = $state('')
  let messageTouched = $state(false)
  let switchAfter = $state(untrack(() => mode === 'branch'))
  // switch / merge
  let url = $state(untrack(() => request.target ?? ''))
  let revText = $state('')
  let mergeMode = $state<MergeMode>('auto')
  let preview = $state<MergeEntry[] | null>(null)
  let previewing = $state(false)
  // lock / changelist
  let lockMessage = $state('')
  let listName = $state('')

  onMount(() => {
    void (async () => {
      if (mode !== 'lock' && mode !== 'changelist') {
        const l = await loadLayout(repo.id)
        if (isCopy) rev = request.source ? (request.rev ?? '') : l ? String(l.revision) : ''
        try {
          known = (await api.branches(repo.id)) ?? []
        } catch {
          known = []
        }
      }
      layoutLoading = false
    })()
  })

  const standard = $derived(!!layout?.standard)
  const kindWord = $derived(t(mode === 'tag' ? 'svn.word.tag' : 'svn.word.branch'))
  const base = $derived(layout ? (mode === 'tag' ? layout.tagsUrl : layout.branchesUrl) : '')
  const destUrl = $derived(isCopy ? (standard ? (name.trim() ? refUrl(base, name) : '') : fullUrl.trim()) : '')
  const defaultMessage = $derived(name.trim() || fullUrl.trim() ? t(mode === 'tag' ? 'svn.copy.defaultTagMsg' : 'svn.copy.defaultBranchMsg', { name: name.trim() || fullUrl.trim() }) : '')
  $effect(() => {
    if (isCopy && !messageTouched) message = defaultMessage
  })
  const urlOptions = $derived(
    layout?.standard
      ? known.map((b) => ({ url: branchUrl(layout, b), label: b.tag ? `tags/${b.name}` : b.name })).filter((o) => o.url)
      : [],
  )
  const existingLists = $derived(changelistNames([ui.status[repo.id]?.unstaged ?? [], ui.status[repo.id]?.staged ?? []]))

  const nameProblem = $derived(isCopy && standard ? refNameProblem(name) : null)
  const urlProb = $derived(isCopy ? (standard ? null : urlProblem(fullUrl)) : mode === 'switch' || mode === 'merge' ? urlProblem(url) : null)
  const revProb = $derived(isCopy ? (rev.trim() ? revisionProblem(rev) : null) : mode === 'switch' ? (revText.trim() ? revisionProblem(revText) : null) : null)
  const mergeProb = $derived(mode === 'merge' ? mergeRevProblem(mergeMode, revText) : null)
  const messageProb = $derived(isCopy && !message.trim())
  const listProb = $derived(mode === 'changelist' && (!listName.trim() || listName.trim().startsWith('-') || /[\r\n]/.test(listName)))
  const canSubmit = $derived(
    !busy &&
      !layoutLoading &&
      (isCopy
        ? !nameProblem && !urlProb && !!destUrl && !revProb && !messageProb && !(standard === false && !fullUrl.trim())
        : mode === 'switch'
          ? !urlProb && !revProb
          : mode === 'merge'
            ? !urlProb && !mergeProb
            : mode === 'changelist'
              ? !listProb
              : true),
  )
  const canPreview = $derived(mode === 'merge' && !busy && !previewing && !urlProb && !mergeProb)

  const title = $derived(
    isCopy ? t('svn.dialog.copy', { kind: kindWord }) : t(`svn.dialog.${mode}`),
  )
  const submitLabel = $derived(isCopy ? t('svn.submit.copy', { kind: kindWord }) : t(`svn.submit.${mode}`))

  // Changing a merge input invalidates the preview.
  $effect(() => {
    void url
    void mergeMode
    void revText
    preview = null
  })

  function mergeArgs() {
    return { src: url.trim(), mode: mergeMode === 'auto' ? ('auto' as const) : ('range' as const), revs: mergeMode === 'auto' ? '' : mergeRevsArg(mergeMode, revText) }
  }

  async function doPreview() {
    if (!canPreview) return
    previewing = true
    error = ''
    try {
      const a = mergeArgs()
      preview = (await api.svnMergePreview(repo.id, a.src, a.mode, a.revs)) ?? []
    } catch (err) {
      error = errText(err)
      preview = null
    } finally {
      previewing = false
    }
  }

  const summary = $derived.by(() => {
    if (!preview) return ''
    const c = { U: 0, A: 0, D: 0, C: 0, other: 0 } as Record<string, number>
    for (const e of preview) c[e.action in c ? e.action : 'other']++
    return t('svn.merge.summary', { n: preview.length, u: c.U, a: c.A, d: c.D, c: c.C })
  })

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!canSubmit) return
    busy = true
    error = ''
    try {
      if (isCopy) {
        const src = copySource(request.source ?? layout?.url ?? '', rev)
        const dst = destUrl
        const ran = await runMutation(repo.id, 'refs', () => api.svnBranchTag(repo.id, src, dst, message.trim()))
        if (!ran) return
        toast('success', t('svn.copy.done', { kind: kindWord, name: standard ? name.trim() : dst }))
        onclose()
        if (switchAfter) void startSwitchTo(repo, dst)
        return
      }
      if (mode === 'switch') {
        const started = await startOp(repo.id, 'switch', { url: url.trim(), rev: revText.trim().replace(/^r/i, '') })
        if (started) onclose()
        return
      }
      if (mode === 'merge') {
        const a = mergeArgs()
        const started = await startOp(repo.id, 'merge', a)
        if (started) onclose()
        return
      }
      if (mode === 'lock') {
        if (await lockFiles(repo, paths, lockMessage, false)) onclose()
        return
      }
      if (mode === 'changelist') {
        const n = listName.trim()
        const ran = await runMutation(repo.id, 'fileops', () => api.changelistAdd(repo.id, n, paths))
        if (!ran) return
        toast('success', tn('svn.changelist.added', paths.length, { name: n }))
        onclose()
      }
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

  const id = 'sh-svn'
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div
    in:dialogT|global
    class="w-[520px] max-w-[94vw] max-h-[92vh] overflow-y-auto rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="{id}-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="{id}-title" class="text-[15px] font-semibold">{title}</h2>

    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      {#if isCopy}
        <p class="text-[12px] text-muted">
          {t('svn.copy.source')}:
          <span class="font-mono break-all text-fg" data-testid="svn-copy-source">{layout || request.source ? copySource(request.source ?? layout?.url ?? '', rev) : '…'}</span>
        </p>
        {#if layoutLoading}
          <LoaderCircle size={14} class="animate-spin text-accent" aria-hidden="true" />
        {:else if standard}
          <label class="flex flex-col gap-1">
            <span class="lbl">{t('svn.copy.name', { kind: kindWord })}</span>
            <span class="flex items-center gap-1.5">
              <span class="font-mono text-[12px] text-muted shrink-0">{mode === 'tag' ? 'tags/' : 'branches/'}</span>
              <input
                class="field flex-1 font-mono"
                type="text"
                spellcheck="false"
                name="ref-name"
                data-autofocus
                aria-invalid={name !== '' && !!nameProblem}
                aria-describedby={name !== '' && nameProblem ? `${id}-problem` : undefined}
                disabled={busy}
                bind:value={name}
              />
            </span>
            {#if name !== '' && nameProblem}
              <span id="{id}-problem" class="text-[12px] text-deleted" role="alert">{t(`svn.problem.name.${nameProblem}`)}</span>
            {/if}
          </label>
        {:else}
          <p class="text-[12px] text-muted" data-testid="svn-nonstandard">{t('svn.copy.nonStandard')}</p>
          <label class="flex flex-col gap-1">
            <span class="lbl">{t('svn.copy.destUrl')}</span>
            <input
              class="field font-mono"
              type="text"
              spellcheck="false"
              name="dest-url"
              data-autofocus
              aria-invalid={fullUrl !== '' && !!urlProb}
              disabled={busy}
              bind:value={fullUrl}
            />
            {#if fullUrl !== '' && urlProb}<span class="text-[12px] text-deleted" role="alert">{t(`svn.problem.url.${urlProb}`)}</span>{/if}
          </label>
        {/if}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('svn.copy.revision')}</span>
          <input class="field font-mono" type="text" inputmode="numeric" spellcheck="false" name="copy-rev" placeholder="HEAD" disabled={busy} aria-invalid={!!revProb} bind:value={rev} />
          {#if revProb}<span class="text-[12px] text-deleted" role="alert">{t(`fileops.problem.rev.${revProb}`)}</span>{/if}
          <span class="text-[12px] text-muted">{t('svn.copy.revisionHint')}</span>
        </label>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('svn.copy.message')}</span>
          <textarea class="field !h-16 py-1.5" name="copy-message" disabled={busy} bind:value={message} oninput={() => (messageTouched = true)}></textarea>
        </label>
        <label class="flex items-center gap-2 text-[13px]">
          <input type="checkbox" bind:checked={switchAfter} disabled={busy} />{t('svn.copy.switchAfter')}
        </label>
      {:else if mode === 'switch' || mode === 'merge'}
        {#if mode === 'switch'}
          <p class="text-[12px] text-muted">{t('svn.switch.current', { url: layout?.url ?? '…' })}</p>
        {/if}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t(mode === 'switch' ? 'svn.switch.url' : 'svn.merge.source')}</span>
          <input
            class="field font-mono"
            type="text"
            spellcheck="false"
            name="svn-url"
            list="{id}-urls"
            data-autofocus
            aria-invalid={url !== '' && !!urlProb}
            disabled={busy}
            bind:value={url}
          />
          <datalist id="{id}-urls">
            {#each urlOptions as o (o.url)}<option value={o.url}>{o.label}</option>{/each}
          </datalist>
          {#if url !== '' && urlProb}<span class="text-[12px] text-deleted" role="alert">{t(`svn.problem.url.${urlProb}`)}</span>{/if}
          {#if !layoutLoading && !standard}<span class="text-[12px] text-muted">{t('svn.copy.nonStandard')}</span>{/if}
        </label>
        {#if mode === 'switch'}
          <label class="flex flex-col gap-1">
            <span class="lbl">{t('svn.switch.revision')}</span>
            <input class="field font-mono" type="text" inputmode="numeric" spellcheck="false" name="switch-rev" placeholder="HEAD" disabled={busy} aria-invalid={!!revProb} bind:value={revText} />
            {#if revProb}<span class="text-[12px] text-deleted" role="alert">{t(`fileops.problem.rev.${revProb}`)}</span>{/if}
            <span class="text-[12px] text-muted">{t('svn.switch.hint')}</span>
          </label>
        {:else}
          <fieldset class="flex flex-col gap-1.5 border-0 p-0" disabled={busy}>
            <legend class="lbl mb-1">{t('svn.merge.what')}</legend>
            {#each [['auto', 'svn.merge.auto'], ['range', 'svn.merge.range'], ['changes', 'svn.merge.changes']] as [m, lblKey] (m)}
              <label class="flex items-center gap-2 text-[13px]">
                <input type="radio" name="merge-mode" checked={mergeMode === m} onchange={() => (mergeMode = m as MergeMode)} />{t(lblKey)}
              </label>
            {/each}
          </fieldset>
          {#if mergeMode !== 'auto'}
            <label class="flex flex-col gap-1">
              <span class="lbl">{t(mergeMode === 'range' ? 'svn.merge.rangeField' : 'svn.merge.changesField')}</span>
              <input
                class="field font-mono"
                type="text"
                spellcheck="false"
                name="merge-revs"
                placeholder={mergeMode === 'range' ? '100:120' : '105,107'}
                aria-invalid={revText !== '' && !!mergeProb}
                disabled={busy}
                bind:value={revText}
              />
              {#if revText !== '' && mergeProb}<span class="text-[12px] text-deleted" role="alert">{t(`svn.problem.revs.${mergeProb}`)}</span>{/if}
              <span class="text-[12px] text-muted">{t(mergeMode === 'range' ? 'svn.merge.rangeHint' : 'svn.merge.changesHint')}</span>
            </label>
          {/if}
          <p class="text-[12px] text-muted">{t('svn.merge.hint')}</p>
          <div class="flex items-center gap-2">
            <button type="button" class="btn-secondary" disabled={!canPreview} onclick={doPreview}>{t('svn.merge.preview')}</button>
            {#if previewing}<LoaderCircle size={14} class="animate-spin text-accent" aria-hidden="true" />{/if}
          </div>
          {#if preview}
            <div class="rounded-md border border-line bg-surface-1" data-testid="merge-preview">
              <div class="border-b border-line px-3 py-1.5 text-[12px] font-medium">{summary}</div>
              {#if preview.length === 0}
                <div class="px-3 py-2 text-[12px] text-muted">{t('svn.merge.nothing')}</div>
              {:else}
                <ul class="max-h-40 overflow-auto px-3 py-1.5 font-mono text-[12px]" aria-label={t('svn.merge.previewList')}>
                  {#each preview as e, i (i + e.path)}
                    <li class="flex gap-2"><span class="w-4 shrink-0 font-semibold {e.action === 'C' ? 'text-deleted' : ''}" data-action={e.action}>{e.action}{e.props}</span><span class="truncate" title={e.path}>{e.path}</span></li>
                  {/each}
                </ul>
              {/if}
            </div>
          {/if}
        {/if}
      {:else if mode === 'lock'}
        <ul class="max-h-28 overflow-auto rounded-md border border-line bg-surface-1 px-3 py-1.5 font-mono text-[12px]" aria-label={t('svn.lock.files')}>
          {#each paths as p (p)}<li class="truncate" title={p}>{p}</li>{/each}
        </ul>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('svn.lock.message')}</span>
          <textarea class="field !h-16 py-1.5" name="lock-message" data-autofocus disabled={busy} bind:value={lockMessage}></textarea>
          <span class="text-[12px] text-muted">{t('svn.lock.hint')}</span>
        </label>
      {:else if mode === 'changelist'}
        <ul class="max-h-28 overflow-auto rounded-md border border-line bg-surface-1 px-3 py-1.5 font-mono text-[12px]" aria-label={t('svn.lock.files')}>
          {#each paths as p (p)}<li class="truncate" title={p}>{p}</li>{/each}
        </ul>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('svn.changelist.name')}</span>
          <input class="field" type="text" name="changelist-name" list="{id}-lists" data-autofocus disabled={busy} aria-invalid={listName !== '' && listProb} bind:value={listName} />
          <datalist id="{id}-lists">{#each existingLists as n (n)}<option value={n}></option>{/each}</datalist>
          <span class="text-[12px] text-muted">{t('svn.changelist.hint')}</span>
        </label>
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
        <button type="submit" class="btn-primary" disabled={!canSubmit}>{submitLabel}</button>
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
  .field[aria-invalid='true'] {
    border-color: var(--deleted);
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
