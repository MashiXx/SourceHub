import { describe, expect, it, vi } from 'vitest'
import { PANEL_IDS, PRESETS, PRESET_NAMES, layoutName, parseLayout, validateLayout, visiblePanels, type PanelId, type SavedLayout } from './layouts'
import { clone, setup, type Branch, type Leaf } from './fake-dockview'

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

  it('classic is today’s look: sidebar 240 | changes 380 | diff over history', () => {
    const l = PRESETS.classic({ width: 1280, height: 640 })
    const root = l.dock.grid.root as unknown as Branch
    expect(l.dock.grid.orientation).toBe('HORIZONTAL')
    const [side, list, right] = root.data as [Leaf, Leaf, Branch]
    expect([side.data.views, list.data.views]).toEqual([['sidebar'], ['changes']])
    expect((right.data as Leaf[]).map((n) => [n.data.id, n.data.views])).toEqual([['g-diff', ['diff']], ['g-history', ['history']]])
    expect([side.size, list.size, right.size]).toEqual([240, 380, 660])
    expect((right.data as Leaf[]).map((n) => n.size)).toEqual([384, 256]) // diff 60 % | history 40 %
    expect(Object.keys(l.hidden).sort()).toEqual(['commit-detail', 'console', 'dirs', 'files', 'projects'])
  })

  it('SmartSVN: dirs 260 | files over diff (40 %), console 180 px across; sidebar/changes/history tabs with dirs', () => {
    const l = PRESETS.smartsvn({ width: 1280, height: 640 })
    const root = l.dock.grid.root as unknown as Branch
    expect(l.dock.grid.orientation).toBe('VERTICAL')
    const [top, con] = root.data as [Branch, Leaf]
    expect(con.data.views).toEqual(['console'])
    expect(con.size).toBe(180 + 32) // 180 px of console under its 32 px tab strip
    const [left, right] = top.data as [Leaf, Branch]
    expect(left.data.views).toEqual(['dirs', 'sidebar', 'changes', 'history'])
    expect(left.data.activeView).toBe('dirs')
    expect(left.size).toBe(260)
    const [files, diff] = right.data as [Leaf, Leaf]
    expect(files.data.views).toEqual(['files'])
    expect(diff.data.views).toEqual(['diff'])
    expect(Math.round((diff.size / (files.size + diff.size)) * 100)).toBe(40)
    expect(Object.keys(l.hidden).sort()).toEqual(['commit-detail', 'projects'])
  })

  it('Focus diff: changes 260 | diff, history a tab beside changes, console 120 px', () => {
    const l = PRESETS.focusDiff({ width: 1280, height: 640 })
    const root = l.dock.grid.root as unknown as Branch
    expect(l.dock.grid.orientation).toBe('VERTICAL')
    const [top, con] = root.data as [Branch, Leaf]
    expect(con.data.views).toEqual(['console'])
    expect(con.size).toBe(120 + 32)
    const [list, diff] = top.data as [Leaf, Leaf]
    expect(list.data.views).toEqual(['changes', 'history'])
    expect(list.data.activeView).toBe('changes')
    expect(list.size).toBe(260)
    expect(diff.data.views).toEqual(['diff'])
    expect(diff.size).toBe(1280 - 260)
    expect(l.dock.activeGroup).toBe('g-diff')
    expect(Object.keys(l.hidden).sort()).toEqual(['commit-detail', 'dirs', 'files', 'projects', 'sidebar'])
  })

  it('the layout name round-trips; a bad one is dropped, not fatal', () => {
    const l = { ...clone(PRESETS.classic()), name: 'saved:Review' }
    expect(validateLayout(l)?.name).toBe('saved:Review')
    expect(validateLayout({ ...l, name: 42 })?.name).toBeUndefined()
    expect(validateLayout({ ...l, name: 'x'.repeat(500) })?.name).toBeUndefined()
  })

  it('saved-layout names follow the backend: Go whitespace, 1–60 code points, no control characters', () => {
    expect(layoutName('  Review \t')).toBe('Review')
    // Go's TrimSpace trims U+0085 / U+3000 / U+00A0 but not U+FEFF (JS trim() does the opposite on both).
    expect(layoutName('\u0085Review\u3000\u00a0')).toBe('Review')
    expect(layoutName('\ufeffReview')).toBe('\ufeffReview')
    expect(layoutName('')).toBeNull()
    expect(layoutName(' \u2003 ')).toBeNull()
    // Counted in code points: 60 emoji (120 UTF-16 units) fit, 61 don't.
    expect(layoutName('😀'.repeat(60))).toBe('😀'.repeat(60))
    expect(layoutName('😀'.repeat(61))).toBeNull()
    expect(layoutName('x'.repeat(60))).toBe('x'.repeat(60))
    expect(layoutName('x'.repeat(61))).toBeNull()
    expect(layoutName('a\u0007b')).toBeNull()
    expect(layoutName('a\u0090b')).toBeNull()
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
    expect(validateLayout({ ...clone(ok), version: 3 })).toBeNull()
    expect(validateLayout({ ...clone(ok), version: 0 })).toBeNull()
    // Version 1: a Classic one is dropped (the new Classic replaces it), any other is kept.
    expect(validateLayout({ ...clone(ok), version: 1, name: 'preset:classic' })).toBeNull()
    expect(validateLayout({ ...clone(ok), version: 1, name: 'saved:mine' })?.version).toBe(2)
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
    d.show('commit-detail')
    d.hide('commit-detail')
    expect(d.hiddenSpot('commit-detail')).toEqual({ group: 'g-history', refPanel: 'history', position: 'within' })
    expect(d.isVisible('commit-detail')).toBe(false)
    // The spot survives current() → restore().
    const saved = clone(d.current())
    expect(saved.hidden['commit-detail']).toEqual({ group: 'g-history', refPanel: 'history', position: 'within' })
    d.restore(saved)
    d.show('commit-detail')
    expect(fake.getPanel('commit-detail')!.group.id).toBe('g-history')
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
    expect(d.current().hidden.history).toEqual({ group: 'g-history' })
  })

  it('a layout change (per mousemove of a splitter drag) serializes the dock once', () => {
    const { d, fake } = setup()
    d.applyPreset('classic')
    expect(d.state.active).toBe('preset:classic')
    const spy = vi.spyOn(fake, 'toJSON')
    d.rememberSpots()
    expect(spy).toHaveBeenCalledTimes(1)
    // The name check still runs on that one serialization: a moved panel drops the preset name.
    fake.removePanel(fake.getPanel('history')!)
    d.rememberSpots()
    expect(spy).toHaveBeenCalledTimes(2)
    expect(d.state.active).toBe(null)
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
    expect(d.maximized('history')).toBe(true)
    expect(d.maximized('diff')).toBe(false) // its own group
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
