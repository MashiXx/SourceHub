<script lang="ts">
  // SVN sign-in prompt (see auth.svelte.ts). Mounted per request ({#key}), so the typed
  // password lives only in this component's state and dies with it.
  import { KeyRound } from '@lucide/svelte'
  import { errText } from '../api'
  import { cancelSignIn, submitSignIn, type SignInRequest } from '../auth.svelte'
  import { focusTrap } from '../a11y/focus-trap'
  import { t, translateError } from '../i18n/index.svelte'

  let { request }: { request: SignInRequest } = $props()

  let user = $state('')
  let pass = $state('')
  let busy = $state(false)
  let error = $state('')

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (busy || !user.trim()) return
    busy = true
    error = ''
    const u = user.trim()
    const p = pass
    pass = '' // never keep the password around longer than the call
    try {
      await submitSignIn(u, p)
    } catch (err) {
      error = errText(err)
      busy = false
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      if (!busy) cancelSignIn()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-black/40">
  <div
    class="w-[420px] max-w-[90vw] rounded-lg border border-line bg-surface-1 p-5 shadow-pop"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-signin-title"
    aria-describedby="sh-signin-desc"
    onkeydown={key}
    use:focusTrap
  >
    <div class="flex items-start gap-2.5">
      <KeyRound size={18} class="mt-0.5 shrink-0 text-accent" aria-hidden="true" />
      <div id="sh-signin-title" class="min-w-0 text-[15px] font-semibold break-words">{t('signin.title', { url: request.url })}</div>
    </div>
    <p id="sh-signin-desc" class="mt-2 text-muted leading-relaxed">{t('signin.message')}</p>

    <form class="mt-4 flex flex-col gap-3" autocomplete="off" onsubmit={submit}>
      <label class="flex flex-col gap-1">
        <span class="text-[12px] font-medium text-fg">{t('auth.user')}</span>
        <input
          class="field"
          type="text"
          autocomplete="off"
          spellcheck="false"
          data-autofocus
          required
          disabled={busy}
          bind:value={user}
        />
      </label>
      <label class="flex flex-col gap-1">
        <span class="text-[12px] font-medium text-fg">{t('auth.pass')}</span>
        <input class="field" type="password" autocomplete="off" disabled={busy} bind:value={pass} />
      </label>

      {#if error}
        <div class="text-[12px] leading-relaxed text-deleted" role="alert">
          {t('signin.failed')}: {translateError(error)}
        </div>
      {/if}

      <div class="mt-2 flex justify-end gap-2">
        <button
          type="button"
          class="h-8 rounded-md border border-line bg-surface-2 px-3 font-medium hover:bg-hover disabled:opacity-50"
          disabled={busy}
          onclick={cancelSignIn}>{t('common.cancel')}</button
        >
        <button
          type="submit"
          class="h-8 rounded-md bg-primary px-4 font-medium text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-surface-3 disabled:text-muted"
          disabled={busy || !user.trim()}>{busy ? t('signin.submitting') : t('signin.submit')}</button
        >
      </div>
    </form>
  </div>
</div>

<style>
  .field {
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface-0);
    color: var(--text);
    font-size: 13px;
  }
  .field:disabled {
    opacity: 0.6;
  }
</style>
