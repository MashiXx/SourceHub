<script lang="ts">
  // VS Code–style menu bar: click opens, hover switches while open, Escape / outside click closes,
  // arrow keys navigate, Alt alone focuses the bar, Alt+F/E/V/R/W/H open a menu.
  import { onMount } from 'svelte'
  import { api } from '../api'
  import { menus, rememberFocus, resolve, host, type MenuContext, type ResolvedItem } from '../commands'
  import { dialog } from '../dialogs.svelte'
  import { t } from '../i18n/index.svelte'
  import { openPath } from '../state.svelte'
  import MenuDropdown from './MenuDropdown.svelte'

  let openIdx = $state<number | null>(null)
  let path = $state<number[]>([])
  /** Keyboard focus on a top-level button while no menu is open (after Alt). */
  let barFocus = $state<number | null>(null)
  let recent = $state<{ name: string; path: string }[]>([])
  let root = $state<HTMLElement>()
  let altArmed = false

  const ctx: MenuContext = {
    get recent() {
      return recent
    },
    openRecent: (p) => openPath(p),
  }

  const items = $derived<ResolvedItem[]>(openIdx === null ? [] : resolve(menus[openIdx].items(ctx), ctx))

  function loadRecent() {
    api
      .recentRepos()
      .then((r) => (recent = (r ?? []).slice(0, 12).map((x) => ({ name: x.name, path: x.path }))))
      .catch(() => {})
  }
  onMount(loadRecent)

  const selectable = (it: ResolvedItem | undefined) => !!it && it.type !== 'sep' && it.enabled

  function step(list: ResolvedItem[], from: number, dir: 1 | -1): number {
    const n = list.length
    for (let k = 1; k <= n; k++) {
      const i = (((from < 0 ? (dir > 0 ? -1 : 0) : from) + dir * k) % n + n) % n
      if (selectable(list[i])) return i
    }
    return -1
  }
  const first = (list: ResolvedItem[]) => step(list, -1, 1)
  const last = (list: ResolvedItem[]) => step(list, 0, -1)

  /** The item list shown at `depth` for the current path. */
  function listAt(depth: number): ResolvedItem[] {
    let list = items
    for (let d = 0; d < depth; d++) {
      const it = list[path[d]]
      if (!it || it.type !== 'sub') return []
      list = it.items
    }
    return list
  }

  function openMenu(i: number, keyboard: boolean) {
    if (openIdx === null) {
      rememberFocus()
      loadRecent()
    }
    barFocus = null
    openIdx = i
    path = []
    if (keyboard) path = [first(resolve(menus[i].items(ctx), ctx))]
  }

  function close() {
    openIdx = null
    path = []
    barFocus = null
  }

  function activate(p: number[]) {
    let list = items
    for (let d = 0; d < p.length; d++) {
      const it = list[p[d]]
      if (!selectable(it)) return
      if (it.type === 'sub') {
        if (d === p.length - 1) {
          path = [...p, first(it.items)]
          return
        }
        list = it.items
      } else if (it.type === 'item') {
        close()
        it.run()
        return
      }
    }
  }

  const NAV = new Set(['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Enter', ' ', 'Escape', 'Home', 'End', 'Tab'])

  function navOpen(e: KeyboardEvent) {
    const D = Math.max(path.length - 1, 0)
    const list = listAt(D)
    const cur = path[D] ?? -1
    const set = (i: number) => (path = [...path.slice(0, D), i])
    const n = menus.length
    switch (e.key) {
      case 'ArrowDown':
        set(step(list, cur, 1))
        break
      case 'ArrowUp':
        set(cur < 0 ? last(list) : step(list, cur, -1))
        break
      case 'Home':
        set(first(list))
        break
      case 'End':
        set(last(list))
        break
      case 'ArrowRight': {
        const it = list[cur]
        if (it && it.type === 'sub' && it.enabled) path = [...path.slice(0, D + 1), first(it.items)]
        else openMenu((openIdx! + 1) % n, true)
        break
      }
      case 'ArrowLeft':
        if (D > 0) path = path.slice(0, D)
        else openMenu((openIdx! - 1 + n) % n, true)
        break
      case 'Enter':
      case ' ':
        if (cur >= 0) activate(path.slice(0, D + 1))
        break
      case 'Escape':
        if (D > 0) path = path.slice(0, D)
        else close()
        break
      case 'Tab':
        close()
        break
    }
  }

  function navBar(e: KeyboardEvent) {
    const n = menus.length
    switch (e.key) {
      case 'ArrowRight':
        barFocus = (barFocus! + 1) % n
        break
      case 'ArrowLeft':
        barFocus = (barFocus! - 1 + n) % n
        break
      case 'ArrowDown':
      case 'ArrowUp':
      case 'Enter':
      case ' ':
        openMenu(barFocus!, true)
        break
      default:
        barFocus = null
    }
  }

  const modal = () => !!dialog.current || host.modalOpen()

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Alt') {
      altArmed = !e.ctrlKey && !e.shiftKey && !e.metaKey && !e.repeat
      return
    }
    altArmed = false
    if (modal()) {
      if (openIdx !== null || barFocus !== null) close()
      return
    }
    // Alt+F/E/V/R/W/H (by physical key so it works with any layout/IME).
    if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
      const i = menus.findIndex((m) => e.code === `Key${m.accessKey.toUpperCase()}`)
      if (i >= 0) {
        e.preventDefault()
        e.stopPropagation()
        openMenu(i, true)
        return
      }
    }
    if (openIdx === null && barFocus === null) return
    if (['Shift', 'Control', 'Meta'].includes(e.key)) return
    if (NAV.has(e.key)) {
      e.preventDefault()
      e.stopPropagation()
      if (openIdx !== null) navOpen(e)
      else navBar(e)
      return
    }
    // Any other key (e.g. a shortcut) closes the menu and goes on as usual.
    close()
  }

  function onKeyUp(e: KeyboardEvent) {
    if (e.key !== 'Alt' || !altArmed) return
    altArmed = false
    e.preventDefault()
    if (modal()) return
    if (openIdx !== null || barFocus !== null) close()
    else {
      rememberFocus()
      barFocus = 0
    }
  }

  function onPointerDown(e: PointerEvent) {
    altArmed = false
    if (openIdx === null && barFocus === null) return
    if (!root?.contains(e.target as Node)) close()
  }

  $effect(() => {
    const opts = { capture: true }
    window.addEventListener('keydown', onKeyDown, opts)
    window.addEventListener('keyup', onKeyUp, opts)
    window.addEventListener('pointerdown', onPointerDown, opts)
    window.addEventListener('blur', close)
    return () => {
      window.removeEventListener('keydown', onKeyDown, opts)
      window.removeEventListener('keyup', onKeyUp, opts)
      window.removeEventListener('pointerdown', onPointerDown, opts)
      window.removeEventListener('blur', close)
    }
  })
