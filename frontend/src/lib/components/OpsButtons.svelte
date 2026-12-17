<script lang="ts">
  import { ArrowDown, ArrowUp, Check, ChevronDown, RefreshCw } from '@lucide/svelte'
  import { errText, type RepoInfo } from '../api'
  import { opName, startOp, ui } from '../state.svelte'
  import { t, tn } from '../i18n/index.svelte'
  import { confirm } from '../dialogs.svelte'
  import { toast } from '../toast.svelte'
  import { pullMode as pullModeStore, setPullMode, type PullMode } from '../pull-mode.svelte'
  import { hasPullModes, repoCaps, vcsLabels } from '../vcs-ui'
  import { fadeT, popT } from '../motion'
  import { popupMenu } from '../a11y/menu'
  import { operationOf } from '../operation'
  import { incoming } from '../remote-watch.svelte'
  import { canSynchronize, pullRebaseFlag, synchronize } from '../sync'

  let { repo }: { repo: RepoInfo } = $props()

  const caps = $derived(repoCaps(repo))
  const labels = $derived(vcsLabels(repo))
  /** Git: merge/rebase choice in a dropdown. SVN update has no modes. */
  const modes = $derived(hasPullModes(repo))
  const pullMode = $derived(pullModeStore.value)
  let menu = $state<'pull' | 'push' | null>(null)
  let pullChev = $state<HTMLButtonElement>()
  let pushChev = $state<HTMLButtonElement>()
  const closeMenu = () => (menu = null)

  const op = $derived(ui.ops[repo.id])
  const busy = $derived(!!op)
  /** A merge/rebase/cherry-pick/revert is stopped: pulling waits until it is continued or aborted. */
  const stopped = $derived(operationOf(ui.status[repo.id]))
  const ahead = $derived(ui.status[repo.id]?.ahead ?? 0)
  const behind = $derived(ui.status[repo.id]?.behind ?? 0)
  /** The background check saw commits on the remote that were not fetched yet. */
  const fresh = $derived(!!incoming[repo.id])

  async function run(kind: 'fetch' | 'pull' | 'push', opts: { rebase?: boolean; force?: boolean } = {}) {
    menu = null
    try {
      if (kind === 'pull' && opts.rebase === undefined) {
        const rebase = await pullRebaseFlag(repo)
        if (rebase === null) return
        opts = { ...opts, rebase }
      }
      await startOp(repo.id, kind, opts)
    } catch (e) {
      toast('error', t('ops.failed', { name: opName(kind, repo.id) }), errText(e))
    }
  }

  /** Dropdown action: pull once with mode `m` and remember it for the main Pull button. */
  function pullNow(m: PullMode) {
    setPullMode(m)
    run('pull', { rebase: m === 'rebase' })
  }

  async function forcePush() {
    menu = null
    const s = ui.status[repo.id]
    const branch = s?.branch || s?.headShort || 'HEAD'
    const upstream = s?.upstream || t('ops.noUpstream')
    const ok = await confirm({
      title: t('ops.forceTitle'),
      message: t('ops.forceMessage'),
      detail: t('ops.forceTarget', { branch, upstream }),
      okLabel: t('ops.forceOk'),
      danger: true,
    })
    if (ok) run('push', { force: true })
  }

  async function sync() {
    menu = null
    try {
      await synchronize(repo)
    } catch (e) {
      toast('error', t('ops.failed', { name: t('ops.sync') }), errText(e))
    }
  }

  function toggle(m: 'pull' | 'push') {
    menu = menu === m ? null : m
  }

  // Close the dropdown on outside click / Escape.
  $effect(() => {
    if (!menu) return
    const onDown = (e: PointerEvent) => {
      if (!(e.target as Element)?.closest?.('[data-ops-menu]')) menu = null
    }
    // Keys (arrows, Escape → back to the chevron) are handled by the popupMenu action.
    window.addEventListener('pointerdown', onDown, true)
    return () => window.removeEventListener('pointerdown', onDown, true)
  })
</script>

