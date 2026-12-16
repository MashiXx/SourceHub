<script lang="ts">
  // One dock panel's content: a labelled landmark (unless the component is one itself) that F6 can focus.
  import { PANELS } from './registry'
  import type { PanelId } from './layouts'
  import { t } from '../i18n/index.svelte'

  let { id }: { id: PanelId } = $props()
  const P = $derived(PANELS[id])
  const Body = $derived(P.component)
</script>

{#if P.landmark}
  <section class="h-full min-h-0 outline-none" aria-label={t(P.landmark, { name: t(P.titleKey) })} data-dock-panel={id} tabindex="-1">
    <Body />
  </section>
{:else}
  <div class="h-full min-h-0 outline-none" data-dock-panel={id} tabindex="-1">
    <Body />
  </div>
{/if}
