<script lang="ts">
  import { ArrowDown, GitBranch, Plus, X } from '@lucide/svelte'
  import { closeTab, openFolderDialog, ui } from '../state.svelte'
  import type { RepoInfo } from '../api'
  import { t as tr } from '../i18n/index.svelte'
  import { tabDomIds, tabKeyTarget } from '../tabs'
  import { tick } from 'svelte'
  import { growT } from '../motion'
  import { incoming } from '../remote-watch.svelte'

  function branchLabel(id: string): { text: string; kind: 'branch' | 'detached' | 'empty' | 'none' } {
    const s = ui.status[id]
    if (!s) return { text: '', kind: 'none' }
    if (s.noCommits) return { text: s.branch ? `${s.branch} · ${tr('tabs.noCommits')}` : tr('tabs.noCommits'), kind: 'empty' }
    if (s.detached || !s.branch) return { text: s.headShort || 'HEAD', kind: 'detached' }
    return { text: s.branch, kind: 'branch' }
  }

  let list = $state<HTMLDivElement>()

  /** Roving tabs: arrows/Home/End select and focus another tab; Delete closes the focused one. */
  async function onTabKey(e: KeyboardEvent, t: RepoInfo) {
    if (e.target !== e.currentTarget) return // keys on the close button
    const i = ui.tabs.findIndex((x) => x.id === t.id)
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      ui.activeId = t.id
      return
    }
    if (e.key === 'Delete') {
      e.preventDefault()
      closeTab(t.id)
      await tick()
      focusTab(ui.activeId)
      return
    }
    const next = tabKeyTarget(e.key, ui.tabs.length, i)
    if (next === null) return
    e.preventDefault()
    ui.activeId = ui.tabs[next].id
    focusTab(ui.activeId)
  }

  function focusTab(id: string | null) {
    if (!id) return
    const el = list?.querySelector<HTMLElement>(`#${tabDomIds(id).tab}`)
    el?.focus()
    el?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }

  function aux(e: MouseEvent, t: RepoInfo) {
    if (e.button === 1) {
      e.preventDefault()
      closeTab(t.id)
    }
  }
</script>

<div class="tabbar relative flex h-[34px] shrink-0 items-stretch bg-chrome">
  <div class="absolute inset-x-0 bottom-0 h-px bg-line"></div>
  <div
    class="flex min-w-0 items-stretch overflow-x-auto overflow-y-hidden"
    role="tablist"
    aria-label={tr('tabs.listAria')}
    aria-orientation="horizontal"
    bind:this={list}
  >
    {#each ui.tabs as t (t.id)}
      {@const active = t.id === ui.activeId}
      {@const b = branchLabel(t.id)}
      {@const ids = tabDomIds(t.id)}
      <div
        in:growT
        class="group relative flex max-w-[260px] min-w-[120px] shrink-0 cursor-default items-center gap-1.5 pr-1 pl-3 {active
          ? 'tab-on z-10 bg-surface-0 text-fg'
          : 'tab-off text-muted hover:bg-hover hover:text-fg'}"
        role="tab"
        id={ids.tab}
        tabindex={active || (!ui.activeId && t === ui.tabs[0]) ? 0 : -1}
        aria-selected={active}
        aria-controls={ids.panel}
        aria-label={[t.name, (t.kind || 'git').toUpperCase(), b.text, incoming[t.id] ? tr('tabs.incoming') : ''].filter(Boolean).join(', ')}
        title={t.root}
        onclick={() => (ui.activeId = t.id)}
        onkeydown={(e) => onTabKey(e, t)}
        onmousedown={(e) => e.button === 1 && e.preventDefault()}
        onauxclick={(e) => aux(e, t)}
      >
        {#if active}<div class="absolute inset-x-0 top-0 h-0.5 bg-accent"></div>{/if}
        <span class="max-w-[140px] shrink-0 truncate font-medium {active ? 'text-fg' : ''}">{t.name}</span>
        <span class="kind-badge" aria-hidden="true">{t.kind || 'git'}</span>
        {#if b.kind !== 'none'}
          <span
            class="flex min-w-0 items-center gap-1 text-[12px] text-muted {b.kind === 'detached' ? 'font-mono' : ''} {b.kind ===
            'empty'
              ? 'italic'
              : ''}"
          >
            <GitBranch size={12} class="shrink-0" />
            <span class="truncate">{b.text}</span>
          </span>
        {/if}
        {#if incoming[t.id]}
          <span class="incoming-dot flex shrink-0 items-center text-added" data-incoming title={tr('tabs.incoming')}>
            <ArrowDown size={12} strokeWidth={3} aria-hidden="true" />
            <span class="sr-only">{tr('tabs.incoming')}</span>
          </span>
        {/if}
        <button
          class="ml-auto grid size-5 shrink-0 place-items-center rounded text-muted hover:bg-surface-3 hover:text-fg {active
            ? ''
            : 'invisible group-hover:visible'}"
          title={tr('tabs.close')}
          aria-label={tr('tabs.closeNamed', { name: t.name })}
          tabindex="-1"
          onclick={(e) => {
            e.stopPropagation()
            closeTab(t.id)
          }}
        >
          <X size={13} />
        </button>
      </div>
    {/each}
  </div>
  <button
    class="relative z-10 my-1 ml-1 grid w-7 shrink-0 place-items-center rounded-md text-muted hover:bg-hover hover:text-fg"
    title={tr('tabs.openFolder')}
    aria-label={tr('tabs.openFolderAria')}
    onclick={openFolderDialog}
  >
    <Plus size={16} />
  </button>
  <div class="flex-1"></div>
</div>

<style>
  .tabbar :global(::-webkit-scrollbar) {
    height: 0;
  }
  /* Tabs sit on the chrome band; the active one takes the toolbar surface and joins it (no bottom line). */
  .tab-on {
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
    margin: 0 -1px;
  }
  .tab-on::after {
    content: '';
    position: absolute;
    inset: auto 0 0 0;
    height: 1px;
    background: var(--surface-0);
  }
  .tab-off + .tab-off::before {
    content: '';
    position: absolute;
    left: 0;
    top: 9px;
    bottom: 9px;
    width: 1px;
    background: var(--border);
  }
  .kind-badge {
    flex-shrink: 0;
    height: 16px;
    padding: 0 4px;
    border-radius: 4px;
    font-size: 10px;
    line-height: 14px;
    font-weight: 600;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--text-muted);
    background: var(--chip-bg);
    border: 1px solid var(--chip-border);
  }
</style>
