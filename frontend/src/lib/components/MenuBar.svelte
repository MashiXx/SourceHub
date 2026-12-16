<script lang="ts">
  // VS Code–style menu bar: click opens, hover switches while open, Escape / outside click closes,
  // arrow keys navigate, Alt (or F10) alone focuses the bar, Alt+F/E/V/R/W/H open a menu.
  // Highlight follows real DOM focus (roving tabindex on the bar, focused items in dropdowns);
  // Escape steps back: submenu → menu → bar item → the element that had focus before.
  import { onMount, tick } from 'svelte'
  import { api } from '../api'
  import { editTarget, menus, rememberFocus, resolve, host, type MenuContext, type ResolvedItem } from '../commands'
  import { rovingStep } from '../a11y/roving'
  import { focusAdjacent } from '../a11y/menu'
  import { dialog } from '../dialogs.svelte'
  import { t } from '../i18n/index.svelte'
  import { isMac } from '../platform'
  import { openPath } from '../state.svelte'
  import MenuDropdown from './MenuDropdown.svelte'

  let openIdx = $state<number | null>(null)
  let path = $state<number[]>([])
  /** Keyboard focus on a top-level button while no menu is open (after Alt). */
  let barFocus = $state<number | null>(null)
  let recent = $state<{ name: string; path: string }[]>([])
  let root = $state<HTMLElement>()
  let tops = $state<HTMLButtonElement[]>([])
  let altArmed = false
  /** Bar item that is in the tab order (roving tabindex). */
  const roving = $derived(barFocus ?? openIdx ?? 0)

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
    return rovingStep(list.length, from, dir, (i) => selectable(list[i]))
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

  /** Records the element to return focus to — unless focus is already inside the bar (keep the original). */
  function remember() {
    if (!root?.contains(document.activeElement)) rememberFocus()
  }

  function openMenu(i: number, keyboard: boolean) {
    if (openIdx === null) {
      remember()
      loadRecent()
    }
    barFocus = null
    openIdx = i
    path = []
    if (keyboard) path = [first(resolve(menus[i].items(ctx), ctx))]
  }

  /** Closes everything; `restore` returns focus to the element focused before the menu bar took it. */
  function close(restore = true) {
    const wasActive = openIdx !== null || barFocus !== null
    openIdx = null
    path = []
    barFocus = null
    if (restore && wasActive) restoreFocus()
  }

  function restoreFocus() {
    const el = editTarget.el as HTMLElement | null
    if (el && el.isConnected && el !== document.body && !root?.contains(el)) el.focus({ preventScroll: true })
    else if (root?.contains(document.activeElement)) (document.activeElement as HTMLElement).blur()
  }

  /** Closes the open dropdown but keeps keyboard focus on its bar item. */
  function backToBar() {
    const i = openIdx
    openIdx = null
    path = []
    barFocus = i
  }

  // Move real DOM focus to whatever the keyboard model highlights.
  $effect(() => {
    const oi = openIdx
    const p = path
    const bf = barFocus
    void tick().then(() => {
      if (!root) return
      if (oi !== null) {
        // Deepest highlighted item; otherwise the open bar item itself.
        let k = p.length
        while (k > 0 && (p[k - 1] ?? -1) < 0) k--
        const el = k > 0 ? root.querySelector<HTMLElement>(`[data-menu-path="${p.slice(0, k).join('.')}"]`) : null
        ;(el ?? tops[oi])?.focus({ preventScroll: true })
      } else if (bf !== null) tops[bf]?.focus({ preventScroll: true })
    })
  })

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
        else backToBar()
        break
      case 'Tab': {
        // Leave the bar as if Tab / Shift+Tab had been pressed on it: the next / previous control
        // in the window, not the element that had focus before the menu (that is Escape's job).
        const moved = root ? focusAdjacent(root, e.shiftKey) : false
        close(!moved)
        break
      }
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
      case 'Home':
        barFocus = 0
        break
      case 'End':
        barFocus = n - 1
        break
      case 'ArrowDown':
      case 'ArrowUp':
      case 'Enter':
      case ' ':
        openMenu(barFocus!, true)
        break
      default:
        close()
    }
  }

  const modal = () => !!dialog.current || host.modalOpen()

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Alt') {
      // macOS: Option types characters; there are no Alt access keys (menus are mouse / Tab driven).
      altArmed = !isMac() && !e.ctrlKey && !e.shiftKey && !e.metaKey && !e.repeat
      return
    }
    altArmed = false
    if (modal()) {
      if (openIdx !== null || barFocus !== null) close(false)
      return
    }
    // F10 alone (Windows convention) toggles keyboard focus on the bar like a lone Alt.
    // Shift+F10 stays the context-menu key.
    if (e.key === 'F10' && !e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
      e.preventDefault()
      e.stopPropagation()
      if (openIdx !== null || barFocus !== null) close()
      else {
        remember()
        barFocus = 0
      }
      return
    }
    // Alt+F/E/V/R/W/H (by physical key so it works with any layout/IME).
    if (!isMac() && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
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
    // Tab from the bar (no menu open) leaves it the normal way.
    if (e.key === 'Tab' && openIdx === null) {
      barFocus = null
      return
    }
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
      remember()
      barFocus = 0
    }
  }

  function onPointerDown(e: PointerEvent) {
    altArmed = false
    if (openIdx === null && barFocus === null) return
    // The click moves focus itself.
    if (!root?.contains(e.target as Node)) close(false)
  }

  /** Tab into the bar: behave like Alt (keyboard focus on that item). */
  function onTopFocus(e: FocusEvent, i: number) {
    if (openIdx !== null || barFocus !== null) return
    const from = e.relatedTarget as Element | null
    editTarget.el = from && !root?.contains(from) ? from : null
    editTarget.selection = ''
    barFocus = i
  }

  /** Focus left the bar and its menus (Tab away, click elsewhere): drop the keyboard state. */
  function onFocusOut(e: FocusEvent) {
    const to = e.relatedTarget as Node | null
    // No target: the focused item was removed (menu closed/re-rendered) — outside clicks and window blur are handled elsewhere.
    if (!to || root?.contains(to)) return
    if (openIdx !== null || barFocus !== null) close(false)
  }

  $effect(() => {
    const opts = { capture: true }
    window.addEventListener('keydown', onKeyDown, opts)
    window.addEventListener('keyup', onKeyUp, opts)
    window.addEventListener('pointerdown', onPointerDown, opts)
    const onBlur = () => close(false)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onKeyDown, opts)
      window.removeEventListener('keyup', onKeyUp, opts)
      window.removeEventListener('pointerdown', onPointerDown, opts)
      window.removeEventListener('blur', onBlur)
    }
  })