{#snippet badge(n: number, title: string)}
  {#if n > 0}
    {#key n}<span
      class="count-pop absolute -top-1.5 left-[calc(50%+4px)] grid h-4 min-w-4 place-items-center rounded-full bg-badge px-1 text-[10px] leading-none font-semibold text-on-badge tabular-nums ring-2 ring-surface-0"
      {title}>{n > 99 ? '99+' : n}</span
    >{/key}
  {/if}
{/snippet}

{#snippet item(label: string, onclick: () => void, checked: boolean | null = null, danger = false, title: string | undefined = undefined)}
  <button
    class="flex h-7 w-full items-center gap-2 rounded-[4px] px-2 text-left text-[13px] hover:bg-hover focus-visible:bg-selection focus-visible:text-selection-fg focus-visible:outline-none {danger ? 'text-deleted' : 'text-fg'}"
    role={checked !== null ? 'menuitemradio' : 'menuitem'}
    aria-checked={checked ?? undefined}
    tabindex="-1"
    {title}
    {onclick}
  >
    <span class="grid w-3.5 place-items-center">{#if checked}<Check size={14} class="text-accent" />{/if}</span>
    {label}
  </button>
{/snippet}

<div class="flex items-center gap-1">
  <!-- Fetch -->
  {#if caps.fetch}
    <button
      class="op-btn"
      disabled={busy}
      title={t(labels.fetchTip)}
      aria-label={t(labels.fetch)}
      onclick={() => run('fetch')}
    >
      <span class="relative"><RefreshCw size={18} class={op?.kind === 'fetch' ? 'animate-spin' : ''} /></span>
      <span class="cap">{t(labels.fetchCaption)}</span>
    </button>
  {/if}

  <!-- Pull -->
  <div class="relative flex" data-ops-menu>
    <button
      class="op-btn {modes ? 'rounded-r-none' : ''}"
      disabled={busy || !!stopped}
      title={stopped ? t('op.blocked', { op: t(`op.name.${stopped}`) }) : modes ? (pullMode === 'rebase' ? t('ops.pullRebaseTip') : t('ops.pullMergeTip')) : t(labels.pullTip)}
      onclick={() => run('pull')}
    >
      <span class="relative">
        <ArrowDown size={18} class={op?.kind === 'pull' ? 'animate-bounce' : ''} />
        {@render badge(behind, tn(labels.behindBadge, behind))}
        {#if fresh && behind === 0}
          <span
            class="absolute -top-1.5 left-[calc(50%+4px)] grid h-4 place-items-center rounded-full bg-badge px-1 text-[10px] leading-none font-semibold text-on-badge ring-2 ring-surface-0"
            title={t('ops.incomingTip')} aria-hidden="true">{t('ops.incoming')}</span
          >
        {/if}
      </span>
      <span class="cap">{t(labels.pullCaption)}</span>
      {#if fresh && behind === 0}<span class="sr-only">{t('ops.incomingSr')}</span>{/if}
    </button>
    {#if modes}
      <button
        class="op-chev"
        disabled={busy || !!stopped}
        title={t('ops.pullOptions')}
        aria-label={t('ops.pullOptions')}
        aria-haspopup="menu"
        aria-expanded={menu === 'pull'}
        bind:this={pullChev}
        onclick={() => toggle('pull')}
      >
        <ChevronDown size={12} />
      </button>
      {#if menu === 'pull'}
        <div class="op-menu" in:popT out:fadeT role="menu" aria-label={t('ops.pullOptions')} use:popupMenu={{ trigger: pullChev, onclose: closeMenu }}>
          {@render item(t('ops.pullMergeNow'), () => pullNow('merge'), pullMode === 'merge', false, t('ops.pullModeRemembered'))}
          {@render item(t('ops.pullRebaseNow'), () => pullNow('rebase'), pullMode === 'rebase', false, t('ops.pullModeRemembered'))}
        </div>
      {/if}
    {/if}
  </div>

  <!-- Push (hidden when the VCS has none, e.g. SVN commits go straight to the server) -->
  {#if caps.push}
    <div class="relative flex" data-ops-menu>
      <button class="op-btn rounded-r-none" disabled={busy} title={t('ops.pushTip')} onclick={() => run('push')}>
        <span class="relative">
          <ArrowUp size={18} class={op?.kind === 'push' ? 'animate-bounce' : ''} />
          {@render badge(ahead, tn('ops.ahead', ahead))}
        </span>
        <span class="cap">{t('ops.push')}</span>
      </button>
      <button
        class="op-chev"
        disabled={busy}
        title={t('ops.pushOptions')}
        aria-label={t('ops.pushOptions')}
        aria-haspopup="menu"
        aria-expanded={menu === 'push'}
        bind:this={pushChev}
        onclick={() => toggle('push')}
      >
        <ChevronDown size={12} />
      </button>
      {#if menu === 'push'}
        <div class="op-menu" in:popT out:fadeT role="menu" aria-label={t('ops.pushOptions')} use:popupMenu={{ trigger: pushChev, onclose: closeMenu }}>
          {@render item(t('ops.push'), () => run('push'))}
          {#if canSynchronize(repo)}{@render item(t('ops.sync'), sync, null, false, t('ops.syncTip'))}{/if}
          {@render item(t('ops.pushForce'), forcePush, null, true)}
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .count-pop {
    animation: sh-pop var(--dur) var(--ease-out);
  }
  .op-btn {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    min-width: 48px;
    height: 44px;
    padding: 0 4px;
    border-radius: 6px;
    color: var(--text);
  }
  .op-btn:hover:not(:disabled),
  .op-chev:hover:not(:disabled) {
    background: var(--hover);
  }
  .op-btn:active:not(:disabled),
  .op-chev:active:not(:disabled) {
    background: var(--surface-3);
  }
  .op-btn:disabled,
  .op-chev:disabled {
    opacity: 0.4;
  }
  .op-btn.rounded-r-none {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }
  .op-btn .cap {
    white-space: nowrap;
    font-size: var(--fs-meta);
    line-height: 12px;
    color: var(--text-muted);
  }
  .op-btn:hover:not(:disabled) .cap {
    color: var(--text);
  }
  .op-chev {
    display: grid;
    place-items: center;
    width: 16px;
    height: 44px;
    border-radius: 0 6px 6px 0;
    color: var(--text-muted);
  }
  .op-chev[aria-expanded='true'] {
    background: var(--hover);
    color: var(--text);
  }
  .op-menu {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 50;
    min-width: 210px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface-1);
    box-shadow: var(--shadow-pop);
  }
</style>
