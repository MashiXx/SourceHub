// View ▸ Panels / View ▸ Layout menu model and the palette's panel commands (Task 7, spec §5.4),
// driven against the app's `dock` singleton attached to a fake dockview.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { command, commands, menus, resolve, type MenuItem, type ResolvedItem } from '../commands'
import { t } from '../i18n/index.svelte'
import { dock } from './dock.svelte'
import { fakeDockview, type Branch, type Leaf } from './fake-dockview'
import { PANEL_IDS, PRESETS, type PanelId } from './layouts'
import { layoutStore } from './saved-layouts.svelte'
import { dockLock, setDockLocked } from './lock.svelte'

const ctx = { recent: [], openRecent: () => {} }

function viewSub(labelKey: string): ResolvedItem[] {
  const view = menus.find((m) => m.id === 'view')!
  const sub = view.items(ctx).find((i): i is Extract<MenuItem, { kind: 'sub' }> => i.kind === 'sub' && i.labelKey === labelKey)
  expect(sub, labelKey).toBeTruthy()
  return resolve(sub!.items(ctx), ctx)
}
const items = (r: ResolvedItem[]) => r.filter((i): i is Extract<ResolvedItem, { type: 'item' }> => i.type === 'item')

let fake: ReturnType<typeof fakeDockview>
beforeEach(() => {
  fake = fakeDockview()
  dock.attach(fake, { title: (id) => t(`dock.panel.${id}`) })
  dock.restore(null)
  layoutStore.saved = {}
})

describe('View ▸ Panels', () => {
  it('panels submenu lists 9 panels with checked state', () => {
    const sub = viewSub('menu.view.panels')
    const panels = sub.slice(0, 9)
    expect(panels.map((i) => (i.type === 'item' ? i.label : i.type))).toEqual(PANEL_IDS.map((id) => t(`dock.panel.${id}`)))
    const shown: PanelId[] = ['sidebar', 'changes', 'diff', 'history']
    expect(items(panels).map((i) => i.checked)).toEqual(PANEL_IDS.map((id) => shown.includes(id)))
    // Checkboxes, not radio items.
    expect(items(panels).every((i) => !i.radio)).toBe(true)
    // …then a separator, "Show all panels" and "Reset to default layout".
    expect(sub[9]).toEqual({ type: 'sep' })
    expect(items(sub.slice(10, 12)).map((i) => i.label)).toEqual([t('cmd.view.panels.showAll'), t('cmd.view.panels.reset')])
    // The check follows the dock.
    dock.show('console')
    expect(items(viewSub('menu.view.panels'))[8].checked).toBe(true)
  })

  it('toggle hides then restores to same group', () => {
    const toggle = command('view.panel.history')
    expect(fake.getPanel('history')!.group.id).toBe('g-history')
    void toggle.run()
    expect(dock.isVisible('history')).toBe(false)
    expect(toggle.checked!()).toBe(false)
    void toggle.run()
    expect(dock.isVisible('history')).toBe(true)
    // Alone in its group: back as its own group, not a tab of the diff's.
    expect(fake.getPanel('history')!.group.id).not.toBe(fake.getPanel('diff')!.group.id)
    // A panel alone in its group comes back on the same side, same size.
    void command('view.panel.sidebar').run()
    void command('view.panel.sidebar').run()
    const first = (n: Branch | Leaf): string => ('views' in n.data ? (n as Leaf).data.views[0] : first((n as Branch).data[0] as Branch | Leaf))
    expect((fake.toJSON().grid.root as unknown as Branch).data.map((n) => first(n as Branch | Leaf))).toEqual(['sidebar', 'changes', 'diff'])
  })

  it('Show all panels / Reset to default layout', () => {
    void command('view.panels.showAll').run()
    // The projects panel exists only in list navigation (tabs is the default).
    for (const id of PANEL_IDS) expect(dock.isVisible(id), id).toBe(id !== 'projects')
    void command('view.panels.reset').run()
    expect(PANEL_IDS.filter((id) => dock.isVisible(id))).toEqual(['sidebar', 'changes', 'diff', 'history'])
  })

  it('showing a panel while a group is maximized restores the dock first', () => {
    dock.toggleMaximize('changes')
    expect(dock.maximized()).toBe(true)
    void command('view.panel.console').run()
    expect(dock.maximized()).toBe(false)
    expect(dock.isOnScreen('console')).toBe(true)
    // Bringing a visible panel of another group to the front restores too…
    dock.toggleMaximize('changes')
    dock.show('history')
    expect(dock.maximized()).toBe(false)
    // …but a panel of the maximized group itself keeps it maximized.
    dock.toggleMaximize('diff')
    dock.show('diff')
    expect(dock.maximized()).toBe(true)
  })

  it('a panel behind a maximized group is shown (dock restored) rather than hidden', () => {
    dock.show('console')
    dock.toggleMaximize('history')
    expect(dock.behindMaximized('console')).toBe(true)
    void command('view.panel.console').run()
    expect(dock.isVisible('console')).toBe(true)
    expect(dock.maximized()).toBe(false)
    expect(dock.isOnScreen('console')).toBe(true)
    // Not behind anything: the same item hides it.
    void command('view.panel.console').run()
    expect(dock.isVisible('console')).toBe(false)
    // A panel of the maximized group itself is hidden as usual.
    dock.toggleMaximize('changes')
    void command('view.panel.changes').run()
    expect(dock.isVisible('changes')).toBe(false)
  })

  it('Maximize panel / Restore acts on the focused panel’s group', () => {
    const max = command('view.maximizePanel')
    expect(max.label!()).toBe(t('cmd.view.panel.maximize'))
    void max.run()
    expect(dock.maximized()).toBe(true)
    expect(max.label!()).toBe(t('cmd.view.panel.restore'))
    void max.run()
    expect(dock.maximized()).toBe(false)
  })
})

