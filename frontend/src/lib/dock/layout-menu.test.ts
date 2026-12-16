// View ▸ Panels / View ▸ Layout menu model and the palette's panel commands (Task 7, spec §5.4),
// driven against the app's `dock` singleton attached to a fake dockview.
import { beforeEach, describe, expect, it } from 'vitest'
import { command, commands, menus, resolve, type MenuItem, type ResolvedItem } from '../commands'
import { t } from '../i18n/index.svelte'
import { dock } from './dock.svelte'
import { fakeDockview, type Branch, type Leaf } from './fake-dockview'
import { PANEL_IDS, PRESETS, type PanelId } from './layouts'
import { layoutStore } from './saved-layouts.svelte'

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
    expect(fake.getPanel('history')!.group.id).toBe('g-diff')
    void toggle.run()
    expect(dock.isVisible('history')).toBe(false)
    expect(toggle.checked!()).toBe(false)
    void toggle.run()
    expect(dock.isVisible('history')).toBe(true)
    expect(fake.getPanel('history')!.group.id).toBe('g-diff')
    // A panel alone in its group comes back on the same side, same size.
    void command('view.panel.sidebar').run()
    void command('view.panel.sidebar').run()
    expect((fake.toJSON().grid.root as unknown as Branch).data.map((n) => (n as Leaf).data.views[0])).toEqual(['sidebar', 'changes', 'diff'])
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
    dock.show('history')
    expect(dock.maximized()).toBe(true)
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
      t('cmd.view.layout.saveAs'), t('cmd.view.layout.manage'), '—', t('cmd.view.layout.reset'),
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
    expect(labels).toEqual([t('cmd.view.preset.classic'), t('cmd.view.preset.smartsvn'), t('cmd.view.preset.focusDiff'), '—', t('cmd.view.layout.saveAs'), t('cmd.view.layout.manage'), '—', t('cmd.view.layout.reset')])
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
    // history shares the diff's group: no "tab with Diff", but its sides are targets.
    expect(targets.filter((x) => x.ref === 'diff').map((x) => x.position)).toEqual(['left', 'right', 'above', 'below'])
    expect(targets.filter((x) => x.ref === 'sidebar').map((x) => x.position)).toEqual(['left', 'right', 'above', 'below', 'within'])
    expect(targets.some((x) => x.ref === 'history' || x.ref === 'console')).toBe(false)
    dock.movePanel('history', 'below', 'changes')
    const root = fake.toJSON().grid.root as unknown as Branch
    expect(JSON.stringify(root)).toContain('"history"')
    expect(fake.getPanel('history')!.group.id).not.toBe('g-diff')
  })
})
