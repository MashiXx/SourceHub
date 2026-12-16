<script lang="ts">
  // Command palette (Ctrl+Shift+P): fuzzy search over the command registry (enabled commands only,
  // recently used first) and a "Go to branch" list (local + remote branches → checkout).
  import { tick, untrack } from 'svelte'
  import { Search, GitBranch, Clock, LoaderCircle, TriangleAlert } from '@lucide/svelte'
  import { dialogT, fadeT } from '../motion'
  import { api, errText, type Branch } from '../api'
  import { activeRepo } from '../state.svelte'
  import { commandLabel, commands, menus, shortcutKeys, type Command } from '../commands'
  import { highlightSegments, rank } from '../fuzzy'
  import { loadRecent, paletteCommands, saveRecent, touchRecent } from '../palette'
  import { checkoutBranch } from '../ref-actions.svelte'
  import { t, translateError } from '../i18n/index.svelte'
  import { focusTrap } from '../a11y/focus-trap'

  let { mode = 'commands', onclose }: { mode?: 'commands' | 'branches'; onclose: () => void } = $props()

  const uid = $props.id()
  const listId = `${uid}-list`
  const optId = (i: number) => `${uid}-opt-${i}`

  let view = $state<'commands' | 'branches'>(untrack(() => mode))
  let q = $state('')
  let active = $state(0)
  let recent = $state(loadRecent())
  /** The repo the palette was opened on (branch checkout targets it even if the tab changes). */
  const repo = untrack(() => activeRepo())
  let input: HTMLInputElement | undefined = $state()
  let listEl: HTMLUListElement | undefined = $state()

  // ------------------------------------------------------------------ commands view
  interface Entry {
    key: string
    label: string
    section?: string
    keys: string[]
    current?: boolean
    positions: number[]
    run: () => void
  }

  const groupTitle = (c: Command) => {
    const m = menus.find((x) => x.id === c.group)
    return m ? t(m.labelKey) : ''
  }

  const commandEntries = $derived.by((): Entry[] => {
    const list = paletteCommands(commands)
    const ranked = rank(list, q, commandLabel, (c) => recent.indexOf(c.id))
    const empty = q.trim() === ''
    return ranked.map((r) => ({
      key: r.item.id,
      label: commandLabel(r.item),
      section: empty ? (recent.includes(r.item.id) ? t('palette.recent') : t('palette.commands')) : groupTitle(r.item),
      keys: shortcutKeys(r.item.shortcut),
      positions: r.positions,
      run: () => runCommand(r.item),
    }))
  })

  // ------------------------------------------------------------------ branches view
  let branches = $state<Branch[] | null>(null)
  let branchError = $state('')

  async function loadBranches() {
    if (!repo) {
      branches = []
      return
    }
    try {
      branches = await api.branches(repo.id)
    } catch (e) {
      branchError = translateError(errText(e))
    }
  }
  $effect(() => {
    if (view === 'branches' && branches === null && !branchError) void untrack(loadBranches)
  })

  const branchEntries = $derived.by((): Entry[] => {
    const list = (branches ?? []).filter((b) => !b.tag && !b.name.endsWith('/HEAD'))
    // Local branches first (current one at the top), then remote-tracking ones.
    const sorted = [...list].sort((a, b) => Number(a.remote) - Number(b.remote) || Number(b.current) - Number(a.current))
    const empty = q.trim() === ''
    return rank(sorted, q, (b) => b.name).map((r) => ({
      key: (r.item.remote ? 'r:' : 'l:') + r.item.name,
      label: r.item.name,
      section: empty ? t(r.item.remote ? 'palette.branchRemote' : 'palette.branchLocal') : undefined,
      keys: [],
      current: r.item.current,
      positions: r.positions,
      run: () => {
        onclose()
        if (repo && !r.item.current) void checkoutBranch(repo, r.item)
      },
    }))
  })

  const entries = $derived(view === 'commands' ? commandEntries : branchEntries)

  // The highlighted row follows the result list; typing resets it to the top.
  $effect(() => {
    void q
    void view
    active = 0
  })
  $effect(() => {
    const n = entries.length
    if (active >= n) active = Math.max(0, n - 1)
  })
  $effect(() => {
    const i = active
    void entries
    void tick().then(() => listEl?.querySelector<HTMLElement>(`#${CSS.escape(optId(i))}`)?.scrollIntoView({ block: 'nearest' }))
  })

  function runCommand(c: Command) {
    if (c.id === 'palette.gotoBranch') {
      // Switch lists inside the open palette instead of closing and reopening it.
      view = 'branches'
      q = ''
      void tick().then(() => input?.focus())
      return
    }
    recent = touchRecent(recent, c.id)
    saveRecent(recent)
    onclose()
    // Run after the palette is gone so the command's own dialog takes focus cleanly.
    void tick().then(() => c.run())
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onclose()
    }
  }

  function inputKey(e: KeyboardEvent) {
    const n = entries.length
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (n) active = (active + 1) % n
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (n) active = (active - 1 + n) % n
    } else if (e.key === 'PageDown') {
      e.preventDefault()
      if (n) active = Math.min(n - 1, active + 8)
    } else if (e.key === 'PageUp') {
      e.preventDefault()
      if (n) active = Math.max(0, active - 8)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      entries[active]?.run()
    }
  }
</script>

