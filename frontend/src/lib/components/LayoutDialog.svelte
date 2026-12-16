<script lang="ts">
  // View ▸ Layout: "Save current layout as…" (a name; an existing name asks before replacing it) and
  // "Manage layouts…" (apply, rename, delete the saved layouts). Spec §5.4.
  import { tick } from 'svelte'
  import { Check, LoaderCircle, Pencil, Trash2 } from '@lucide/svelte'
  import { errText } from '../api'
  import { dialogT, fadeT } from '../motion'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorCode, errorDetail, t, translateError } from '../i18n/index.svelte'
  import { toast } from '../toast.svelte'
  import { activeSaved, applySaved, deleteLayout, renameLayout, saveLayoutAs, savedNames, type LayoutDialogMode } from '../dock/saved-layouts.svelte'
  import { SAVED_NAME_MAX, layoutName } from '../dock/layouts'

  let { mode, onclose }: { mode: LayoutDialogMode; onclose: () => void } = $props()

  const uid = $props.id()
  const titleId = `${uid}-title`
  let root: HTMLElement | undefined = $state()
  let busy = $state(false)
  let error = $state('')

  // ------------------------------------------------------------------ save as
  /** Starts from the saved layout in use, so "save" over it is one Enter (and a confirm) away. */
  let name = $state(activeSaved() ?? '')
  /** The name that already exists: the form asks before replacing it. */
  let replacing = $state<string | null>(null)

  async function save(overwrite: boolean) {
    if (busy) return
    busy = true
    error = ''
    let ask = false
    try {
      const n = await saveLayoutAs(name, overwrite)
      toast('success', t('layout.saved', { name: n }))
      onclose()
    } catch (e) {
      const msg = errText(e)
      if (errorCode(msg) === 'layout_exists' && !overwrite) {
        replacing = name.trim()
        ask = true
      } else error = msg
    } finally {
      busy = false
    }
    if (ask) {
      // The safe answer first (the buttons are enabled again once busy is cleared).
      await tick()
      root?.querySelector<HTMLElement>('[data-replace-cancel]')?.focus()
    }
  }

  function submit(e: SubmitEvent) {
    e.preventDefault()
    // The backend's rules, checked here first (code points, Go's whitespace): no round trip for a typo.
    if (!replacing && !layoutName(name)) {
      error = t('err.layout_name_invalid', { max: SAVED_NAME_MAX })
      return
    }
    if (replacing) void save(true)
    else void save(false)
  }

  async function cancelReplace() {
    replacing = null
    await tick()
    root?.querySelector<HTMLInputElement>('input[name="layout-name"]')?.select()
  }

  // ------------------------------------------------------------------ manage
  const names = $derived(savedNames())
  const inUse = $derived(activeSaved())
  let renaming = $state<string | null>(null)
  let newName = $state('')
  let deleting = $state<string | null>(null)

  async function focusRow(n: string | null, what: 'apply' | 'rename' = 'rename') {
    await tick()
    const row = n ? root?.querySelector<HTMLElement>(`[data-layout-row="${CSS.escape(n)}"]`) : null
    ;(row?.querySelector<HTMLElement>(`[data-${what}]`) ?? root?.querySelector<HTMLElement>('[data-layout-row] [data-apply]') ?? root?.querySelector<HTMLElement>('[data-close]'))?.focus()
  }

  async function startRename(n: string) {
    deleting = null
    error = ''
    renaming = n
    newName = n
    await tick()
    root?.querySelector<HTMLInputElement>('input[name="layout-rename"]')?.select()
  }

  async function commitRename(e?: Event) {
    e?.preventDefault()
    const from = renaming
    if (!from || busy) return
    busy = true
    error = ''
    let done: string | null = null
    try {
      done = await renameLayout(from, newName)
      renaming = null
    } catch (err) {
      error = errText(err)
    } finally {
      busy = false
    }
    if (done !== null) void focusRow(done)
  }

  async function confirmDelete() {
    const n = deleting
    if (!n || busy) return
    busy = true
    error = ''
    const i = names.indexOf(n)
    let ok = false
    try {
      await deleteLayout(n)
      deleting = null
      ok = true
    } catch (err) {
      error = errText(err)
    } finally {
      busy = false
    }
    // The next row (its buttons are enabled again now that busy is cleared).
    const rest = savedNames()
    if (ok) void focusRow(rest[Math.min(i, rest.length - 1)] ?? null, 'apply')
  }

  async function askDelete(n: string) {
    renaming = null
    error = ''
    deleting = n
    await tick()
    root?.querySelector<HTMLElement>('[data-delete-cancel]')?.focus()
  }

  function apply(n: string) {
    applySaved(n)
    onclose()
  }

  function key(e: KeyboardEvent) {
    if (e.key !== 'Escape') return
    e.preventDefault()
    e.stopPropagation()
    if (busy) return
    // Esc steps back: an open question or rename first, then the dialog.
    if (replacing) void cancelReplace()
    else if (renaming) {
      const n = renaming
      renaming = null
      void focusRow(n)
    } else if (deleting) {
      const n = deleting
      deleting = null
      void focusRow(n)
    } else onclose()
  }
</script>

<!-- Esc on the window: it must work even when the focused button was just removed (a deleted row). -->
<svelte:window onkeydown={key} />

