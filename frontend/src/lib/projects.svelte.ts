// Project manager: the user-arranged project list (groups of folders), the navigation mode
// (tab bar or Projects panel) and the open-repo limit of the list mode.
// `ui.tabs` stays the source of truth for open repos; this list is only another way to show
// and switch them. Pure helpers (groupTree, moveProject, …) return new data and are unit-tested;
// the store applies them and persists the arrangement (debounced) through SaveProjects.
import { api, errText, onEvent, type RepoInfo } from './api'
import { closeTab, onTabAdded, openPath, ui } from './state.svelte'
import { mruTouch } from './tabs'
import { mergeEditor } from './merge-editor.svelte'
import { toast } from './toast.svelte'
import { t } from './i18n/index.svelte'

export type ProjectNav = 'tabs' | 'list'

export interface ProjectRow {
  /** Repository id the project gets when open (RepoInfo.id). */
  id: string
  path: string
  name: string
  kind: string
  /** Group id; '' = unsorted. */
  group: string
  order: number
  missing: boolean
}

export interface ProjectGroup {
  id: string
  name: string
  order: number
  collapsed: boolean
}

export interface ProjectsData {
  nav: ProjectNav
  projects: ProjectRow[]
  groups: ProjectGroup[]
}

/** One section of the panel tree: a group (null = unsorted) and its visible projects. */
export interface TreeSection {
  group: ProjectGroup | null
  items: ProjectRow[]
  expanded: boolean
}

/** In list mode at most this many repos stay open; opening one more closes the least recently used. */
export const MAX_OPEN = 10
/** Arrangement changes are saved this long after the last one. */
export const SAVE_DEBOUNCE_MS = 300

// ------------------------------------------------------------------ pure helpers

/** Lower-case text without Vietnamese/Latin diacritics (d-stroke → d), for forgiving search. */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/\u0111/g, 'd').replace(/\u0110/g, 'D').toLowerCase()
}

const byOrder = <T extends { order: number }>(a: T, b: T) => a.order - b.order

/**
 * The panel tree: groups by order, then the unsorted projects (shown only when it has
 * projects, there are groups to drag them out of, or nothing else exists). A non-empty query
 * keeps only projects whose name or path contains it (case and accents ignored), drops sections
 * without matches and shows every remaining section expanded.
 */
export function groupTree(state: ProjectsData, query: string): TreeSection[] {
  const q = fold(query.trim())
  const match = (p: ProjectRow) => !q || fold(p.name).includes(q) || fold(p.path).includes(q)
  const items = (gid: string) => state.projects.filter((p) => p.group === gid && match(p)).sort(byOrder)
  const out: TreeSection[] = []
  for (const g of [...state.groups].sort(byOrder)) {
    const list = items(g.id)
    if (q && !list.length) continue
    out.push({ group: g, items: list, expanded: q ? true : !g.collapsed })
  }
  const unsorted = items('')
  if (q ? unsorted.length > 0 : unsorted.length > 0 || state.groups.length === 0) out.push({ group: null, items: unsorted, expanded: true })
  return out
}

/** Projects of a group in display order. */
function members(projects: ProjectRow[], gid: string): ProjectRow[] {
  return projects.filter((p) => p.group === gid).sort(byOrder)
}

/**
 * Moves the project at `path` into group `groupId` ('' = unsorted) at position `index` of that
 * group (clamped), renumbering the source and target groups. Unknown paths change nothing.
 */
export function moveProject(state: ProjectsData, path: string, groupId: string, index: number): ProjectsData {
  const moving = state.projects.find((p) => p.path === path)
  if (!moving) return state
  const next = new Map<string, ProjectRow>()
  const from = members(state.projects, moving.group).filter((p) => p !== moving)
  from.forEach((p, i) => next.set(p.path, { ...p, order: i }))
  const to = members(state.projects, groupId).filter((p) => p !== moving)
  const at = Math.max(0, Math.min(to.length, Math.trunc(index)))
  to.splice(at, 0, moving)
  to.forEach((p, i) => next.set(p.path, { ...(next.get(p.path) ?? p), group: groupId, order: i }))
  return { ...state, projects: state.projects.map((p) => next.get(p.path) ?? p) }
}

/** Moves a project up (-1) or down (+1) inside its group; stops at the ends. */
export function reorderProject(state: ProjectsData, path: string, delta: number): ProjectsData {
  const p = state.projects.find((x) => x.path === path)
  if (!p) return state
  const list = members(state.projects, p.group)
  const i = list.indexOf(p)
  const j = Math.max(0, Math.min(list.length - 1, i + delta))
  return j === i ? state : moveProject(state, path, p.group, j)
}

