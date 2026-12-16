<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  // File › Checkout SVN… : URL + target folder (+ optional credentials). The backend checks
  // out synchronously and opens the repo; we then register it as a tab like OpenRepo results.
  import { onMount, untrack } from 'svelte'
  import { FolderOpen, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { api, errText, type GitInfo } from '../api'
  import { addTab } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import { focusTrap } from '../a11y/focus-trap'
  import { errorCode, errorDetail, t, translateError } from '../i18n/index.svelte'
  import { checkoutTarget } from '../vcs-ui'
  import { svnStdinPassword } from '../auth-retry'

  let { onclose, initialUrl = '' }: { onclose: () => void; initialUrl?: string } = $props()

  let svn = $state<GitInfo | null>(null)
  let url = $state(untrack(() => initialUrl))
  let dir = $state('')
  let user = $state('')
  let pass = $state('')
  let busy = $state(false)
  let canceling = $state(false)
  let error = $state('')
  let userEl = $state<HTMLInputElement>()

  /** svn < 1.10 receives the password on its command line: say so before it is used. */
  const passwordInArgs = $derived(!!svn?.ok && !svnStdinPassword(svn.version))
  const canSubmit = $derived(!busy && url.trim() !== '' && dir.trim() !== '')

  onMount(() => {
    api
      .svnInfo()
      .then((i) => (svn = i))
      .catch((e) => (svn = { ok: false, version: '', error: errText(e) } as GitInfo))
  })

  async function browse() {
    try {
      const p = await api.pickFolder()
      if (p) dir = checkoutTarget(p, url)
    } catch (e) {
      toast('error', t('toast.pickFolderFailed'), errText(e))
    }
  }

  const isCanceled = (msg: string) => msg === 'canceled' || errorCode(msg) === 'canceled'

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (!canSubmit) return
    busy = true
    canceling = false
    error = ''
    const p = pass
    pass = '' // the password is only handed to the backend
    try {
      const info = await api.checkout(url.trim(), dir.trim(), user.trim(), p)
      addTab(info)
      toast('success', t('checkout.done', { name: info.name }))
      onclose()
    } catch (err) {
      const msg = errText(err)
      if (isCanceled(msg)) toast('info', t('checkout.canceled'))
      else {
        error = msg
        if (errorCode(msg) === 'svn_auth_required') queueMicrotask(() => userEl?.focus())
      }
    } finally {
      busy = false
      canceling = false
    }
  }

  async function cancelCheckout() {
    if (canceling) return
    canceling = true
    try {
      await api.cancelCheckout()
    } catch (e) {
      canceling = false
      toast('error', t('ops.cancelFailed'), errText(e))
    }
  }

  function dismiss() {
    if (busy) cancelCheckout()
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
    class="w-[520px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-checkout-title"
    aria-busy={busy}
    onkeydown={key}
    use:focusTrap
  >
    <h2 id="sh-checkout-title" class="text-[15px] font-semibold">{t('checkout.title')}</h2>

    {#if !svn}
      <div class="mt-4 flex items-center gap-2 text-[12px] text-muted" role="status">
        <LoaderCircle size={14} class="animate-spin" aria-hidden="true" />{t('common.loading')}
      </div>
      <div class="mt-5 flex justify-end">
        <button type="button" class="btn-secondary" onclick={onclose}>{t('common.close')}</button>
      </div>
    {:else if !svn.ok}
      <div class="mt-4 flex items-start gap-3 rounded-lg border border-modified/40 bg-modified/10 p-3" role="alert">
        <TriangleAlert size={18} class="mt-0.5 shrink-0 text-modified" aria-hidden="true" />
        <div class="min-w-0 flex-1">
          <div class="font-semibold">{t('checkout.svnMissing')}</div>
          <div class="mt-0.5 text-[12px] leading-relaxed text-muted">{translateError(svn.error) || t('checkout.svnMissingDetail')}</div>
        </div>
      </div>
      <div class="mt-5 flex justify-end">
        <button type="button" class="btn-primary" data-autofocus onclick={onclose}>{t('common.close')}</button>
      </div>
    {:else}
      <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
        <label class="flex flex-col gap-1">
          <span class="lbl">{t('checkout.url')}</span>
          <input
            class="field font-mono"
            type="url"
            placeholder="https://svn.example.com/project/trunk"
            spellcheck="false"
            autocomplete="off"
            data-autofocus
            required
            disabled={busy}
            bind:value={url}
          />
        </label>

        <div class="flex flex-col gap-1">
          <label class="lbl" for="sh-checkout-dir">{t('checkout.dir')}</label>
          <div class="flex gap-2">
            <input
              id="sh-checkout-dir"
              class="field min-w-0 flex-1"
              type="text"
              spellcheck="false"
              autocomplete="off"
              required
              aria-describedby="sh-checkout-dir-hint"
              disabled={busy}
              bind:value={dir}
            />
            <button
              type="button"
              class="btn-secondary flex shrink-0 items-center gap-1.5"
              aria-label={t('checkout.browseAria')}
              disabled={busy}
              onclick={browse}
            >
              <FolderOpen size={14} aria-hidden="true" />{t('checkout.browse')}
            </button>
          </div>
          <span id="sh-checkout-dir-hint" class="text-[12px] text-muted">{t('checkout.dirHint')}</span>
        </div>

        <fieldset class="mt-1 flex flex-col gap-2 rounded-md border border-line px-3 pt-1 pb-3">
          <legend class="px-1 text-[12px] text-muted">{t('checkout.credentials')}</legend>
          <div class="grid grid-cols-2 gap-2">
            <label class="flex flex-col gap-1">
              <span class="lbl">{t('auth.user')}</span>
              <input class="field" type="text" spellcheck="false" autocomplete="off" disabled={busy} bind:this={userEl} bind:value={user} />
            </label>
            <label class="flex flex-col gap-1">
              <span class="lbl">{t('auth.pass')}</span>
              <input class="field" type="password" autocomplete="off" disabled={busy} bind:value={pass} />
            </label>
          </div>
          {#if passwordInArgs}
            <p class="flex items-start gap-1.5 text-[12px] leading-snug text-modified" data-password-argv-warning>
              <TriangleAlert size={13} class="mt-px shrink-0" aria-hidden="true" />{t('checkout.argvWarning', { version: svn?.version ?? '' })}
            </p>
          {/if}
        </fieldset>

        {#if error}
          {@const detail = errorDetail(error)}
          <div class="rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
            <div class="font-medium text-fg">{t('checkout.failed')}</div>
            <div class="mt-0.5 break-words text-muted">{translateError(error)}</div>
            {#if detail}
              <pre class="mt-1.5 max-h-24 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-muted">{detail}</pre>
            {/if}
          </div>
        {/if}

        <div class="mt-2 flex items-center justify-end gap-2">
          {#if busy}
            <div class="mr-auto flex min-w-0 items-center gap-2 text-[12px] text-muted" role="status">
              <LoaderCircle size={14} class="shrink-0 animate-spin text-accent" aria-hidden="true" />
              <span class="truncate" title={t('checkout.runningHint')}>{t('checkout.running')}</span>
            </div>
            <button type="button" class="btn-secondary" disabled={canceling} onclick={cancelCheckout}>
              {canceling ? t('ops.canceling') : t('common.cancel')}
            </button>
          {:else}
            <button type="button" class="btn-secondary" onclick={onclose}>{t('common.cancel')}</button>
          {/if}
          <button type="submit" class="btn-primary" disabled={!canSubmit}>{t('checkout.submit')}</button>
        </div>
      </form>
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
