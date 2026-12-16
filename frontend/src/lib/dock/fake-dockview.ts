// A fake dockview (a grid of groups) for the dock controller tests: the DockApiLike surface only.
import type { SerializedDockview } from 'dockview-core'
import { createDock, type DockApiLike, type DockGroupLike, type DockPanelLike } from './dock.svelte'

export const clone = <T>(x: T): T => JSON.parse(JSON.stringify(x))


export type Leaf = { type: 'leaf'; data: { id: string; views: string[]; activeView?: string }; size: number }
export type Branch = { type: 'branch'; data: Node[]; size: number }
export type Node = Leaf | Branch

export function fakeDockview(opts: { refuse?: boolean } = {}) {
  let root: Branch = { type: 'branch', data: [], size: 600 }
  let orientation = 'HORIZONTAL'
  let gseq = 0
  let maximized: string | null = null
  const titles = new Map<string, string>()
  const leaves = (n: Node = root): Leaf[] => (n.type === 'leaf' ? [n] : n.data.flatMap((k) => leaves(k)))
  const parentOf = (target: Node, n: Branch = root): Branch | null => {
    for (const k of n.data) {
      if (k === target) return n
      if (k.type === 'branch') {
        const r = parentOf(target, k)
        if (r) return r
      }
    }
    return null
  }
  const groupObj = (l: Leaf): DockGroupLike => ({
    id: l.data.id,
    get panels() {
      return l.data.views.map((v) => panelObj(v))
    },
    get activePanel() {
      return panelObj(l.data.activeView ?? l.data.views[0])
    },
    element: { getBoundingClientRect: () => ({ top: 0, left: leaves().indexOf(l) * 100 }) } as unknown as HTMLElement,
    api: { width: l.size, height: 600, setSize: (o) => (l.size = o.width ?? o.height ?? l.size) },
  })
  const leafOf = (id: string) => leaves().find((l) => l.data.views.includes(id))
  const panelObj = (id: string): DockPanelLike => ({
    id,
    get group() {
      return groupObj(leafOf(id)!)
    },
    api: {
      get isVisible() {
        const l = leafOf(id)
        return !!l && (l.data.activeView ?? l.data.views[0]) === id
      },
      isMaximized: () => maximized === leafOf(id)?.data.id,
      setActive: () => (leafOf(id)!.data.activeView = id),
      setTitle: (t) => titles.set(id, t),
      moveTo: (o) => {
        removeView(id)
        const target = leaves().find((l) => l.data.id === o.group!.id)!
        if (o.position === 'center') target.data.views.push(id)
        else insertBeside(target, id, o.position === 'left' || o.position === 'top')
      },
    },
  })
  function removeView(id: string) {
    const l = leafOf(id)
    if (!l) return
    l.data.views = l.data.views.filter((v) => v !== id)
    if (l.data.activeView === id) l.data.activeView = l.data.views[0]
    if (!l.data.views.length) {
      const p = parentOf(l)!
      p.data = p.data.filter((k) => k !== l)
    }
  }
  function insertBeside(target: Leaf, id: string, before: boolean) {
    const p = parentOf(target) ?? root
    const i = p.data.indexOf(target)
    const nl: Leaf = { type: 'leaf', data: { id: `g${++gseq}`, views: [id], activeView: id }, size: 100 }
    p.data.splice(before ? i : i + 1, 0, nl)
  }
  const api: DockApiLike & { titles: Map<string, string>; readonly maximized: string | null } = {
    titles,
    get maximized() {
      return maximized
    },
    maximizeGroup: (p) => (maximized = p.group.id),
    hasMaximizedGroup: () => maximized !== null,
    exitMaximizedGroup: () => (maximized = null),
    width: 1280,
    height: 640,
    get panels() {
      return leaves().flatMap((l) => l.data.views.map(panelObj))
    },
    get groups() {
      return leaves().map(groupObj)
    },
    activeGroup: undefined,
    fromJSON(d: SerializedDockview) {
      if (opts.refuse) throw new Error('refused')
      root = clone(d.grid.root) as Branch
      orientation = d.grid.orientation
    },
    toJSON() {
      const panels: SerializedDockview['panels'] = {}
      for (const l of leaves()) for (const v of l.data.views) panels[v] = { id: v, contentComponent: v, title: titles.get(v) ?? v }
      return { grid: { root: clone(root), width: 1280, height: 640, orientation: orientation as never }, panels } as SerializedDockview
    },
    clear() {
      root = { type: 'branch', data: [], size: 600 }
    },
    addPanel(o) {
      const pos = o.position as { referencePanel?: string; referenceGroup?: string; direction: string } | undefined
      if (!pos || leaves().length === 0) {
        root.data.push({ type: 'leaf', data: { id: `g${++gseq}`, views: [o.id], activeView: o.id }, size: 100 })
      } else if (pos.referencePanel || pos.referenceGroup) {
        const target = pos.referencePanel ? leafOf(pos.referencePanel)! : leaves().find((l) => l.data.id === pos.referenceGroup)!
        if (pos.direction === 'within') {
          target.data.views.push(o.id)
          if (!o.inactive) target.data.activeView = o.id
        } else insertBeside(target, o.id, pos.direction === 'left' || pos.direction === 'above')
      } else {
        const nl: Leaf = { type: 'leaf', data: { id: `g${++gseq}`, views: [o.id], activeView: o.id }, size: 100 }
        if (pos.direction === 'left' || pos.direction === 'above') root.data.unshift(nl)
        else root.data.push(nl)
      }
      titles.set(o.id, o.title)
      return panelObj(o.id)
    },
    removePanel(p) {
      removeView(p.id)
    },
    getPanel(id) {
      return leafOf(id) ? panelObj(id) : undefined
    },
    getGroup(id) {
      const l = leaves().find((x) => x.data.id === id)
      return l ? groupObj(l) : undefined
    },
  }
  return api
}

export function setup(opts: { refuse?: boolean } = {}) {
  const fake = fakeDockview(opts)
  const notices: string[] = []
  let changes = 0
  const d = createDock()
  d.attach(fake, { title: (id) => `T:${id}`, notify: (c) => notices.push(c), changed: () => changes++ })
  return { d, fake, notices, changes: () => changes }
}

