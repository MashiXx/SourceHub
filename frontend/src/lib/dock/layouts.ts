// Dock layouts as data: the saved shape, the three presets and the validation of anything read
// back from layouts.json (spec §5.4). A layout is the dockview JSON (visible panels) plus, for every
// hidden panel, the spot it comes back to when shown again. Pure module: no dockview, no Svelte.
import type { SerializedDockview } from 'dockview-core'

export type PanelId = 'projects' | 'sidebar' | 'changes' | 'diff' | 'history' | 'commit-detail' | 'dirs' | 'files' | 'console'

/** Every panel, in the order of the View ▸ Panels menu. */
export const PANEL_IDS: readonly PanelId[] = ['projects', 'sidebar', 'changes', 'diff', 'history', 'commit-detail', 'dirs', 'files', 'console']

export const isPanelId = (x: unknown): x is PanelId => typeof x === 'string' && (PANEL_IDS as readonly string[]).includes(x)

export type Direction = 'left' | 'right' | 'above' | 'below' | 'within'
const DIRECTIONS: readonly Direction[] = ['left', 'right', 'above', 'below', 'within']

/**
 * Where a hidden panel was: its group (if it shared one), the side of `refPanel` it sat on (or of the
 * whole dock when there is no refPanel) and its size along that side. Showing it again puts it back
 * there; when that place is gone it is docked on the right edge.
 */
export type HiddenSpot = { group?: string; position?: Direction; refPanel?: PanelId; size?: number }

export const LAYOUT_VERSION = 2

/**
 * `hidden` lists only the hidden panels (a panel is either in `dock.panels` or here). A panel that is
 * in neither (a layout saved before the panel existed) counts as hidden with no spot.
 */
export type SavedLayout = {
  version: number
  dock: SerializedDockview
  hidden: Partial<Record<PanelId, HiddenSpot>>
  /**
   * Which layout this is — 'preset:<PresetName>' or 'saved:<name>' — stored with the current layout
   * so View ▸ Layout can check it after a restart; absent once the user changed the arrangement.
   * Informational: a bad one is dropped (at most LAYOUT_NAME_MAX characters).
   */
  name?: string
}

export const LAYOUT_NAME_MAX = 80

/** Longest saved-layout name, in characters (code points, like Go's rune count). */
export const SAVED_NAME_MAX = 60

/**
 * Whitespace trimmed around a saved-layout name: exactly Go's unicode.IsSpace (strings.TrimSpace in
 * settings.LayoutName) — so U+0085 and U+3000 are trimmed but U+FEFF is not (JS trim() differs).
 */
const GO_SPACE = '\\t\\n\\v\\f\\r \\u0085\\u00a0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000'
const TRIM = new RegExp(`^[${GO_SPACE}]+|[${GO_SPACE}]+$`, 'gu')
/** Go's unicode.IsControl: C0, DEL and C1. */
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/u

/**
 * A saved-layout name as the backend stores it (settings.LayoutName): trimmed like Go's TrimSpace,
 * 1–60 characters counted as code points (an emoji is one), no control characters; null otherwise.
 */
export function layoutName(name: string): string | null {
  const n = name.replace(TRIM, '')
  return n && [...n].length <= SAVED_NAME_MAX && !CONTROL.test(n) ? n : null
}

/**
 * Smallest panel sizes (px, the 32 px tab strip included in heights) — the old splitters' minimums,
 * so shrinking the window never squeezes a panel away. Written into every layout's panel states.
 */
export const PANEL_MIN: Partial<Record<PanelId, { minimumWidth?: number; minimumHeight?: number }>> = {
  projects: { minimumWidth: 180 },
  sidebar: { minimumWidth: 180 },
  changes: { minimumWidth: 240 },
  dirs: { minimumWidth: 160 },
  console: { minimumHeight: 152 },
}

const panelState = (id: PanelId) => ({ id, contentComponent: id, title: id, ...PANEL_MIN[id] })

export type PresetName = 'classic' | 'smartsvn' | 'focusDiff'
export const PRESET_NAMES: readonly PresetName[] = ['classic', 'smartsvn', 'focusDiff']

export type DockSize = { width: number; height: number }
/** The size presets are laid out for when the dock's size is not known yet (the e2e viewport's dock). */
export const DEFAULT_SIZE: DockSize = { width: 1280, height: 640 }

// ---------------------------------------------------------------- building presets

type Node = { type: 'leaf'; data: { id: string; views: PanelId[]; activeView: PanelId }; size: number } | { type: 'branch'; data: Node[]; size: number }

const leaf = (id: string, views: PanelId[], size: number, active: PanelId = views[0]): Node => ({ type: 'leaf', data: { id, views, activeView: active }, size: Math.round(size) })
const branch = (size: number, ...data: Node[]): Node => ({ type: 'branch', data, size: Math.round(size) })

function views(n: Node): PanelId[] {
  return n.type === 'leaf' ? n.data.views : n.data.flatMap(views)
}

