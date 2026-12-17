<script lang="ts">
  // Custom title bar for the frameless window: logo, menu bar, centered title, window buttons.
  // The whole bar is a Wails drag region; interactive children opt out with --wails-draggable:no-drag.
  import { onMount } from 'svelte'
  import { host, windowCtl } from '../commands'
  import { t } from '../i18n/index.svelte'
  import { activeRepo, ui } from '../state.svelte'
  import { isMac } from '../platform'
  import AppLogo from './AppLogo.svelte'
  import MenuBar from './MenuBar.svelte'
  import ThemeToggle from './ThemeToggle.svelte'

  let maximised = $state(false)
  let focused = $state(true)

  const title = $derived.by(() => {
    const r = activeRepo()
    if (!r) return 'SourceHub'
    const s = ui.status[r.id]
    const branch = !s ? '' : s.detached || (!s.branch && !s.noCommits) ? s.headShort || 'HEAD' : s.branch
    return [r.name, branch, 'SourceHub'].filter(Boolean).join(' — ')
  })

  $effect(() => {
    document.title = title
    windowCtl.setTitle(title)
  })

  async function syncMaximised() {
    maximised = await windowCtl.isMaximised()
    host.maximised = maximised
  }

  onMount(() => {
    syncMaximised()
    let timer: ReturnType<typeof setTimeout> | undefined
    const onResize = () => {
      clearTimeout(timer)
      timer = setTimeout(syncMaximised, 60)
    }
    const onFocus = () => (focused = true)
    const onBlur = () => (focused = false)
    window.addEventListener('resize', onResize)
    window.addEventListener('focus', onFocus)
    window.addEventListener('blur', onBlur)
    return () => {
      clearTimeout(timer)
      window.removeEventListener('resize', onResize)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener('blur', onBlur)
    }
  })

  /** Double-click on empty (draggable) title bar area toggles maximize, like a native caption. */
  function onDblClick(e: MouseEvent) {
    if (e.button !== 0) return
    const v = getComputedStyle(e.target as Element).getPropertyValue('--wails-draggable').trim()
    if (v === 'drag') windowCtl.toggleMaximise()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  data-mac={isMac() ? '' : undefined}
  class="titlebar relative z-40 grid h-[34px] shrink-0 grid-cols-[minmax(max-content,1fr)_minmax(0,auto)_minmax(max-content,1fr)] items-center bg-chrome {focused
    ? ''
    : 'inactive'}"
  style="--wails-draggable:drag"
  ondblclick={onDblClick}
>
  <div class="flex h-full min-w-0 items-center">
    {#if isMac()}
      <!-- Room for the native traffic lights (TitleBarHidden draws them over the web view). -->
      <div class="h-full w-[78px] shrink-0" aria-hidden="true" data-traffic-lights></div>
    {/if}
    <div class="grid h-full w-[38px] shrink-0 place-items-center pl-0.5">
      <AppLogo size={18} />
    </div>
    <div class="dim h-full">
      <MenuBar />
    </div>
  </div>

  <div class="dim min-w-0 truncate px-4 text-center text-[12px] text-muted" title={title}>{title}</div>

  {#if isMac()}
    <!-- Keeps the title centred; macOS draws its own window buttons. -->
    <div class="flex h-full items-center justify-end justify-self-end pr-1" style="--wails-draggable:no-drag"><ThemeToggle compact /></div>
  {:else}
  <div class="flex h-full items-stretch justify-self-end" style="--wails-draggable:no-drag">
    <div class="mr-1 flex items-center"><ThemeToggle compact /></div>
    <button
      type="button"
      class="wbtn"
      title={t('titlebar.minimize')}
      aria-label={t('titlebar.minimize')}
      tabindex="-1"
      onclick={() => windowCtl.minimise()}
    >
      <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M0 5.5h10" stroke="currentColor" /></svg>
    </button>
    <button
      type="button"
      class="wbtn"
      title={t(maximised ? 'titlebar.restore' : 'titlebar.maximize')}
      aria-label={t(maximised ? 'titlebar.restore' : 'titlebar.maximize')}
      tabindex="-1"
      onclick={() => windowCtl.toggleMaximise()}
    >
      {#if maximised}
        <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" aria-hidden="true">
          <rect x="0.5" y="2.5" width="7" height="7" rx="1" />
          <path d="M2.5 2.5V1.5a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1h-1" />
        </svg>
      {:else}
        <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" aria-hidden="true">
          <rect x="0.5" y="0.5" width="9" height="9" rx="1" />
        </svg>
      {/if}
    </button>
    <button
      type="button"
      class="wbtn close"
      title={t('titlebar.close')}
      aria-label={t('titlebar.close')}
      tabindex="-1"
      onclick={() => windowCtl.close()}
    >
      <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
        <path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor" stroke-width="1.05" />
      </svg>
    </button>
  </div>
  {/if}
</div>

<style>
  .titlebar {
    color: var(--text);
  }
  .titlebar.inactive .dim {
    opacity: 0.6;
  }
  .wbtn {
    display: grid;
    place-items: center;
    width: 46px;
    height: 34px;
    color: var(--text);
    cursor: default;
    outline: none;
    transition: background-color 80ms linear;
  }
  .titlebar.inactive .wbtn {
    color: var(--text-muted);
  }
  .wbtn:hover {
    background: color-mix(in srgb, var(--text) 8%, transparent);
  }
  .wbtn:active {
    background: color-mix(in srgb, var(--text) 5%, transparent);
  }
  /* Windows caption close colours (system convention, not theme tokens). */
  .wbtn.close:hover {
    background: #e81123;
    color: #fff;
  }
  .wbtn.close:active {
    background: #f1707a;
    color: #fff;
  }
  svg {
    shape-rendering: crispEdges;
  }
  svg rect,
  svg path[d^='M2.5'] {
    shape-rendering: geometricPrecision;
  }
</style>
