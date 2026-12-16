<script lang="ts">
  import { dialogT, fadeT } from '../motion'
  import { onMount } from 'svelte'
  import { focusTrap } from '../a11y/focus-trap'
  import GitHubConnectBox from './GitHubConnectBox.svelte'
  import { gh, loadStatus } from '../github.svelte'
  import { t } from '../i18n/index.svelte'

  let { onclose }: { onclose: () => void } = $props()
  onMount(() => void loadStatus())

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }
</script>

<div class="fixed inset-0 z-50 grid place-items-center bg-scrim" in:fadeT|global>
  <div in:dialogT|global class="w-[480px] max-w-[92vw] rounded-xl border border-line bg-raised p-5 shadow-dialog" role="dialog" tabindex="-1" aria-modal="true" aria-labelledby="sh-gh-title" onkeydown={key} use:focusTrap>
    <h2 id="sh-gh-title" class="text-[15px] font-semibold">{t('gh.title')}</h2>
    <div class="mt-4">
      {#if gh.statusLoaded}<GitHubConnectBox />{:else}<span class="text-[12px] text-muted" role="status">{t('common.loading')}</span>{/if}
    </div>
    <div class="mt-5 flex justify-end">
      <button type="button" class="h-8 rounded-md border border-line bg-surface-2 px-3 font-medium hover:bg-hover" data-autofocus onclick={onclose}>{t('common.close')}</button>
    </div>
  </div>
</div>
