<script lang="ts">
  // Connect / disconnect GitHub. Used by the account dialog and (not connected state) the
  // Clone dialog's GitHub tab. The personal access token path is always visible when not connected.
  import { KeyRound, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { cancelConnect, connect, connectPAT, disconnect, gh } from '../github.svelte'
  import { errorCode, translateError, t } from '../i18n/index.svelte'
  import { toast } from '../toast.svelte'
  import { isMac } from '../platform'
  import { errText } from '../api'

  let { onconnected }: { onconnected?: () => void } = $props()

  // macOS: the Keychain helper has no browser sign-in, so the token form is the main path there.
  const mac = isMac()
  let patOpen = $state(mac)
  let pat = $state('')

  const reconnecting = $derived(!gh.status.connected && gh.status.savedLogin !== '')
  // A failed sign-in via helper (no cached credential) points at the PAT form.
  const hint = $derived(['github_no_credential', 'github_credential_store_error', 'github_auth'].includes(errorCode(gh.error) ?? ''))

  async function doConnect() {
    if (await connect()) onconnected?.()
  }

  async function submitPat(e: SubmitEvent) {
    e.preventDefault()
    const token = pat
    pat = '' // only handed to the backend
    if (token.trim() && (await connectPAT(token))) {
      patOpen = false
      onconnected?.()
    } else patOpen = true
  }

  async function doDisconnect() {
    try {
      await disconnect()
    } catch (e) {
      toast('error', t('gh.disconnectFailed'), errText(e))
    }
  }
</script>

{#if gh.status.connected}
  <div class="flex flex-col gap-3">
    <div class="flex items-center gap-3">
      {#if gh.status.account.avatarUrl}
        <img class="size-10 rounded-full border border-line" src={gh.status.account.avatarUrl} alt="" />
      {/if}
      <div class="min-w-0">
        <div class="font-semibold">{gh.status.account.name || gh.status.account.login}</div>
        <div class="text-[12px] text-muted">{t('gh.connectedAs', { login: gh.status.account.login })}</div>
      </div>
      <button type="button" class="btn-secondary ml-auto" onclick={doDisconnect}>{t('gh.disconnect')}</button>
    </div>
    <p class="text-[12px] leading-snug text-muted">{t('gh.disconnectNote')}</p>
  </div>
{:else}
  <div class="flex flex-col items-start gap-3" data-gh-disconnected>
    <p class="text-[13px] leading-snug">
      {reconnecting ? t('gh.reconnectHint', { login: gh.status.savedLogin }) : t('gh.notConnected')}
    </p>
    {#if mac}<p class="text-[12px] leading-snug text-muted" data-gh-mac-note>{t('gh.macNote')}</p>{/if}
    <div class="flex items-center gap-2">
      <button type="button" class="btn-primary flex items-center gap-2" disabled={gh.connecting} onclick={doConnect}>
        {#if gh.connecting}<LoaderCircle size={14} class="animate-spin" aria-hidden="true" />{/if}
        {reconnecting ? t('gh.reconnect') : t('gh.connect')}
      </button>
      {#if gh.connecting}
        <button type="button" class="btn-secondary" onclick={cancelConnect}>{t('common.cancel')}</button>
      {/if}
    </div>
    {#if gh.connecting}<p class="text-[12px] text-muted" role="status">{t('gh.waiting')}</p>{/if}
    <button type="button" class="flex items-center gap-1.5 text-[12px] text-accent hover:underline" aria-expanded={patOpen} onclick={() => (patOpen = !patOpen)}>
      <KeyRound size={13} aria-hidden="true" />{t('gh.usePat')}
    </button>
    {#if patOpen}
      <form class="flex w-full flex-col gap-1.5" onsubmit={submitPat} autocomplete="off">
        <label class="text-[12px] font-medium" for="sh-gh-pat">{t('gh.patLabel')}</label>
        <div class="flex gap-2">
          <input id="sh-gh-pat" class="field min-w-0 flex-1 font-mono" type="password" autocomplete="off" spellcheck="false" bind:value={pat} />
          <button type="submit" class="btn-primary" disabled={!pat.trim() || gh.connecting}>{t('gh.patSave')}</button>
        </div>
        <span class="text-[12px] text-muted">{t('gh.patHint')}</span>
      </form>
    {/if}
    {#if gh.error}
      <div class="w-full rounded-md border border-deleted/40 bg-deleted/10 px-3 py-2 text-[12px]" role="alert">
        <div class="flex items-start gap-1.5"><TriangleAlert size={13} class="mt-px shrink-0 text-deleted" aria-hidden="true" /><span class="break-words">{translateError(gh.error)}</span></div>
        {#if hint && !patOpen}
          <button type="button" class="mt-1 text-accent hover:underline" onclick={() => (patOpen = true)}>{t('gh.usePat')}</button>
        {/if}
      </div>
    {/if}
  </div>
{/if}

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
  .field:focus-visible {
    border-color: var(--focus-ring);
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
</style>
