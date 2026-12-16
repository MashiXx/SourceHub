<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  // SVN sign-in prompt (see auth.svelte.ts). Mounted per request ({#key}), so the typed
  // password lives only in this component's state and dies with it.
  import { KeyRound } from '@lucide/svelte'
  import { errText } from '../api'
  import { cancelSignIn, passwordViaStdin, submitSignIn, type SignInRequest } from '../auth.svelte'
  import { TriangleAlert } from '@lucide/svelte'
  import { focusTrap } from '../a11y/focus-trap'
  import { t, translateError } from '../i18n/index.svelte'
  import { repoById } from '../state.svelte'

  let { request }: { request: SignInRequest } = $props()
  /** Each prompt belongs to one open repo (prompts of several repos are queued). */
  const repoName = $derived(repoById(request.repoId)?.name ?? '')

  let user = $state('')
  let pass = $state('')
  let busy = $state(false)
  let error = $state('')
  /** svn < 1.10: the password goes on the svn command line; warn before it is typed. */
  let argvWarning = $state(false)
  $effect(() => {
    const id = request.repoId
    let live = true
    passwordViaStdin(id).then((ok) => {
      if (live) argvWarning = !ok
    })
    return () => {
      live = false
    }
  })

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

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div in:dialogT|global
    class="w-[420px] max-w-[90vw] rounded-xl border border-line bg-raised p-5 shadow-dialog"
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-signin-title"
    aria-describedby="sh-signin-desc sh-signin-note sh-signin-argv"
    onkeydown={key}
    use:focusTrap
  >
    <div class="flex items-start gap-2.5">
      <KeyRound size={18} class="mt-0.5 shrink-0 text-accent" aria-hidden="true" />
      <div id="sh-signin-title" class="min-w-0 text-[15px] font-semibold break-words">{t('signin.title', { url: request.url })}</div>
    </div>
    <p id="sh-signin-desc" class="mt-2 text-muted leading-relaxed">
      {#if repoName}<span class="font-medium text-fg">{t('signin.repo', { name: repoName })}</span>{' '}{/if}{t('signin.message')}
    </p>
    <p id="sh-signin-note" class="mt-1.5 text-[12px] text-muted leading-relaxed">{t('signin.sessionNote')}</p>
    {#if argvWarning}
      <p id="sh-signin-argv" class="mt-1.5 flex items-start gap-1.5 text-[12px] leading-relaxed text-modified" role="note" data-password-argv-warning>
        <TriangleAlert size={13} class="mt-0.5 shrink-0" aria-hidden="true" />{t('signin.argvWarning')}
      </p>
    {/if}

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
</style>