{#snippet errorBox()}
  {#if error}
    {@const detail = errorDetail(error)}
    <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
      <div class="break-words text-fg">{translateError(error)}</div>
      {#if detail}<pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>{/if}
    </div>
  {/if}
{/snippet}

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global data-layout-dialog>
  <div
    bind:this={root}
    in:dialogT|global
    class="w-[460px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby={titleId}
    aria-busy={busy}
    use:focusTrap
  >
    <h2 id={titleId} class="text-[15px] font-semibold">{t(mode === 'save' ? 'layout.save.title' : 'layout.manage.title')}</h2>

    {#if mode === 'save'}
      <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('layout.field.name')}</span>
          <input
            class="field"
            type="text"
            name="layout-name"
            spellcheck="false"
            autocomplete="off"
            data-autofocus
            disabled={busy || !!replacing}
            bind:value={name}
          />
        </label>
        {#if replacing}
          <p class="rounded-md border border-modified/40 bg-modified/10 px-3 py-2 text-[13px] text-fg" role="alert">{t('layout.exists', { name: replacing })}</p>
        {/if}
        {@render errorBox()}
        <div class="mt-2 flex items-center justify-end gap-2">
          {#if busy}<LoaderCircle size={14} class="mr-auto animate-spin text-accent" aria-hidden="true" />{/if}
          {#if replacing}
            <button type="button" class="btn-secondary" data-replace-cancel disabled={busy} onclick={cancelReplace}>{t('common.cancel')}</button>
            <button type="submit" class="btn-primary btn-danger" disabled={busy}>{t('layout.overwrite')}</button>
          {:else}
            <button type="button" class="btn-secondary" disabled={busy} onclick={onclose}>{t('common.cancel')}</button>
            <button type="submit" class="btn-primary" disabled={busy || !name.trim()}>{t('layout.save.submit')}</button>
          {/if}
        </div>
      </form>
    {:else}
      <div class="mt-4 flex flex-col gap-3">
        {#if names.length}
          <ul class="max-h-[300px] overflow-y-auto rounded-md border border-line" aria-label={t('layout.manage.list')}>
            {#each names as n (n)}
              <li class="row flex min-h-10 items-center gap-2 border-b border-line px-2 py-1 last:border-b-0" data-layout-row={n}>
                {#if renaming === n}
                  <form class="flex min-w-0 flex-1 items-center gap-2" autocomplete="off" onsubmit={commitRename}>
                    <input
                      class="field min-w-0 flex-1"
                      type="text"
                      name="layout-rename"
                                spellcheck="false"
                      aria-label={t('layout.renameField', { name: n })}
                      disabled={busy}
                      bind:value={newName}
                    />
                    <button type="submit" class="icon-btn" disabled={busy || !newName.trim()} aria-label={t('layout.rename')} title={t('layout.rename')}><Check size={14} /></button>
                  </form>
                {:else if deleting === n}
                  <span class="min-w-0 flex-1 text-[13px]" role="alert">{t('layout.deleteConfirm', { name: n })}</span>
                  <button type="button" class="btn-secondary sm" data-delete-cancel disabled={busy} onclick={() => ((deleting = null), void focusRow(n))}>{t('common.cancel')}</button>
                  <button type="button" class="btn-primary btn-danger sm" disabled={busy} onclick={confirmDelete}>{t('layout.delete')}</button>
                {:else}
                  <span class="min-w-0 flex-1 truncate text-[13px]" title={n}>{n}</span>
                  {#if n === inUse}<span class="shrink-0 rounded bg-surface-3 px-1.5 text-[12px] text-muted">{t('layout.inUse')}</span>{/if}
                  <button type="button" class="btn-secondary sm" data-apply disabled={busy} aria-label={t('layout.applyNamed', { name: n })} onclick={() => apply(n)}>{t('layout.apply')}</button>
                  <button type="button" class="icon-btn" data-rename disabled={busy} aria-label={t('layout.renameNamed', { name: n })} title={t('layout.rename')} onclick={() => startRename(n)}><Pencil size={14} /></button>
                  <button type="button" class="icon-btn danger" data-delete disabled={busy} aria-label={t('layout.deleteNamed', { name: n })} title={t('layout.delete')} onclick={() => askDelete(n)}><Trash2 size={14} /></button>
                {/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="py-6 text-center text-muted" role="status">{t('layout.manage.empty')}</p>
        {/if}
        {@render errorBox()}
        <div class="mt-2 flex items-center justify-end gap-2">
          {#if busy}<LoaderCircle size={14} class="mr-auto animate-spin text-accent" aria-hidden="true" />{/if}
          <button type="button" class="btn-secondary" data-close disabled={busy} onclick={onclose}>{t('common.close')}</button>
        </div>
      </div>
    {/if}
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
  .btn-primary.btn-danger {
    background: var(--button-danger);
  }
  .btn-primary.btn-danger:hover:not(:disabled) {
    background: var(--button-danger-hover);
  }
  .sm {
    height: 28px;
    padding: 0 10px;
    font-size: 12px;
  }
  .icon-btn {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    flex-shrink: 0;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .icon-btn:hover:not(:disabled) {
    background: var(--hover);
    color: var(--text);
  }
  .icon-btn.danger:hover:not(:disabled) {
    color: var(--deleted);
  }
  .btn-primary:disabled {
    cursor: not-allowed;
    background: var(--surface-3);
    color: var(--text-muted);
  }
  .btn-secondary:disabled,
  .icon-btn:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }
</style>
