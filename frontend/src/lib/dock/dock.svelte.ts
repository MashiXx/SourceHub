// The dock controller: one app-wide dockview (spec §5.4), driven through a small structural
// interface so it can be tested with a fake. Owns the hidden-panel spots, restore/reset/presets,
// show/hide, F6 focus cycling and "Move panel to…". DockHost.svelte creates the dockview and
// attaches it; menus and commands talk to the `dock` singleton.
import type { SerializedDockview } from 'dockview-core'
import { DEFAULT_SIZE, LAYOUT_VERSION, PANEL_IDS, PANEL_MIN, PRESETS, isPanelId, parseLayout, validateLayout, type Direction, type DockSize, type HiddenSpot, type PanelId, type PresetName, type SavedLayout } from './layouts'

// ---------------------------------------------------------------- the dockview surface used

export interface DockGroupLike {
  readonly id: string
  readonly panels: DockPanelLike[]
  readonly activePanel: DockPanelLike | undefined
  readonly element: HTMLElement
  readonly api: { readonly width: number; readonly height: number; setSize(o: { width?: number; height?: number }): void }
}
export interface DockPanelLike {
  readonly id: string
  readonly group: DockGroupLike
  readonly api: {
    readonly isVisible: boolean
    isMaximized(): boolean
    setActive(): void
    setTitle(title: string): void
    moveTo(o: { group?: DockGroupLike; position?: 'top' | 'bottom' | 'left' | 'right' | 'center' }): void
  }
}
type AddPosition = { referencePanel: string; direction: Direction } | { referenceGroup: string; direction: 'within' } | { direction: Exclude<Direction, 'within'> }
export interface DockApiLike {
  readonly width: number
  readonly height: number
  readonly panels: DockPanelLike[]
  readonly groups: DockGroupLike[]
  readonly activeGroup: DockGroupLike | undefined
  fromJSON(data: SerializedDockview): void
  toJSON(): SerializedDockview
  clear(): void
  addPanel(o: { id: string; component: string; title: string; position?: AddPosition; inactive?: boolean; minimumWidth?: number; minimumHeight?: number }): DockPanelLike
  removePanel(p: DockPanelLike): void
  getPanel(id: string): DockPanelLike | undefined
  getGroup(id: string): DockGroupLike | undefined
  maximizeGroup(panel: DockPanelLike): void
  hasMaximizedGroup(): boolean
  exitMaximizedGroup(): void
}

export interface DockHooks {
  /** Translated panel title. */
  title(id: PanelId): string
  /** Moves keyboard focus into a panel (its first focusable element, else the panel landmark). */
  focusPanel(id: PanelId): void
  /** A light notice (e.g. 'layout_reset' when a stored layout could not be used). */
  notify(code: 'layout_reset'): void
  /** Called after every change made through the controller (and by DockHost after user drags). */
  changed(): void
  /**
   * A layout was loaded (`preset`: a preset — Classic for nothing stored / a fallback, or one the
   * user picked); the host applies its rules (projects panel only in list navigation).
   */
  loaded(preset: boolean): void
}

/** dockview's drop positions for our side names. */
const MOVE: Record<Direction, 'top' | 'bottom' | 'left' | 'right' | 'center'> = { left: 'left', right: 'right', above: 'top', below: 'bottom', within: 'center' }

type GridNode = { type: 'leaf' | 'branch'; data: unknown; size?: number }

/**
 * Finds the grid leaf of group `gid`: its parent branch's children, its index there, the branch
 * orientation and whether that branch is the grid root.
 */
function locate(root: GridNode, gid: string, horizontal: boolean, top = true): { siblings: GridNode[]; index: number; horizontal: boolean; top: boolean } | null {
  if (root.type !== 'branch') return null
  const kids = root.data as GridNode[]
  for (let i = 0; i < kids.length; i++) {
    const k = kids[i]
    if (k.type === 'leaf' && (k.data as { id: string }).id === gid) return { siblings: kids, index: i, horizontal, top }
    if (k.type === 'branch') {
      const r = locate(k, gid, !horizontal, false)
      if (r) return r
    }
  }
  return null
}

function firstView(n: GridNode): string | undefined {
  if (n.type === 'leaf') {
    const d = n.data as { views: string[]; activeView?: string }
    return d.activeView ?? d.views[0]
  }
  for (const k of n.data as GridNode[]) {
    const v = firstView(k)
    if (v) return v
  }
  return undefined
}