<svelte:window onkeydown={key} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="fixed inset-0 z-50 flex justify-center bg-scrim pt-[12vh]" in:fadeT|global onclick={onclose} data-palette>
  <div
    in:dialogT|global
    class="flex h-fit max-h-[min(460px,72vh)] w-[580px] max-w-[92vw] flex-col overflow-hidden rounded-xl border border-line bg-raised shadow-dialog"
    onclick={(e) => e.stopPropagation()}
    role="dialog"
    tabindex="-1"
    aria-modal="true"
    aria-label={t(view === 'commands' ? 'palette.title' : 'palette.branchTitle')}
    use:focusTrap={{ initial: '[data-palette-input]' }}
  >
    <div class="shrink-0 border-b border-line p-2">
     <div class="field flex h-10 items-center gap-2 rounded-lg bg-surface-1 px-3">
      {#if view === 'branches'}<GitBranch size={15} class="shrink-0 text-muted" />{:else}<Search size={15} class="shrink-0 text-muted" />{/if}
      <input
        bind:this={input}
        data-palette-input
        class="h-full min-w-0 flex-1 bg-transparent text-[14px] text-fg placeholder:text-muted"
        role="combobox"
        aria-expanded="true"
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={entries.length ? optId(active) : undefined}
        aria-label={t(view === 'commands' ? 'palette.placeholder' : 'palette.branchPlaceholder')}
        placeholder={t(view === 'commands' ? 'palette.placeholder' : 'palette.branchPlaceholder')}
        spellcheck="false"
        autocomplete="off"
        bind:value={q}
        onkeydown={inputKey}
      />
     </div>
    </div>

    <ul bind:this={listEl} id={listId} role="listbox" aria-label={t('palette.results')} class="min-h-0 flex-1 overflow-y-auto p-2">
      {#each entries as en, i (en.key)}
        {#if en.section && (i === 0 || entries[i - 1].section !== en.section) && q.trim() === ''}
          <li role="presentation" class="section-header px-2 pt-2 pb-1">{en.section}</li>
        {/if}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <li
          id={optId(i)}
          role="option"
          aria-selected={i === active}
          class="flex h-8 cursor-pointer items-center gap-2.5 rounded-md px-2 {i === active ? 'bg-hover' : ''}"
          onmousemove={() => (active = i)}
          onmousedown={(e) => e.preventDefault()}
          onclick={() => en.run()}
        >
          {#if view === 'commands' && recent.includes(en.key) && q.trim() === ''}
            <Clock size={13} class="shrink-0 text-muted" aria-hidden="true" />
          {:else if view === 'branches'}
            <GitBranch size={13} class="shrink-0 text-muted" aria-hidden="true" />
          {:else}
            <span class="w-[13px] shrink-0"></span>
          {/if}
          <span class="min-w-0 flex-1 truncate">
            {#each highlightSegments(en.label, en.positions) as seg, k (k)}{#if seg.hit}<mark>{seg.text}</mark>{:else}{seg.text}{/if}{/each}
          </span>
          {#if en.current}
            <span class="shrink-0 rounded bg-surface-3 px-1.5 text-[12px] text-muted">{t('palette.current')}</span>
          {:else if q.trim() !== '' && en.section}
            <span class="shrink-0 text-[12px] text-muted">{en.section}</span>
          {/if}
          {#if en.keys.length}
            <span class="flex shrink-0 items-center gap-1" aria-hidden="true">
              {#each en.keys as k, ki (ki)}<kbd>{k}</kbd>{/each}
            </span>
          {/if}
        </li>
      {/each}
    </ul>

    {#if view === 'branches' && branches === null && !branchError}
      <div class="flex items-center justify-center gap-2 py-8 text-muted" role="status"><LoaderCircle size={14} class="animate-spin" />{t('palette.branchLoading')}</div>
    {:else if view === 'branches' && branchError}
      <div class="flex items-center justify-center gap-2 px-4 py-8 text-deleted" role="alert"><TriangleAlert size={14} />{t('palette.branchFailed')}: {branchError}</div>
    {:else if !entries.length}
      <div class="py-8 text-center text-muted" role="status">{t(view === 'commands' ? 'palette.empty' : 'palette.branchEmpty')}</div>
    {/if}

    <div class="flex h-8 shrink-0 items-center border-t border-line px-3.5 text-[12px] text-muted" aria-hidden="true">{t('palette.hint')}</div>
  </div>
</div>

<style>
  /* Search field: an inset 2px focus ring on the field (inside the dialog's padding), never a
   * rectangle on the bare input touching the dialog border. */
  .field {
    box-shadow: inset 0 0 0 1px var(--border);
  }
  .field:has(input:focus-visible) {
    box-shadow: inset 0 0 0 2px var(--focus-ring);
    /* box-shadow is dropped in Windows High Contrast; a transparent outline becomes visible there. */
    outline: 2px solid transparent;
    outline-offset: -2px;
  }
  .field input:focus-visible {
    outline: none;
  }
  mark {
    background: transparent;
    color: var(--accent);
    font-weight: 600;
  }
  kbd {
    display: inline-grid;
    place-items: center;
    min-width: 20px;
    height: 20px;
    padding: 0 6px;
    border-radius: 4px;
    border: 1px solid var(--border);
    border-bottom-width: 2px;
    background: var(--surface-2);
    font-family: var(--font-sans);
    font-size: 12px;
    font-weight: 500;
    color: var(--text);
    line-height: 1;
  }
</style>