function build(root: Node, orientation: 'HORIZONTAL' | 'VERTICAL', size: DockSize, activeGroup: string, hidden: Partial<Record<PanelId, HiddenSpot>>): SavedLayout {
  const panels: SerializedDockview['panels'] = {}
  for (const id of views(root)) panels[id] = panelState(id)
  return {
    version: LAYOUT_VERSION,
    dock: { grid: { root: root as never, width: Math.round(size.width), height: Math.round(size.height), orientation: orientation as never }, panels, activeGroup },
    hidden,
  }
}

const clampW = (size: DockSize, w: number, rest = 240) => Math.max(120, Math.min(w, size.width - rest))

/**
 * Classic: today's look. Sidebar 240 px | changes 380 px | the diff with the history under it (own
 * groups, so picking a view never covers the other one). The explorer panels come back as tabs of
 * those groups (Folders by the changes list, Files by the history, the taller group under the diff), the console at the bottom, the
 * projects panel on the left (list navigation only).
 */
function classic(size: DockSize = DEFAULT_SIZE): SavedLayout {
  const side = 240
  const list = clampW(size, 380, side + 200)
  const right = size.width - side - list
  const diffH = Math.round(size.height * 0.4)
  const root = branch(
    size.height,
    leaf('g-sidebar', ['sidebar'], side),
    leaf('g-changes', ['changes'], list),
    branch(right, leaf('g-diff', ['diff'], diffH), leaf('g-history', ['history'], size.height - diffH)),
  )
  return build(root, 'HORIZONTAL', size, 'g-changes', {
    projects: { position: 'left', size: 260 },
    'commit-detail': { group: 'g-history', refPanel: 'history', position: 'within' },
    dirs: { group: 'g-changes', refPanel: 'changes', position: 'within' },
    files: { group: 'g-history', refPanel: 'history', position: 'within' },
    console: { position: 'below', size: 240 },
  })
}

/** The dockview tab strip above every group (px): preset console heights are of the console itself. */
const TAB_STRIP = 32

/**
 * SmartSVN-like: folders 260 px on the left (Navigation, Changes and History as tabs beside them) |
 * the files table on the right with the diff under it (40 %), the console 180 px across the bottom.
 */
function smartsvn(size: DockSize = DEFAULT_SIZE): SavedLayout {
  const consoleH = 180 + TAB_STRIP
  const top = size.height - consoleH
  const dirsW = clampW(size, 260, 320)
  const right = size.width - dirsW
  const diffH = Math.round(top * 0.4)
  const root = branch(
    size.width,
    branch(top, leaf('g-dirs', ['dirs', 'sidebar', 'changes', 'history'], dirsW, 'dirs'), branch(right, leaf('g-files', ['files'], top - diffH), leaf('g-diff', ['diff'], diffH))),
    leaf('g-console', ['console'], consoleH),
  )
  return build(root, 'VERTICAL', size, 'g-files', {
    projects: { group: 'g-dirs', refPanel: 'dirs', position: 'within' },
    'commit-detail': { group: 'g-diff', refPanel: 'diff', position: 'within' },
  })
}

/** Focus on the diff: changes 260 px (History a tab beside it) | the diff, a 120 px console. */
function focusDiff(size: DockSize = DEFAULT_SIZE): SavedLayout {
  const consoleH = 120 + TAB_STRIP
  const top = size.height - consoleH
  const list = clampW(size, 260, 400)
  const root = branch(
    size.width,
    branch(top, leaf('g-changes', ['changes', 'history'], list, 'changes'), leaf('g-diff', ['diff'], size.width - list)),
    leaf('g-console', ['console'], consoleH),
  )
  return build(root, 'VERTICAL', size, 'g-diff', {
    projects: { position: 'left', size: 260 },
    sidebar: { group: 'g-changes', refPanel: 'changes', position: 'within' },
    dirs: { group: 'g-changes', refPanel: 'changes', position: 'within' },
    files: { group: 'g-diff', refPanel: 'diff', position: 'within' },
    'commit-detail': { group: 'g-diff', refPanel: 'diff', position: 'within' },
  })
}

export const PRESETS: Record<PresetName, (size?: DockSize) => SavedLayout> = { classic, smartsvn, focusDiff }

// ---------------------------------------------------------------- validation

const isObj = (x: unknown): x is Record<string, unknown> => !!x && typeof x === 'object' && !Array.isArray(x)
const isSize = (x: unknown) => typeof x === 'number' && Number.isFinite(x) && x >= 0 && x < 100_000

/** Collects the panel ids of a serialized grid; false when the tree is malformed. */
function walkGrid(n: unknown, out: string[], groups: Set<string>, depth = 0): boolean {
  if (!isObj(n) || depth > 32) return false
  if (n.size !== undefined && !isSize(n.size)) return false
  if (n.visible !== undefined && typeof n.visible !== 'boolean') return false
  if (n.type === 'leaf') {
    const d = n.data
    if (!isObj(d) || typeof d.id !== 'string' || !d.id || groups.has(d.id) || !Array.isArray(d.views)) return false
    if (!d.views.every((v) => typeof v === 'string')) return false
    if (d.activeView !== undefined && !(d.views as unknown[]).includes(d.activeView)) return false
    groups.add(d.id)
    out.push(...(d.views as string[]))
    return true
  }
  if (n.type === 'branch') return Array.isArray(n.data) && n.data.length > 0 && n.data.every((c) => walkGrid(c, out, groups, depth + 1))
  return false
}