export function createDock() {
  let api: DockApiLike | null = null
  let hooks: DockHooks = { title: (id) => id, focusPanel: () => {}, notify: () => {}, changed: () => {}, loaded: () => {} }
  let hidden: Partial<Record<PanelId, HiddenSpot>> = {}
  /** Removals made by the controller itself (others — dockview's own close — are recorded as hidden). */
  let removing = 0
  /** Every panel's spot as of the last layout change: where a panel closed by dockview itself goes back to. */
  let lastSpots: Partial<Record<PanelId, HiddenSpot>> = {}

  /**
   * Called on every layout change — per mousemove while a splitter is dragged — so it serializes the
   * dock once and shares that with noteChange.
   */
  function rememberSpots() {
    if (!api) return
    const ps = api.panels.filter((p) => isPanelId(p.id))
    const json = api.toJSON()
    noteChange(json)
    for (const p of ps) lastSpots[p.id as PanelId] = spotOf(p, json)
  }

  /**
   * Set while the controller itself changes what is on screen — loading a layout, maximizing or
   * restoring a group: the panels coming up fire visibility changes that are not a user's tab click,
   * so the repo's view must not follow them (DockHost checks it).
   */
  let quiet = 0
  /** Set while a layout is being loaded (restore / preset, including the host's `loaded` rules). */
  let loading = 0
  /**
   * The arrangement (groups and their tabs, no sizes) of the layout named by `state.active` as it
   * was loaded: once the user changes it the layout is no longer "that preset / saved layout".
   */
  let loadedShape: string | null = null

  /** The arrangement of the dock: the grid's groups and their tabs, without sizes or the active tab. */
  function shape(json?: SerializedDockview): string {
    if (!api) return ''
    const j = json ?? api.toJSON()
    const walk = (n: GridNode): string =>
      n.type === 'leaf' ? `(${(n.data as { views: string[] }).views.join(',')})` : `[${(n.data as GridNode[]).map(walk).join('|')}]`
    return `${j.grid.orientation}${walk(j.grid.root as GridNode)}`
  }

  /** The named layout in use matches the dock again (after a load or a save). */
  function adopt() {
    loadedShape = state.active ? shape() : null
  }

  /**
   * After a change by the user (a drag, a panel shown / hidden / moved): when the arrangement is no
   * longer the loaded one, the layout is not named after that preset / saved layout any more.
   * Resizing, switching tabs and maximizing keep the name.
   */
  function noteChange(json?: SerializedDockview) {
    if (loading || quiet || !api || state.active === null) return
    if (shape(json) !== loadedShape) {
      state.active = null
      loadedShape = null
    }
  }

  /**
   * Reactive mirror for menus/panels: which panels are in the layout, which are on screen, and the
   * layout last loaded ('preset:<name>' / 'saved:<name>', null when unknown) for View ▸ Layout.
   */
  const state = $state({ visible: {} as Partial<Record<PanelId, boolean>>, onScreen: {} as Partial<Record<PanelId, boolean>>, version: 0, active: null as string | null })

  function sync() {
    const vis: Partial<Record<PanelId, boolean>> = {}
    const on: Partial<Record<PanelId, boolean>> = {}
    for (const p of api?.panels ?? []) {
      if (!isPanelId(p.id)) continue
      vis[p.id] = true
      on[p.id] = p.api.isVisible
    }
    state.visible = vis
    state.onScreen = on
    state.version++
  }

  function size(): DockSize {
    return api && api.width > 0 && api.height > 0 ? { width: api.width, height: api.height } : DEFAULT_SIZE
  }

  function titles() {
    for (const p of api?.panels ?? []) if (isPanelId(p.id)) p.api.setTitle(hooks.title(p.id))
  }

  /** Loads a valid layout into dockview; false when dockview refuses it. */
  function load(l: SavedLayout): boolean {
    if (!api) return false
    exitMaximizedQuietly()
    // The panels coming up are the layout's, not tab clicks: the repo's view must not follow them.
    quiet++
    try {
      removing++
      api.fromJSON(l.dock)
    } catch {
      try {
        api.clear()
      } catch {
        /* nothing to clear */
      }
      return false
    } finally {
      removing--
      quiet--
    }
    hidden = {}
    lastSpots = {}
    for (const id of PANEL_IDS) if (!api.getPanel(id)) hidden[id] = l.hidden[id] ?? {}
    titles()
    return true
  }

  /**
   * Applies a stored layout: a SavedLayout, its JSON text, or null/'' (nothing stored yet → Classic).
   * Anything that can't be used (malformed JSON, unknown panel, wrong version, refused by dockview)
   * gives Classic and a light notice — never an empty window.
   */
  function restore(saved: SavedLayout | string | null | undefined, opts: { name?: string } = {}): void {
    const fresh = saved === null || saved === undefined || saved === ''
    const l = fresh ? null : typeof saved === 'string' ? parseLayout(saved) : validateLayout(saved)
    loading++
    let ok = false
    try {
      ok = !!l && load(l)
      if (!ok) {
        load(PRESETS.classic(size()))
        if (!fresh) hooks.notify('layout_reset')
      }
      state.active = ok ? (opts.name ?? l!.name ?? null) : 'preset:classic'
      sync()
      hooks.loaded(!ok)
    } finally {
      loading--
    }
    adopt()
    hooks.changed()
  }

  function current(): SavedLayout {
    return { version: LAYOUT_VERSION, dock: api ? api.toJSON() : PRESETS.classic().dock, hidden: { ...hidden }, ...(state.active ? { name: state.active } : {}) }
  }

  function applyPreset(name: PresetName) {
    loading++
    try {
      load(PRESETS[name](size()))
      state.active = `preset:${name}`
      sync()
      hooks.loaded(true)
    } finally {
      loading--
    }
    adopt()
    hooks.changed()
  }

  const isVisible = (id: PanelId) => !!state.visible[id]
  /** On screen: in the layout and the active tab of its group. */
  const isOnScreen = (id: PanelId) => !!state.onScreen[id]

  /** Where `p` is, so that showing it again puts it back there (`json`: the current api.toJSON()). */
  function spotOf(p: DockPanelLike, json?: SerializedDockview): HiddenSpot {
    const g = p.group
    const others = g.panels.filter((x) => x.id !== p.id && isPanelId(x.id))
    if (others.length) {
      const ref = g.activePanel && g.activePanel.id !== p.id && isPanelId(g.activePanel.id) ? g.activePanel : others[0]
      return { group: g.id, refPanel: ref.id as PanelId, position: 'within' }
    }
    json ??= api!.toJSON()
    const loc = locate(json.grid.root as GridNode, g.id, json.grid.orientation === ('HORIZONTAL' as never))
    if (!loc || loc.siblings.length < 2) return { group: g.id }
    const after = loc.index + 1 < loc.siblings.length
    const sib = loc.siblings[after ? loc.index + 1 : loc.index - 1]
    const position: Direction = loc.horizontal ? (after ? 'left' : 'right') : after ? 'above' : 'below'
    const size = loc.horizontal ? g.api.width : g.api.height
    const sized = size > 0 ? { size: Math.round(size) } : {}
    // At an edge of the root, next to a whole column/row (the console under everything, a
    // full-height sidebar…): it comes back at that edge of the whole dock, not beside one panel of
    // that column — dockview's absolute position ({direction} without a reference) is root-level.
    const edge = loc.index === 0 || loc.index === loc.siblings.length - 1
    if (sib.type === 'branch' && loc.top && edge) return { position, ...sized }
    const ref = firstView(sib)
    return { group: g.id, position, ...(isPanelId(ref) ? { refPanel: ref } : {}), ...sized }
  }

  function hide(id: PanelId) {
    const p = api?.getPanel(id)
    if (!api || !p) return
    hidden[id] = spotOf(p)
    // The last panel of a maximized group: restore the dock first, so its group can go.
    if (p.api.isMaximized() && p.group.panels.length === 1) exitMaximizedQuietly()
    removing++
    try {
      api.removePanel(p)
    } finally {
      removing--
    }
    sync()
    noteChange()
    hooks.changed()
  }

  /** Restores a maximized group without the groups coming back counting as tab clicks. */
  function exitMaximizedQuietly(): boolean {
    if (!api?.hasMaximizedGroup()) return false
    quiet++
    try {
      api.exitMaximizedGroup()
    } finally {
      quiet--
    }
    return true
  }

  /**
   * Puts a panel on screen. While a group is maximized the dock is restored first (else the panel
   * would come up behind it), unless the panel is already in that maximized group.
   */
  function show(id: PanelId, opts: { focus?: boolean; inactive?: boolean } = {}) {
    if (!api) return
    const there = api.getPanel(id)
    // A panel already in the layout and left inactive, or in the maximized group itself, needs no room.
    const keep = there ? opts.inactive || there.api.isMaximized() : false
    if (!keep) exitMaximizedQuietly()
    if (there) {
      if (!opts.inactive) there.api.setActive()
      sync()
      if (opts.focus) hooks.focusPanel(id)
      return
    }
    const spot = hidden[id] ?? {}
    const base = { id, component: id, title: hooks.title(id), inactive: opts.inactive, ...PANEL_MIN[id] }
    let position: AddPosition | undefined
    let sized = false
    if (api.panels.length === 0) position = undefined
    else if (spot.refPanel && api.getPanel(spot.refPanel)) {
      position = { referencePanel: spot.refPanel, direction: spot.position ?? 'within' }
      sized = (spot.position ?? 'within') !== 'within'
    } else if (spot.group && api.getGroup(spot.group)) position = { referenceGroup: spot.group, direction: 'within' }
    else if (spot.position && spot.position !== 'within' && !spot.refPanel) {
      position = { direction: spot.position }
      sized = true
    } else {
      position = { direction: 'right' }
    }
    const p = api.addPanel(position ? { ...base, position } : base)
    delete hidden[id]
    if (sized && spot.size && spot.position && spot.position !== 'within') {
      const horizontal = spot.position === 'left' || spot.position === 'right'
      p.group.api.setSize(horizontal ? { width: spot.size } : { height: spot.size })
    }
    sync()
    noteChange()
    hooks.changed()
    if (opts.focus) hooks.focusPanel(id)
  }

  /** In the layout, but behind another, maximized group: the user can't see it. */
  function behindMaximized(id: PanelId): boolean {
    const p = api?.getPanel(id)
    return !!api && !!p && api.hasMaximizedGroup() && !p.api.isMaximized()
  }

  /**
   * View ▸ Panels / "Show/hide panel": hides a panel on screen and shows a hidden one. A panel behind
   * a maximized group is shown (the dock restored) rather than hidden — the user can't see it.
   */
  function toggle(id: PanelId) {
    if (behindMaximized(id) || !isVisible(id)) show(id)
    else hide(id)
  }

  function showAll(except: PanelId[] = []) {
    for (const id of PANEL_IDS) if (!except.includes(id) && !api?.getPanel(id)) show(id, { inactive: true })
  }

  function reset() {
    applyPreset('classic')
  }

  /** Groups on screen in reading order (top to bottom, then left to right). */
  function orderedGroups(): DockGroupLike[] {
    const gs = (api?.groups ?? []).filter((g) => g.panels.length > 0)
    const pos = new Map(gs.map((g) => [g, g.element.getBoundingClientRect()]))
    return gs.sort((a, b) => {
      const ra = pos.get(a)!
      const rb = pos.get(b)!
      return Math.abs(ra.top - rb.top) > 4 ? ra.top - rb.top : ra.left - rb.left
    })
  }

  /** F6 / Shift+F6: focus the next (previous) panel group, wrapping around. */
  function focusNext(dir: 1 | -1) {
    const gs = orderedGroups()
    if (!gs.length) return
    const active = typeof document !== 'undefined' ? document.activeElement : null
    let cur = active ? gs.findIndex((g) => g.element.contains(active)) : -1
    if (cur < 0 && !active?.closest?.('.dv-dockview')) cur = dir > 0 ? -1 : gs.length
    else if (cur < 0 && api?.activeGroup) cur = gs.indexOf(api.activeGroup)
    const next = gs[(cur + dir + gs.length) % gs.length]
    const p = next.activePanel ?? next.panels[0]
    if (p && isPanelId(p.id)) {
      p.api.setActive()
      hooks.focusPanel(p.id)
    }
  }

  /**
   * Puts a panel on screen without it counting as a tab click: the repo's view does not follow, so
   * the view's other panels stay where they are (e.g. the explorer's Diff without Changes).
   */
  function showQuietly(id: PanelId, opts: { focus?: boolean; inactive?: boolean } = {}) {
    quiet++
    try {
      show(id, opts)
    } finally {
      quiet--
    }
  }

  /** Maximizes the group of `id` to the whole dock (History, Blame, Graph at full width); again restores. */
  function toggleMaximize(id: PanelId) {
    const p = api?.getPanel(id)
    if (!api || !p) return
    quiet++
    try {
      if (api.hasMaximizedGroup()) api.exitMaximizedGroup()
      else {
        p.api.setActive()
        api.maximizeGroup(p)
      }
    } finally {
      quiet--
    }
    sync()
  }

  /** A group is maximized (with `id`: the group of that panel). */
  function maximized(id?: PanelId): boolean {
    if (!api?.hasMaximizedGroup()) return false
    return id === undefined || !!api.getPanel(id)?.api.isMaximized()
  }

  /** Restores a maximized group; false when none was maximized. */
  function exitMaximized(): boolean {
    if (!exitMaximizedQuietly()) return false
    sync()
    return true
  }

  /**
   * The panel the user is in: the active tab of the group holding `el` (the element focused before
   * a menu or the palette opened), else of dockview's active group, else of the first group.
   */
  function focusedPanel(el: Element | null = typeof document !== 'undefined' ? document.activeElement : null): PanelId | undefined {
    if (!api) return undefined
    const g = (el && api.groups.find((x) => x.element.contains?.(el))) || api.activeGroup || api.groups.find((x) => x.panels.length)
    const p = g?.activePanel ?? g?.panels[0]
    return p && isPanelId(p.id) ? p.id : undefined
  }

  /**
   * "Move panel to…" targets of `id`, once per group (a side of a group is the same place whichever
   * of its tabs is named): each side of every group but a group holding only `id`, or a tab in
   * another group. A group is named by its active panel (another one when that is `id`).
   */
  function moveTargets(id: PanelId): { position: Direction; ref: PanelId }[] {
    const p = api?.getPanel(id)
    if (!api || !p) return []
    const out: { position: Direction; ref: PanelId }[] = []
    for (const g of api.groups) {
      const others = g.panels.filter((x) => x.id !== id && isPanelId(x.id))
      if (!others.length) continue
      const ref = (g.activePanel && g.activePanel.id !== id && isPanelId(g.activePanel.id) ? g.activePanel : others[0]).id as PanelId
      for (const position of ['left', 'right', 'above', 'below'] as const) out.push({ position, ref })
      if (g.id !== p.group.id) out.push({ position: 'within', ref })
    }
    return out
  }

  /** "Move panel to…": puts `id` on a side of `ref`'s group, or into it as a tab (within). */
  function movePanel(id: PanelId, position: Direction, ref: PanelId) {
    if (!api || id === ref) return
    if (!api.getPanel(ref)) return
    if (!api.getPanel(id)) show(id)
    const p = api.getPanel(id)
    const r = api.getPanel(ref)
    if (!p || !r) return
    if (position === 'within' && p.group.id === r.group.id) return
    exitMaximizedQuietly()
    p.api.moveTo({ group: r.group, position: MOVE[position] })
    sync()
    noteChange()
    hooks.changed()
  }

  return {
    state,
    attach(a: DockApiLike, h: Partial<DockHooks> = {}) {
      api = a
      hooks = { ...hooks, ...h }
      hidden = {}
      lastSpots = {}
    },
    detach() {
      api = null
      sync()
    },
    get attached() {
      return api !== null
    },
    /** True while the controller itself changes what is on screen (a load, maximize / restore): not a tab click. */
    get quiet() {
      return quiet > 0
    },
    /** Records which layout is in use ('preset:<name>' / 'saved:<name>', null: none of them). */
    setActive(name: string | null) {
      const same = state.active === name
      state.active = name
      adopt()
      if (!same) hooks.changed()
    },
    /** The dock as it is now is the named layout in use (the host's own first-run additions). */
    adopt,
    behindMaximized,
    /**
     * dockview removed a panel on its own (a close path not through hide()): remember it as hidden,
     * at its spot as of the last layout change.
     */
    panelRemoved(id: string) {
      if (removing || !isPanelId(id) || hidden[id]) return
      hidden[id] = lastSpots[id] ?? {}
      noteChange()
    },
    /** Records every panel's spot (DockHost calls it on each dockview layout change). */
    rememberSpots,
    /** Panel titles follow the UI language. */
    retitle: titles,
    sync,
    restore,
    current,
    applyPreset,
    isVisible,
    isOnScreen,
    toggle,
    show,
    showQuietly,
    hide,
    showAll,
    reset,
    focusNext,
    movePanel,
    moveTargets,
    focusedPanel,
    toggleMaximize,
    exitMaximized,
    maximized,
    /** The spot a hidden panel comes back to (tests, menus). */
    hiddenSpot: (id: PanelId) => hidden[id],
  }
}

export type DockController = ReturnType<typeof createDock>

/** The app's dock. */
export const dock = createDock()
