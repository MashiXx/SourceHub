<script lang="ts">
  // Image diff: before/after as <img src="data:…"> (an SVG renders in an <img>, so its scripts never
  // run and it is never inlined into the DOM), side by side, swipe or onion skin.
  import { Columns2, SplitSquareHorizontal, Layers } from '@lucide/svelte'
  import { t } from '../i18n/index.svelte'
  import { baseName } from '../format'
  import { availableCompares, dataUrlBytes, effectiveCompare, formatBytes, type ImageCompare } from './image-diff'

  let { path, oldImage, newImage }: { path: string; oldImage: string; newImage: string } = $props()

  const uid = $props.id()
  const hasOld = $derived(!!oldImage)
  const hasNew = $derived(!!newImage)
  let want = $state<ImageCompare>('side')
  const compare = $derived(effectiveCompare(want, hasOld, hasNew))
  const modes = $derived(availableCompares(hasOld, hasNew))
  /** Swipe divider position (% from the left) and the "after" opacity (%) of onion skin. */
  let swipe = $state(50)
  let onion = $state(50)
  const name = $derived(baseName(path))

  /** Natural size of each side once loaded (null until then / on a decode error). */
  let dims = $state<{ old: { w: number; h: number } | null; new: { w: number; h: number } | null }>({ old: null, new: null })
  let failed = $state({ old: false, new: false })

  // Size and decode state belong to one URL: reset them (before the DOM updates) when it changes,
  // so a failed decode doesn't stick and sizes never come from the previous file.
  $effect.pre(() => {
    void oldImage
    dims.old = null
    failed.old = false
  })
  $effect.pre(() => {
    void newImage
    dims.new = null
    failed.new = false
  })

  function loaded(side: 'old' | 'new', e: Event) {
    const img = e.currentTarget as HTMLImageElement
    dims[side] = { w: img.naturalWidth, h: img.naturalHeight }
  }

  const meta = (side: 'old' | 'new') => {
    const url = side === 'old' ? oldImage : newImage
    const d = dims[side]
    if (!url) return t('diff.imageAbsent')
    if (failed[side]) return t('diff.imageFailed')
    return d ? t('diff.imageSize', { w: d.w, h: d.h, size: formatBytes(dataUrlBytes(url)) }) : formatBytes(dataUrlBytes(url))
  }

  const labels: Record<ImageCompare, string> = { side: 'diff.imageSide', swipe: 'diff.imageSwipe', onion: 'diff.imageOnion' }
</script>