/** A new, unique group id. */
export function newGroupId(): string {
  return `g-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

/** Appends a group named `name` (after the existing ones). */
export function createGroup(state: ProjectsData, name: string, id: string = newGroupId()): ProjectsData {
  const order = state.groups.reduce((m, g) => Math.max(m, g.order + 1), 0)
  return { ...state, groups: [...state.groups, { id, name: name.trim(), order, collapsed: false }] }
}

/** Renames a group; a blank name keeps the old one. */
export function renameGroup(state: ProjectsData, id: string, name: string): ProjectsData {
  const n = name.trim()
  if (!n) return state
  return { ...state, groups: state.groups.map((g) => (g.id === id ? { ...g, name: n } : g)) }
}

/** Collapses or expands a group (remembered in the settings). */
export function setGroupCollapsed(state: ProjectsData, id: string, collapsed: boolean): ProjectsData {
  return { ...state, groups: state.groups.map((g) => (g.id === id ? { ...g, collapsed } : g)) }
}

/** Deletes a group; its projects move to the end of the unsorted ones (in their order). */
export function deleteGroup(state: ProjectsData, id: string): ProjectsData {
  const base = members(state.projects, '').length
  const moved = new Map(members(state.projects, id).map((p, i) => [p.path, { ...p, group: '', order: base + i }]))
  const groups = state.groups
    .filter((g) => g.id !== id)
    .sort(byOrder)
    .map((g, i) => ({ ...g, order: i }))
  return { ...state, groups, projects: state.projects.map((p) => moved.get(p.path) ?? p) }
}

/** Sets a project's display name; a blank name keeps the old one. */
export function renameProject(state: ProjectsData, path: string, name: string): ProjectsData {
  const n = name.trim()
  if (!n) return state
  return { ...state, projects: state.projects.map((p) => (p.path === path ? { ...p, name: n } : p)) }
}

/** Removes a project from the list (nothing on disk is touched); its group is renumbered. */
export function removeProject(state: ProjectsData, path: string): ProjectsData {
  const gone = state.projects.find((p) => p.path === path)
  if (!gone) return state
  const rest = state.projects.filter((p) => p !== gone)
  const order = new Map(members(rest, gone.group).map((p, i) => [p.path, i]))
  return { ...state, projects: rest.map((p) => (order.has(p.path) ? { ...p, order: order.get(p.path)! } : p)) }
}

/** Adds an opened repo at the end of the unsorted projects unless its id is listed already. */
export function addOpened(state: ProjectsData, info: Pick<RepoInfo, 'id' | 'root' | 'name' | 'kind'>): ProjectsData {
  const known = state.projects.find((p) => p.id === info.id)
  // A listed project of unknown kind (seeded from an open tab) learns it, like the backend does,
  // so a later save does not wipe the kind again.
  if (known) return known.kind || !info.kind ? state : { ...state, projects: state.projects.map((p) => (p === known ? { ...p, kind: info.kind } : p)) }
  const order = members(state.projects, '').length
  return { ...state, projects: [...state.projects, { id: info.id, path: info.root, name: info.name, kind: info.kind, group: '', order, missing: false }] }
}

/**
 * Open repos to close so that at most `max` stay open: the least recently used first
 * (`mru` is most-recent-first; repos never visited count as least recent, earliest opened
 * first), never `keep` (the one just opened) nor a busy one (running operation). Returns fewer
 * (possibly none) when the rest are busy: the limit is then exceeded rather than interrupting work.
 */
export function pickEvictions(open: string[], mru: string[], keep: string, busy: (id: string) => boolean, max: number): string[] {
  const excess = open.length - max
  if (excess <= 0) return []
  const rank = (id: string) => {
    const i = mru.indexOf(id)
    return i < 0 ? Number.MAX_SAFE_INTEGER - open.indexOf(id) : i
  }
  return open
    .filter((id) => id !== keep && !busy(id))
    .sort((a, b) => rank(b) - rank(a))
    .slice(0, excess)
}

// ------------------------------------------------------------------ store

export const projects = $state<ProjectsData & { loaded: boolean }>({ nav: 'tabs', projects: [], groups: [], loaded: false })

const data = (): ProjectsData => ({ nav: projects.nav, projects: projects.projects, groups: projects.groups })

function fromBackend(s: { nav: string; projects: ProjectRow[] | null; groups: ProjectGroup[] | null }) {
  projects.nav = s.nav === 'list' ? 'list' : 'tabs'
  projects.projects = (s.projects ?? []).map((p) => ({ id: p.id, path: p.path, name: p.name, kind: p.kind, group: p.group, order: p.order, missing: !!p.missing }))
  projects.groups = (s.groups ?? []).map((g) => ({ id: g.id, name: g.name, order: g.order, collapsed: !!g.collapsed }))
  projects.loaded = true
}

let saveTimer: ReturnType<typeof setTimeout> | null = null
let saveFailedShown = false

/** Saves the arrangement SAVE_DEBOUNCE_MS after the last change. */
export function persist() {
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = setTimeout(() => void flush(), SAVE_DEBOUNCE_MS)
}

/** Saves a pending arrangement now (no-op when nothing is pending). */
/** Saves in flight, chained: each SaveProjects starts after the previous one finished. */
let saving: Promise<void> = Promise.resolve()
let inFlight = 0

/**
 * Saves a pending arrangement now and resolves when every save so far has landed (also when
 * nothing was pending). Saves are chained so an older arrangement can never land after a newer one.
 */
export function flush(): Promise<void> {
  if (saveTimer) {
    clearTimeout(saveTimer)
    saveTimer = null
    // Snapshot now: this is the newest arrangement, and it is sent after every earlier one.
    const ps = projects.projects.map(({ path, name, kind, group, order }) => ({ path, name, kind, group, order }))
    const gs = projects.groups.map(({ id, name, order, collapsed }) => ({ id, name, order, collapsed }))
    inFlight++
    saving = saving.then(async () => {
      try {
        await api.saveProjects(ps, gs)
      } catch (e) {
        if (!saveFailedShown) toast('error', t('projects.saveFailed'), errText(e))
        saveFailedShown = true
      } finally {
        inFlight--
      }
    })
  }
  return saving
}

/** Applies a new arrangement (from a pure helper) and schedules its save. */
export function update(fn: (s: ProjectsData) => ProjectsData) {
  const next = fn(data())
  projects.projects = next.projects
  projects.groups = next.groups
  persist()
}

let listening = false
/** Loads the list (and the navigation mode) from the backend; call at startup. */
export async function loadProjects(): Promise<void> {
  if (!listening) {
    listening = true
    // A backend change (an open added a project): reload unless our own save is pending,
    // whose arrangement already has every project this window opened (see onTabAdded below).
    onEvent('projects:changed', () => {
      if (!saveTimer && !inFlight) void loadProjects()
    })
    // Closing the window right after an edit: send the pending arrangement now.
    addEventListener('beforeunload', () => void flush())
  }
  try {
    fromBackend(await api.projects())
  } catch (e) {
    projects.loaded = true
    toast('error', t('projects.loadFailed'), errText(e))
  }
}

/** Switches between the tab bar and the Projects panel; never closes a repo. */
export function setNav(nav: ProjectNav) {
  if (projects.nav === nav) return
  projects.nav = nav
  api.setProjectNav(nav).catch((e) => toast('error', t('projects.saveFailed'), errText(e)))
}

/** Most-recently-used open repo ids (most recent first): the list-mode limit closes from the end. */
let mru: string[] = []
export function touchMru(id: string) {
  mru = mruTouch(mru, id, 64)
}
/** Recency of an open repo (0 = current, -1 = not visited/open). */
export function mruRank(id: string): number {
  return ui.tabs.some((x) => x.id === id) ? mru.indexOf(id) : -1
}

/** The open tab of a project, if open. */
export function openTabOf(p: ProjectRow): RepoInfo | undefined {
  return ui.tabs.find((tab) => tab.id === p.id)
}

/** Click on a project: switch to it when open, else open it (folder dialog flows stay in openPath). */
export async function openProject(p: ProjectRow): Promise<void> {
  const tab = openTabOf(p)
  if (tab) {
    ui.activeId = tab.id
    return
  }
  if (p.missing) return
  await openPath(p.path)
  // The folder may have vanished since the list was loaded: refresh the missing marks.
  if (!openTabOf(p)) void loadProjects()
}

/** List mode keeps at most MAX_OPEN repos open: closes the least recently used idle ones. */
/**
 * An open repo the open limit must not close: a running remote op or local mutation, or a merge
 * editor with unsaved edits (closing the repo would silently drop them).
 */
export function evictionBusy(id: string): boolean {
  return !!ui.ops[id] || !!ui.mutation[id] || !!mergeEditor.dirty[id]
}

export function enforceOpenLimit(keep: string) {
  if (projects.nav !== 'list') return
  const busy = evictionBusy
  for (const id of pickEvictions(ui.tabs.map((x) => x.id), mru, keep, busy, MAX_OPEN)) closeTab(id)
}

/** Picks a folder and points a missing project at it. */
export async function locateProject(p: ProjectRow): Promise<void> {
  let dir = ''
  try {
    dir = await api.pickFolder()
  } catch (e) {
    toast('error', t('toast.pickFolderFailed'), errText(e))
    return
  }
  if (!dir) return
  await flush()
  try {
    fromBackend(await api.relocateProject(p.path, dir))
  } catch (e) {
    toast('error', t('projects.locateFailed'), errText(e))
  }
}

/** Shows a project's folder in the file manager (open or not). */
export async function revealProject(p: ProjectRow): Promise<void> {
  await flush()
  try {
    await api.revealProject(p.path)
  } catch (e) {
    toast('error', t('menu.err.explorer'), errText(e))
  }
}

// Every repo this window opens is listed (the backend lists it too); opening one more than the
// limit in list mode closes the least recently used one (not at startup: restoring keeps all tabs).
onTabAdded((info, isNew, restore) => {
  touchMru(info.id)
  if (projects.loaded) {
    const cur = data()
    const next = addOpened(cur, info)
    if (next !== cur) projects.projects = next.projects
  }
  if (isNew && !restore) enforceOpenLimit(info.id)
})