function validSpot(x: unknown): HiddenSpot | null {
  if (!isObj(x)) return null
  const s: HiddenSpot = {}
  if (x.group !== undefined) {
    if (typeof x.group !== 'string') return null
    s.group = x.group
  }
  if (x.position !== undefined) {
    if (!DIRECTIONS.includes(x.position as Direction)) return null
    s.position = x.position as Direction
  }
  if (x.refPanel !== undefined) {
    if (!isPanelId(x.refPanel)) return null
    s.refPanel = x.refPanel
  }
  if (x.size !== undefined) {
    if (!isSize(x.size)) return null
    s.size = x.size as number
  }
  return s
}

/**
 * A stored layout, or null when it can't be used: not the expected shape, a panel id this version
 * does not know (in the grid, the panel map or the hidden map), a panel shown twice, floating or
 * popout groups (not supported), or nothing visible at all. Another version goes through migrateLayout.
 */
export function validateLayout(x: unknown): SavedLayout | null {
  if (!isObj(x)) return null
  if (x.version !== LAYOUT_VERSION) return migrateLayout(x)
  const dock = x.dock
  if (!isObj(dock) || !isObj(dock.grid) || !isObj(dock.panels)) return null
  const grid = dock.grid
  if (grid.orientation !== 'HORIZONTAL' && grid.orientation !== 'VERTICAL') return null
  if (!isSize(grid.width) || !isSize(grid.height)) return null
  const ids: string[] = []
  const groups = new Set<string>()
  if (!walkGrid(grid.root, ids, groups)) return null
  if ((Array.isArray(dock.floatingGroups) && dock.floatingGroups.length) || (Array.isArray(dock.popoutGroups) && dock.popoutGroups.length)) return null
  if (dock.edgeGroups !== undefined && dock.edgeGroups !== null && !(isObj(dock.edgeGroups) && Object.keys(dock.edgeGroups).length === 0)) return null
  if (ids.length === 0 || new Set(ids).size !== ids.length || !ids.every(isPanelId)) return null
  const panelKeys = Object.keys(dock.panels)
  if (panelKeys.length !== ids.length || !panelKeys.every((k) => (ids as string[]).includes(k))) return null
  const panels: Record<string, unknown> = {}
  for (const k of panelKeys) {
    const p = dock.panels[k]
    if (!isObj(p) || p.id !== k || (p.contentComponent !== undefined && p.contentComponent !== k)) return null
    // This version's minimum sizes, whatever was stored.
    const { minimumWidth: _w, minimumHeight: _h, ...rest } = p
    panels[k] = { ...rest, contentComponent: k, ...PANEL_MIN[k as PanelId] }
  }
  if (dock.activeGroup !== undefined && (typeof dock.activeGroup !== 'string' || !groups.has(dock.activeGroup))) return null
  const hidden: Partial<Record<PanelId, HiddenSpot>> = {}
  if (x.hidden !== undefined) {
    if (!isObj(x.hidden)) return null
    for (const [k, v] of Object.entries(x.hidden)) {
      if (!isPanelId(k)) return null
      const s = validSpot(v)
      if (!s) return null
      if (!(ids as string[]).includes(k)) hidden[k] = s // shown and hidden at once: it is shown
    }
  }
  const name = typeof x.name === 'string' && x.name.length <= LAYOUT_NAME_MAX ? { name: x.name } : {}
  return { version: LAYOUT_VERSION, dock: { grid: grid as never, panels: panels as never, ...(dock.activeGroup ? { activeGroup: dock.activeGroup as string } : {}) }, hidden, ...name }
}

/**
 * Brings a layout of another version to LAYOUT_VERSION, or null. Version 1 -> 2 changed only the
 * Classic preset (History got its own group under the Diff): a version-1 layout that was Classic
 * (named 'preset:classic') gives null so the caller falls back to the new Classic; any other version-1
 * layout is the same shape and is kept. A newer one (written by a later app) is not understood.
 */
export function migrateLayout(x: Record<string, unknown>): SavedLayout | null {
  if (x.version !== 1 || x.name === 'preset:classic') return null
  return validateLayout({ ...x, version: LAYOUT_VERSION })
}

/** Parses layout JSON as stored in layouts.json; null when it is not valid JSON or not a usable layout. */
export function parseLayout(json: string | null | undefined): SavedLayout | null {
  if (!json) return null
  try {
    return validateLayout(JSON.parse(json))
  } catch {
    return null
  }
}

/** Panel ids of a layout that are on screen (in the grid), in grid order. */
export function visiblePanels(l: SavedLayout): PanelId[] {
  const out: string[] = []
  walkGrid(l.dock.grid.root, out, new Set())
  return out.filter(isPanelId)
}