{#snippet pic(side: 'old' | 'new', url: string, extra: string = '')}
  {#if url && !failed[side]}
    <img
      src={url}
      alt={t(side === 'old' ? 'diff.imageOld' : 'diff.imageNew') + ' — ' + name}
      draggable="false"
      class="img {extra}"
      onload={(e) => loaded(side, e)}
      onerror={() => (failed[side] = true)}
    />
  {:else}
    <div class="absent">{url ? t('diff.imageFailed') : t('diff.imageAbsent')}</div>
  {/if}
{/snippet}

<div class="image-diff flex min-h-0 flex-1 flex-col" role="group" aria-label={t('diff.imageRegion', { name })} data-image-diff>
  <div class="bar">
    <div class="seg-track" role="group" aria-label={t('diff.imageMode')}>
      {#each ['side', 'swipe', 'onion'] as const as m (m)}
        <button
          type="button"
          class="seg {compare === m ? 'on' : ''}"
          aria-pressed={compare === m}
          disabled={!modes.includes(m)}
          onclick={() => (want = m)}
          title={t(labels[m])}
          >{#if m === 'side'}<Columns2 size={13} />{:else if m === 'swipe'}<SplitSquareHorizontal size={13} />{:else}<Layers size={13} />{/if}{t(labels[m])}</button
        >
      {/each}
    </div>
    {#if compare === 'swipe'}
      <label class="slider"><span class="sr-only">{t('diff.imageSwipeSlider')}</span>
        <input type="range" min="0" max="100" bind:value={swipe} aria-label={t('diff.imageSwipeSlider')} />
      </label>
    {:else if compare === 'onion'}
      <label class="slider"><span class="sr-only">{t('diff.imageOnionSlider')}</span>
        <input type="range" min="0" max="100" bind:value={onion} aria-label={t('diff.imageOnionSlider')} />
      </label>
    {/if}
  </div>

  {#if compare === 'side'}
    <div class="grid min-h-0 flex-1 grid-cols-2">
      {#each [['old', oldImage], ['new', newImage]] as const as [side, url] (side)}
        <section class="pane" aria-labelledby="{uid}-{side}">
          <header id="{uid}-{side}" class="cap {side}">
            <span class="font-semibold">{t(side === 'old' ? 'diff.imageOld' : 'diff.imageNew')}</span>
            <span class="text-muted" data-image-meta={side}>{meta(side)}</span>
          </header>
          <div class="stage checker">{@render pic(side, url)}</div>
        </section>
      {/each}
    </div>
  {:else}
    <div class="flex min-h-0 flex-1 flex-col">
      <div class="cap-row">
        <span class="cap old"><span class="font-semibold">{t('diff.imageOld')}</span><span class="text-muted" data-image-meta="old">{meta('old')}</span></span>
        <span class="cap new"><span class="font-semibold">{t('diff.imageNew')}</span><span class="text-muted" data-image-meta="new">{meta('new')}</span></span>
      </div>
      <div class="stage checker">
        <div class="overlay" style:--swipe="{swipe}%" style:--onion={onion / 100} data-compare={compare}>
          {@render pic('old', oldImage, 'layer')}
          {@render pic('new', newImage, compare === 'swipe' ? 'layer swipe-top' : 'layer onion-top')}
          {#if compare === 'swipe'}<span class="divider" aria-hidden="true" style:left="{swipe}%"></span>{/if}
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .bar {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 12px;
    padding: 6px 12px;
    border-bottom: 1px solid var(--border);
    background: var(--diff-gutter);
  }
  .seg-track {
    display: flex;
    align-items: center;
    height: 30px;
    padding: 2px;
    border-radius: 7px;
    background: var(--surface-3);
  }
  .seg {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 26px;
    padding: 0 10px;
    border-radius: 5px;
    font-size: var(--fs-meta);
    color: var(--text-muted);
  }
  .seg:hover:not(:disabled) {
    color: var(--text);
  }
  .seg:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
  .seg.on {
    background: var(--surface-1);
    color: var(--text);
    box-shadow: 0 0 0 1px var(--border), 0 1px 2px rgb(16 24 40 / 0.08);
  }
  .seg:focus-visible,
  input[type='range']:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .slider {
    display: flex;
    flex: 1;
    max-width: 280px;
  }
  .slider input {
    width: 100%;
    accent-color: var(--button-primary);
  }
  .pane {
    display: flex;
    min-width: 0;
    min-height: 0;
    flex-direction: column;
  }
  .pane + .pane {
    border-left: 1px solid var(--border);
  }
  .cap {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    height: 26px;
    padding: 0 12px;
    flex-shrink: 0;
    font-size: var(--fs-meta);
    border-bottom: 1px solid var(--border);
    background: var(--diff-gutter);
    white-space: nowrap;
    overflow: hidden;
  }
  .cap::before {
    content: '';
    width: 3px;
    height: 12px;
    border-radius: 2px;
    flex-shrink: 0;
  }
  .cap.old::before {
    background: var(--deleted);
  }
  .cap.new::before {
    background: var(--added);
  }
  .cap-row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    flex-shrink: 0;
  }
  .cap-row .cap + .cap {
    border-left: 1px solid var(--border);
  }
  .stage {
    display: grid;
    flex: 1;
    min-height: 0;
    place-items: center;
    overflow: auto;
    padding: 16px;
  }
  .checker {
    background-color: var(--surface-1);
    background-image: linear-gradient(45deg, var(--surface-2) 25%, transparent 25%, transparent 75%, var(--surface-2) 75%),
      linear-gradient(45deg, var(--surface-2) 25%, transparent 25%, transparent 75%, var(--surface-2) 75%);
    background-size: 16px 16px;
    background-position: 0 0, 8px 8px;
  }
  .img {
    display: block;
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
    box-shadow: 0 0 0 1px var(--border);
    background: transparent;
  }
  .absent {
    color: var(--text-muted);
    font-size: var(--fs-meta);
  }
  .overlay {
    position: relative;
    display: grid;
    max-width: 100%;
    max-height: 100%;
  }
  .overlay :global(.layer) {
    grid-area: 1 / 1;
    justify-self: start;
    align-self: start;
  }
  .overlay :global(.swipe-top) {
    clip-path: inset(0 0 0 var(--swipe));
  }
  .overlay :global(.onion-top) {
    opacity: var(--onion);
  }
  .divider {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 2px;
    margin-left: -1px;
    background: var(--accent);
    pointer-events: none;
  }
</style>