describe('View ▸ Layout', () => {
  it('lists the presets (radio), the saved layouts, save / manage / reset', () => {
    layoutStore.saved = { Review: JSON.stringify(PRESETS.smartsvn()), Alpha: JSON.stringify(PRESETS.focusDiff()) }
    const sub = viewSub('menu.view.layout')
    const labels = sub.map((i) => (i.type === 'sep' ? '—' : i.label))
    expect(labels).toEqual([
      t('cmd.view.preset.classic'), t('cmd.view.preset.smartsvn'), t('cmd.view.preset.focusDiff'), '—',
      'Alpha', 'Review', '—',
      t('cmd.view.layout.saveAs'), t('cmd.view.layout.manage'), '—', t('cmd.view.layout.reset'), '—', t('cmd.view.layout.lock'),
    ])
    expect(items(sub).slice(0, 5).every((i) => i.radio)).toBe(true)
    // Nothing stored yet: Classic.
    expect(items(sub).map((i) => i.checked).slice(0, 5)).toEqual([true, false, false, false, false])
    void command('view.preset.smartsvn').run()
    expect(items(viewSub('menu.view.layout')).map((i) => i.checked).slice(0, 5)).toEqual([false, true, false, false, false])
    expect(dock.isVisible('dirs') && dock.isVisible('files') && dock.isVisible('console')).toBe(true)
    // A saved layout is checked once applied; the name travels with the current layout.
    items(viewSub('menu.view.layout'))[4].run()
    expect(items(viewSub('menu.view.layout')).map((i) => i.checked).slice(0, 5)).toEqual([false, false, false, false, true])
    expect(dock.current().name).toBe('saved:Review')
  })

  it('no saved layouts: no empty section', () => {
    const labels = viewSub('menu.view.layout').map((i) => (i.type === 'sep' ? '—' : i.label))
    expect(labels).toEqual([t('cmd.view.preset.classic'), t('cmd.view.preset.smartsvn'), t('cmd.view.preset.focusDiff'), '—', t('cmd.view.layout.saveAs'), t('cmd.view.layout.manage'), '—', t('cmd.view.layout.reset'), '—', t('cmd.view.layout.lock')])
  })
})