</script>

<div
  bind:this={root}
  class="flex h-full items-center"
  role="menubar"
  aria-label={t('titlebar.menu')}
  aria-orientation="horizontal"
  tabindex="-1"
  onfocusout={onFocusOut}
>
  {#each menus as m, i (m.id)}
    <div class="relative" role="none">
      <button
        type="button"
        bind:this={tops[i]}
        id="sh-menubar-{m.id}"
        class="top {openIdx === i ? 'open' : ''} {barFocus === i ? 'focus' : ''}"
        style="--wails-draggable:no-drag"
        role="menuitem"
        aria-haspopup="menu"
        aria-expanded={openIdx === i}
        aria-keyshortcuts={isMac() ? undefined : `Alt+${m.accessKey.toUpperCase()}`}
        tabindex={roving === i ? 0 : -1}
        onfocus={(e) => onTopFocus(e, i)}
        onmousedown={(e) => {
          // Clicking the bar remembers the element to return to, without moving focus first.
          e.preventDefault()
        }}
        onclick={() => (openIdx === i ? close() : openMenu(i, false))}
        onmouseenter={() => openIdx !== null && openIdx !== i && openMenu(i, false)}
      >
        {t(m.labelKey)}
      </button>
      {#if openIdx === i}
        <MenuDropdown {items} {path} labelledby="sh-menubar-{m.id}" onhover={(p) => (path = p)} onactivate={activate} />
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
    outline: none; /* replaced by the .focus / :focus-visible ring below */
  }
  .top:focus-visible {
    box-shadow: inset 0 0 0 2px var(--focus-ring, var(--accent));
  }
  .top:hover {
    background: color-mix(in srgb, var(--text) 7%, transparent);
  }
  .top.open {
    background: color-mix(in srgb, var(--text) 11%, transparent);
  }
  .top.focus {
    background: color-mix(in srgb, var(--text) 7%, transparent);
    box-shadow: inset 0 0 0 2px var(--focus-ring);
  }
</style>
