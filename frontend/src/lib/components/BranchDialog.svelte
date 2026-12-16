<script lang="ts">
  // One small form for the ref dialogs: new branch (name + start point + checkout), new tag
  // (name + target + optional message), rename branch, set upstream. Validation is a quick
  // client-side pre-check (ref-names.ts); the backend validates again.
  import { untrack } from 'svelte'
  import { LoaderCircle } from '@lucide/svelte'
  import { api, errText } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { refNameProblem } from '../ref-names'
  import { runMutation } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import type { RefDialogRequest } from '../ref-actions.svelte'

  let { request, onclose }: { request: RefDialogRequest; onclose: () => void } = $props()

  // The dialog is re-created for every request ({#key} in App.svelte), so the initial values are read once.
  const mode = untrack(() => request.mode)
  const target = untrack(() => request.target)
  let name = $state(mode === 'rename' ? target : '')
  let start = $state(mode === 'rename' || mode === 'upstream' ? '' : target)
  let message = $state('')
  let checkout = $state(true)
  let busy = $state(false)
  let error = $state('')

  // `upstream` mode edits the upstream; the others edit a ref name.
  const isUpstream = mode === 'upstream'
  const problem = $derived(isUpstream ? null : refNameProblem(name))
  const canSubmit = $derived(!busy && (isUpstream ? true : problem === null))
  const showProblem = $derived(problem !== null && name !== '')
  const title = $derived(t(`refs.dialog.${mode}`))

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!canSubmit) return
    busy = true
    error = ''
    const id = request.repoId
    try {
      const ran = await runMutation(id, 'refs', async () => {
        const n = name.trim()
        const s = start.trim()
        if (mode === 'branch') await api.createBranch(id, n, s, checkout)
        else if (mode === 'tag') await api.createTag(id, n, s, message.trim())
        else if (mode === 'rename') await api.renameBranch(id, request.target, n)
        else await api.setUpstream(id, request.target, name.trim())
      })
      if (!ran) return
      toast('success', t(`refs.done.${mode}`, { name: name.trim() || request.target }))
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
    class="w-[460px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-ref-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-ref-title" class="text-[15px] font-semibold">{title}</h2>
    {#if mode === 'rename' || mode === 'upstream'}
      <p class="mt-1 text-[12px] text-muted">{t('refs.dialog.forBranch', { name: request.target })}</p>
    {/if}

    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      <label class="flex flex-col gap-1">
        <span class="lbl">{isUpstream ? t('refs.field.upstream') : t(mode === 'tag' ? 'refs.field.tagName' : 'refs.field.branchName')}</span>
        <input
          class="field font-mono"
          type="text"
          spellcheck="false"
          autocomplete="off"
          data-autofocus
          name="ref-name"
          list={isUpstream ? 'sh-ref-suggest' : undefined}
          placeholder={isUpstream ? 'origin/main' : mode === 'tag' ? 'v1.0.0' : 'feature/my-change'}
          aria-invalid={showProblem}
          aria-describedby={showProblem ? 'sh-ref-problem' : undefined}
          disabled={busy}
          bind:value={name}
        />
        {#if isUpstream}
          <datalist id="sh-ref-suggest">
            {#each request.suggestions ?? [] as s (s)}<option value={s}></option>{/each}
          </datalist>
          <span class="text-[12px] text-muted">{t('refs.hint.upstreamEmpty')}</span>
        {/if}
        {#if showProblem}
          <span id="sh-ref-problem" class="text-[12px] text-deleted" role="alert">{t(`refs.problem.${problem}`)}</span>
        {/if}
      </label>

      {#if mode === 'branch' || mode === 'tag'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('refs.field.start')}</span>
          <input class="field font-mono" type="text" spellcheck="false" autocomplete="off" name="ref-start" placeholder="HEAD" disabled={busy} bind:value={start} />
        </label>
      {/if}

      {#if mode === 'tag'}
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('refs.field.message')}</span>
          <textarea class="field !h-16 py-1.5" spellcheck="false" disabled={busy} bind:value={message}></textarea>
          <span class="text-[12px] text-muted">{t('refs.hint.annotated')}</span>
        </label>
      {/if}

      {#if mode === 'branch'}
        <label class="flex items-center gap-2 text-[13px]">
          <input type="checkbox" disabled={busy} bind:checked={checkout} />{t('refs.field.checkout')}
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
        <button type="submit" class="btn-primary" disabled={!canSubmit}>{t(`refs.submit.${mode}`)}</button>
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