describe('the layout in use', () => {
  const checks = () => items(viewSub('menu.view.layout')).slice(0, 3).map((i) => i.checked)

  it('a change by the user un-names the layout; picking it again re-applies it', () => {
    void command('view.preset.smartsvn').run()
    expect(checks()).toEqual([false, true, false])
    // Resizing, switching tabs and maximizing keep the name.
    fake.getPanel('dirs')!.group.api.setSize({ width: 300 })
    dock.rememberSpots()
    dock.show('changes')
    dock.toggleMaximize('diff')
    dock.exitMaximized()
    expect(dock.state.active).toBe('preset:smartsvn')
    // Hiding a panel changes the arrangement.
    dock.hide('history')
    expect(dock.state.active).toBeNull()
    expect(checks()).toEqual([false, false, false])
    expect(dock.current().name).toBeUndefined()
    void command('view.preset.smartsvn').run()
    expect(dock.state.active).toBe('preset:smartsvn')
    expect(dock.isVisible('history')).toBe(true)
    // A move, or a panel dockview closed by itself (drag-and-drop) is a change too.
    dock.movePanel('console', 'within', 'diff')
    expect(dock.state.active).toBeNull()
    void command('view.preset.classic').run()
    fake.removePanel(fake.getPanel('history')!)
    dock.panelRemoved('history')
    expect(dock.state.active).toBeNull()
  })

  it('a layout loaded or saved is named; the host’s own panels while loading are not a change', () => {
    dock.restore(JSON.stringify(PRESETS.focusDiff()), { name: 'saved:Review' })
    expect(dock.state.active).toBe('saved:Review')
    dock.hide('console')
    expect(dock.state.active).toBeNull()
    dock.setActive('saved:Again') // "Save as" names what is on screen now
    dock.rememberSpots()
    expect(dock.state.active).toBe('saved:Again')
    dock.show('console')
    expect(dock.state.active).toBeNull()
  })
})

describe('palette panel commands', () => {
  it('"Show/hide panel …" and "Move panel … to…" exist for every panel', () => {
    for (const id of PANEL_IDS) {
      expect(command(`view.panel.${id}`).paletteLabel!()).toBe(t('cmd.view.panel.toggleNamed', { name: t(`dock.panel.${id}`) }))
      expect(command(`view.move.${id}`).label!()).toBe(t('cmd.view.moveNamed', { name: t(`dock.panel.${id}`) }))
    }
    // Moving needs the panel on screen and somewhere to go.
    expect(command('view.move.console').enabled!()).toBe(false)
    expect(command('view.move.changes').enabled!()).toBe(true)
    // None of them takes a shortcut.
    expect(commands.filter((c) => /^view\.(panel|move|preset)\./.test(c.id) && c.shortcut)).toEqual([])
  })

  it('move targets: each side of every other visible panel, or a tab with it', () => {
    const targets = dock.moveTargets('history')
    expect(targets.filter((x) => x.ref === 'diff').map((x) => x.position)).toEqual(['left', 'right', 'above', 'below', 'within'])
    expect(targets.filter((x) => x.ref === 'sidebar').map((x) => x.position)).toEqual(['left', 'right', 'above', 'below', 'within'])
    expect(targets.some((x) => x.ref === 'history' || x.ref === 'console')).toBe(false)
    dock.movePanel('history', 'below', 'changes')
    const root = fake.toJSON().grid.root as unknown as Branch
    expect(JSON.stringify(root)).toContain('"history"')
    expect(fake.getPanel('history')!.group.id).not.toBe('g-history')
  })

  it('move targets are listed once per group, named by its front panel', () => {
    // Diff and history in one group (history moved onto the diff) — its sides are one place, named by the front tab.
    dock.movePanel('history', 'within', 'diff')
    const targets = dock.moveTargets('sidebar')
    expect(targets.filter((x) => x.ref === 'history')).toEqual([])
    expect(targets.filter((x) => x.ref === 'diff').map((x) => x.position)).toEqual(['left', 'right', 'above', 'below', 'within'])
    dock.show('history')
    expect(dock.moveTargets('sidebar').filter((x) => x.ref === 'history').length).toBe(5)
    expect(dock.moveTargets('sidebar').filter((x) => x.ref === 'diff')).toEqual([])
    // The moving panel's own group (alone in it): no targets there.
    expect(dock.moveTargets('sidebar').some((x) => x.ref === 'sidebar')).toBe(false)
    expect(dock.moveTargets('sidebar').length).toBe(10)
  })
})

describe('Lock Layout', () => {
  it('toggles the lock (checked), keeps it in localStorage and turns off "Move panel to…"', () => {
    const store = new Map<string, string>()
    vi.stubGlobal('localStorage', { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) })
    setDockLocked(false)
    const lock = command('view.layout.lock')
    expect(lock.checked?.()).toBe(false)
    expect(command('view.move.history').enabled?.()).toBe(true)
    lock.run()
    expect(dockLock.on).toBe(true)
    expect(lock.checked?.()).toBe(true)
    expect(localStorage.getItem('sh.dock.locked')).toBe('1')
    expect(command('view.move.history').enabled?.()).toBe(false)
    lock.run()
    expect(dockLock.on).toBe(false)
    expect(localStorage.getItem('sh.dock.locked')).toBe('0')
    vi.unstubAllGlobals()
  })
})
