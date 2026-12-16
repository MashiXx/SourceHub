<script lang="ts">
  // Two small forms: "Update to revision" (SVN: HEAD or a revision number) and the inline
  // rename/move of one file. The client checks are an instant pre-check (file-ops-logic.ts);
  // the backend validates again (e.g. a target that already exists) and its error is shown
  // inside the dialog.
  import { untrack } from 'svelte'
  import { LoaderCircle } from '@lucide/svelte'
  import { api, errText, type RepoInfo } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorDetail, t, translateError } from '../i18n/index.svelte'
  import { movePathProblem, normalizePath, revisionArg, revisionProblem } from '../file-ops-logic'
  import { runMutation, startOp, ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import type { FileDialogRequest } from '../file-ops.svelte'

  let { repo, request, onclose }: { repo: RepoInfo; request: FileDialogRequest; onclose: () => void } = $props()

  // Re-created for every request ({#key} in App.svelte): initial values are read once.
  const mode = untrack(() => request.mode)
  const from = untrack(() => request.target)
  let head = $state(untrack(() => request.target === ''))
  let rev = $state(untrack(() => request.target))
  let to = $state(untrack(() => request.target))
  let busy = $state(false)
  let error = $state('')

  const current = $derived(ui.status[repo.id]?.headShort ?? '')
  const problem = $derived(mode === 'move' ? movePathProblem(from, to) : head ? null : revisionProblem(rev))
  const canSubmit = $derived(!busy && problem === null)
  const showProblem = $derived(problem !== null && (mode === 'move' ? to !== from : rev !== ''))
  const title = $derived(t(mode === 'move' ? 'fileops.dialog.move' : 'fileops.dialog.update'))

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!canSubmit) return
    busy = true
    error = ''
    try {
      if (mode === 'update') {
        // The op shows its own progress and result; the dialog closes once it started.
        const started = await startOp(repo.id, 'update', { rev: revisionArg(head, rev) })
        if (started) onclose()
        return
      }
      const target = normalizePath(to)
      const ran = await runMutation(repo.id, 'fileops', () => api.moveFile(repo.id, from, target))
      if (!ran) return
      toast('success', t('fileops.moved', { name: target }))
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
    aria-labelledby="sh-fileops-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-fileops-title" class="text-[15px] font-semibold">{title}</h2>
    {#if mode === 'update' && current}
      <p class="mt-1 text-[12px] text-muted">{t('fileops.update.current', { rev: current })}</p>
    {/if}

    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      {#if mode === 'update'}
        <fieldset class="flex flex-col gap-2 border-0 p-0" disabled={busy}>
          <legend class="lbl mb-1">{t('fileops.update.target')}</legend>
          <label class="flex items-center gap-2 text-[13px]">
            <input type="radio" name="update-target" checked={head} onchange={() => (head = true)} />{t('fileops.update.head')}
          </label>
          <label class="flex items-center gap-2 text-[13px]">
            <input type="radio" name="update-target" checked={!head} onchange={() => (head = false)} />{t('fileops.update.revision')}
          </label>
        </fieldset>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('fileops.update.revisionField')}</span>
          <input
            class="field font-mono"
            type="text"
            inputmode="numeric"
            spellcheck="false"
            autocomplete="off"
            name="revision"
            placeholder="1234"
            data-autofocus
            aria-invalid={!head && showProblem}
            aria-describedby={!head && showProblem ? 'sh-fileops-problem' : undefined}
            disabled={busy || head}
            bind:value={rev}
            oninput={() => (head = false)}
          />
          {#if !head && showProblem}
            <span id="sh-fileops-problem" class="text-[12px] text-deleted" role="alert">{t(`fileops.problem.rev.${problem}`)}</span>
          {/if}
          <span class="text-[12px] text-muted">{t('fileops.update.hint')}</span>
        </label>
      {:else}
        <p class="text-[12px] text-muted">{t('fileops.move.from', { path: from })}</p>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('fileops.move.to')}</span>
          <input
            class="field font-mono"
            type="text"
            spellcheck="false"
            autocomplete="off"
            name="move-target"
            data-autofocus
            aria-invalid={showProblem}
            aria-describedby={showProblem ? 'sh-fileops-problem' : undefined}
            disabled={busy}
            bind:value={to}
          />
          {#if showProblem}
            <span id="sh-fileops-problem" class="text-[12px] text-deleted" role="alert">{t(`fileops.problem.move.${problem}`)}</span>
          {/if}
          <span class="text-[12px] text-muted">{t('fileops.move.hint')}</span>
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
        <button type="submit" class="btn-primary" disabled={!canSubmit}>{t(mode === 'move' ? 'fileops.submit.move' : 'fileops.submit.update')}</button>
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
