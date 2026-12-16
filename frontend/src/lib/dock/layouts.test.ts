import { describe, expect, it } from 'vitest'
import type { SerializedDockview } from 'dockview-core'
import { PANEL_IDS, PRESETS, PRESET_NAMES, parseLayout, validateLayout, visiblePanels, type PanelId, type SavedLayout } from './layouts'
import { createDock, type DockApiLike, type DockGroupLike, type DockPanelLike } from './dock.svelte'

const clone = <T>(x: T): T => JSON.parse(JSON.stringify(x))

// ---------------------------------------------------------------- a fake dockview (grid of groups)

type Leaf = { type: 'leaf'; data: { id: string; views: string[]; activeView?: string }; size: number }
type Branch = { type: 'branch'; data: Node[]; size: number }
type Node = Leaf | Branch

function fakeDockview(opts: { refuse?: boolean } = {}) {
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

function setup(opts: { refuse?: boolean } = {}) {
  const fake = fakeDockview(opts)
  const notices: string[] = []
  let changes = 0
  const d = createDock()
  d.attach(fake, { title: (id) => `T:${id}`, notify: (c) => notices.push(c), changed: () => changes++ })
  return { d, fake, notices, changes: () => changes }
}

// ---------------------------------------------------------------- tests

describe('layouts', () => {
  it('presets validate', () => {
    for (const n of PRESET_NAMES) {
      for (const size of [undefined, { width: 1280, height: 640 }, { width: 900, height: 500 }]) {
        const l = PRESETS[n](size)
        expect(validateLayout(clone(l)), n).toEqual(l)
        // Every panel is either on screen or hidden with a spot — never lost.
        const shown = visiblePanels(l)
        for (const id of PANEL_IDS) expect(shown.includes(id) !== (id in l.hidden), `${n}: ${id}`).toBe(true)
      }
    }
  })

  it('classic is today’s look: sidebar 240 | changes 380 | diff (history as a tab)', () => {
    const l = PRESETS.classic({ width: 1280, height: 640 })
    const root = l.dock.grid.root as unknown as Branch
    expect(l.dock.grid.orientation).toBe('HORIZONTAL')
    expect(root.data.map((n) => (n as Leaf).data.views)).toEqual([['sidebar'], ['changes'], ['diff', 'history']])
    expect(root.data.map((n) => n.size)).toEqual([240, 380, 660])
    expect(Object.keys(l.hidden).sort()).toEqual(['commit-detail', 'console', 'dirs', 'files', 'projects'])
  })

  it('validateLayout rejects unknown panel', () => {
    const l = clone(PRESETS.classic())
    ;(l.dock.grid.root as unknown as Branch).data.push({ type: 'leaf', data: { id: 'gx', views: ['terminal'], activeView: 'terminal' }, size: 100 })
    ;(l.dock.panels as Record<string, unknown>).terminal = { id: 'terminal', contentComponent: 'terminal' }
    expect(validateLayout(l)).toBeNull()
    // …also in the hidden map
    const h = clone(PRESETS.classic()) as SavedLayout & { hidden: Record<string, unknown> }
    h.hidden.terminal = {}
    expect(validateLayout(h)).toBeNull()
  })

  it('validateLayout rejects malformed shapes and other versions', () => {
    const ok = PRESETS.classic()
    expect(validateLayout(null)).toBeNull()
    expect(validateLayout([])).toBeNull()
    expect(validateLayout({ ...clone(ok), version: 2 })).toBeNull()
    expect(validateLayout({ ...clone(ok), version: 0 })).toBeNull()
    const dup = clone(ok)
    ;((dup.dock.grid.root as unknown as Branch).data[0] as Leaf).data.views.push('changes')
    expect(validateLayout(dup)).toBeNull()
    const missingPanel = clone(ok)
    delete (missingPanel.dock.panels as Record<string, unknown>).diff
    expect(validateLayout(missingPanel)).toBeNull()
    const floating = clone(ok) as unknown as { dock: { floatingGroups: unknown[] } }
    floating.dock.floatingGroups = [{}]
    expect(validateLayout(floating)).toBeNull()
    const badSpot = clone(ok) as unknown as { hidden: Record<string, unknown> }
    badSpot.hidden.console = { position: 'diagonal' }
    expect(validateLayout(badSpot)).toBeNull()
    expect(parseLayout('{"version":1,"dock":{"grid":')).toBeNull()
    expect(parseLayout('')).toBeNull()
    expect(parseLayout(JSON.stringify(ok))).toEqual(ok)
  })

  it('restoreLayout falls back to classic on malformed JSON', () => {
    const { d, notices } = setup()
    d.restore('{"version":1,"dock":{"grid":')
    expect(notices).toEqual(['layout_reset'])
    expect(d.isVisible('sidebar') && d.isVisible('changes') && d.isVisible('diff') && d.isVisible('history')).toBe(true)
    expect(d.isVisible('console')).toBe(false)
    // An unknown panel id, too.
    const bad = clone(PRESETS.smartsvn()) as SavedLayout & { hidden: Record<string, unknown> }
    bad.hidden.terminal = {}
    d.restore(bad)
    expect(notices).toEqual(['layout_reset', 'layout_reset'])
    expect(d.isVisible('dirs')).toBe(false)
    // Nothing stored yet: Classic without a notice.
    d.restore(null)
    expect(notices.length).toBe(2)
    // A valid layout is used as is.
    d.restore(JSON.stringify(PRESETS.smartsvn()))
    expect(d.isVisible('dirs') && d.isVisible('console')).toBe(true)
    expect(notices.length).toBe(2)
  })

  it('a layout dockview refuses also falls back to classic with a notice', () => {
    const { d, notices } = setup({ refuse: true })
    d.restore(PRESETS.smartsvn())
    expect(notices).toEqual(['layout_reset'])
  })

  it('hidden spot round-trips', () => {
    const { d, fake } = setup()
    d.restore(PRESETS.classic())
    expect(fake.titles.get('sidebar')).toBe('T:sidebar')
    // A panel sharing a group: back as a tab of that group.
    d.hide('history')
    expect(d.hiddenSpot('history')).toEqual({ group: 'g-diff', refPanel: 'diff', position: 'within' })
    expect(d.isVisible('history')).toBe(false)
    // The spot survives current() → restore().
    const saved = clone(d.current())
    expect(saved.hidden.history).toEqual({ group: 'g-diff', refPanel: 'diff', position: 'within' })
    d.restore(saved)
    d.show('history')
    expect(fake.getPanel('history')!.group.id).toBe('g-diff')
    // A panel alone in its group: back on the same side of its neighbour, same size.
    d.hide('sidebar')
    expect(d.hiddenSpot('sidebar')).toEqual({ group: 'g-sidebar', position: 'left', refPanel: 'changes', size: 240 })
    const again = clone(d.current())
    d.restore(again)
    d.show('sidebar')
    const groups = fake.groups.map((g) => g.panels.map((p) => p.id))
    expect(groups[0]).toEqual(['sidebar'])
    expect(fake.getPanel('sidebar')!.group.api.width).toBe(240)
    // Its old place is gone (neighbour hidden too): docked on the right edge.
    d.hide('console')
    d.show('dirs') // classic spot: a tab next to the changes list
    expect(fake.getPanel('dirs')!.group.id).toBe('g-changes')
    d.toggle('dirs')
    expect(d.isVisible('dirs')).toBe(false)
    d.toggle('dirs')
    expect(d.isVisible('dirs')).toBe(true)
  })

  it('show falls back to the right edge; showAll / reset / movePanel', () => {
    const { d, fake } = setup()
    d.restore(PRESETS.classic())
    d.hide('changes')
    d.hide('dirs') // not shown: no-op
    // dirs' ref panel (changes) is gone and so is its group: right edge.
    d.show('dirs')
    const last = fake.groups[fake.groups.length - 1]
    expect(last.panels.map((p) => p.id)).toEqual(['dirs'])
    d.showAll(['projects'])
    for (const id of PANEL_IDS) expect(d.isVisible(id), id).toBe(id !== 'projects')
    d.movePanel('console', 'within', 'diff')
    expect(fake.getPanel('console')!.group.id).toBe(fake.getPanel('diff')!.group.id)
    d.movePanel('console', 'left', 'sidebar')
    expect(fake.groups[0].panels.map((p) => p.id)).toEqual(['console'])
    d.reset()
    expect(visiblePanels(d.current()).sort()).toEqual((['changes', 'diff', 'history', 'sidebar'] as PanelId[]).sort())
    d.applyPreset('focusDiff')
    expect(d.isVisible('console')).toBe(true)
  })

  it('a panel dockview closed on its own is remembered as hidden, at its last spot', () => {
    const { d, fake } = setup()
    d.restore(PRESETS.classic())
    fake.removePanel(fake.getPanel('diff')!)
    d.panelRemoved('diff')
    d.sync()
    expect(d.isVisible('diff')).toBe(false)
    expect(d.current().hidden.diff).toEqual({}) // no layout change seen yet: no spot known
    // With the spots remembered on a layout change, a close keeps the place.
    d.rememberSpots()
    fake.removePanel(fake.getPanel('history')!)
    d.panelRemoved('history')
    expect(d.current().hidden.history).toEqual({ group: 'g-diff', position: 'right', refPanel: 'changes', size: 660 })
  })

  it('a panel at the root edge beside a whole column comes back at the edge of the whole dock', () => {
    const { d, fake } = setup()
    // SmartSVN-like: [ [dirs | changes] above, console below ] — the console spans the full width.
    const l = clone(PRESETS.classic())
    const root = l.dock.grid.root as unknown as Branch
    l.dock.grid.root = { type: 'branch', size: 1280, data: [{ ...root, size: 400 }, { type: 'leaf', size: 240, data: { id: 'g-console', views: ['console'], activeView: 'console' } }] } as never
    l.dock.grid.orientation = 'VERTICAL' as never
    ;(l.dock.panels as Record<string, unknown>).console = { id: 'console', contentComponent: 'console', title: 'console' }
    delete l.hidden.console
    d.restore(l)
    expect(d.isVisible('console')).toBe(true)
    d.hide('console')
    // No reference panel: shown with dockview's absolute (root-level) position.
    expect(d.hiddenSpot('console')).toEqual({ position: 'below', size: 600 }) // the fake's group height
    d.show('console')
    const top = (fake.toJSON().grid.root as unknown as Branch).data
    expect((top[top.length - 1] as Leaf).data.views).toEqual(['console'])
    // A group beside a single leaf keeps its reference panel (classic sidebar).
    d.hide('sidebar')
    expect(d.hiddenSpot('sidebar')).toMatchObject({ refPanel: 'changes', position: 'left' })
  })

  it('maximize toggles the group of a panel; exitMaximized restores', () => {
    const { d, fake } = setup()
    d.restore(PRESETS.classic())
    d.hide('diff')
    d.show('diff')
    d.toggleMaximize('history')
    expect(fake.maximized).toBe(fake.getPanel('history')!.group.id)
    expect(d.maximized()).toBe(true)
    expect(d.maximized('diff')).toBe(true) // same group
    expect(d.maximized('changes')).toBe(false)
    expect(fake.getPanel('history')!.api.isVisible).toBe(true)
    d.toggleMaximize('history')
    expect(fake.maximized).toBeNull()
    expect(d.exitMaximized()).toBe(false)
    d.toggleMaximize('changes')
    expect(d.exitMaximized()).toBe(true)
    expect(fake.maximized).toBeNull()
  })

  it('focusNext cycles through the groups in reading order', () => {
    const { d, fake } = setup()
    const focused: string[] = []
    d.attach(fake, { focusPanel: (id) => focused.push(id) })
    d.restore(PRESETS.classic())
    d.focusNext(1)
    d.focusNext(1)
    d.focusNext(-1)
    expect(focused[0]).toBe('sidebar')
    expect(focused.length).toBe(3)
  })
})