</script>

<div bind:this={root} class="flex h-full items-center" role="menubar" aria-label={t('titlebar.menu')} tabindex="-1">
  {#each menus as m, i (m.id)}
    <div class="relative">
      <button
        type="button"
        class="top {openIdx === i ? 'open' : ''} {barFocus === i ? 'focus' : ''}"
        style="--wails-draggable:no-drag"
        role="menuitem"
        aria-haspopup="menu"
        aria-expanded={openIdx === i}
        aria-keyshortcuts="Alt+{m.accessKey.toUpperCase()}"
        tabindex="-1"
        onmousedown={(e) => e.preventDefault()}
        onclick={() => (openIdx === i ? close() : openMenu(i, false))}
        onmouseenter={() => openIdx !== null && openIdx !== i && openMenu(i, false)}
      >
        {t(m.labelKey)}
      </button>
      {#if openIdx === i}
        <MenuDropdown {items} {path} onhover={(p) => (path = p)} onactivate={activate} />
      {/if}
    </div>
  {/each}
</div>

<style>
  .top {
    height: 26px;
    padding: 0 8px;
    border-radius: 5px;
    font-size: 13px;
    line-height: 26px;
    color: inherit;
    cursor: default;
    white-space: nowrap;
    outline: none;
  }
  .top:hover {
    background: var(--surface-2);
  }
  .top.open {
    background: var(--surface-3);
  }
  .top.focus {
    background: var(--surface-2);
    box-shadow: inset 0 0 0 1px var(--accent);
  }
</style>
