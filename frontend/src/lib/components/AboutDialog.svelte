<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  // About SourceHub: logo, version, Git version, short description.
  import { api } from '../api'
  import { t } from '../i18n/index.svelte'
  import { ui } from '../state.svelte'
  import { toast } from '../toast.svelte'
  import AppLogo from './AppLogo.svelte'
  import { focusTrap } from '../a11y/focus-trap'

  const APP_VERSION = '0.1.0'

  let { onclose }: { onclose: () => void } = $props()

  let git = $state(ui.git)
  $effect(() => {
    api
      .gitInfo()
      .then((g) => (git = g))
      .catch(() => {})
  })

  const gitLine = $derived(git?.ok && git.version ? t('about.git', { v: git.version }) : t('about.gitMissing'))

  async function copyInfo() {
    const text = `SourceHub ${APP_VERSION}\n${gitLine}\n${navigator.userAgent}`
    try {
      await navigator.clipboard.writeText(text)
      toast('success', t('about.copied'))
    } catch {
      /* clipboard unavailable */
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<svelte:window onkeydown={key} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="fixed inset-0 z-50 grid place-items-center bg-[rgb(12_16_22/0.36)]" in:fadeT|global onclick={onclose}>
  <div in:dialogT|global
    class="w-[380px] max-w-[90vw] rounded-xl border border-line bg-surface-1 px-6 pt-7 pb-5 text-center shadow-dialog"
    onclick={(e) => e.stopPropagation()}
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-labelledby="sh-about-title"
    aria-describedby="sh-about-desc"
    use:focusTrap
  >
    <div class="mx-auto w-fit drop-shadow-[0_4px_12px_rgb(0_0_0/0.25)]">
      <AppLogo size={56} />
    </div>
    <h2 id="sh-about-title" class="mt-4 text-[18px] font-semibold tracking-tight">SourceHub</h2>
    <div class="mt-1 text-[12px] text-muted">{t('about.version', { v: APP_VERSION })} · {gitLine}</div>
    <p id="sh-about-desc" class="mx-auto mt-4 max-w-[300px] text-[13px] leading-relaxed text-muted">{t('about.desc')}</p>
    <div class="mt-6 flex justify-center gap-2">
      <button type="button" class="h-8 rounded-md bg-surface-2 px-3 font-medium hover:bg-surface-3" onclick={copyInfo}>
        {t('about.copy')}
      </button>
      <button type="button" data-autofocus class="h-8 rounded-md bg-primary px-4 font-medium text-on-primary hover:bg-primary-hover" onclick={onclose}>
        {t('about.close')}
      </button>
    </div>
  </div>
</div>
