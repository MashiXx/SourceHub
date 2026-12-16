// Layout presets, saved layouts, View ▸ Panels show/hide and "Move panel to…" (spec §5.4, Task 7).
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const tab = (page: Page, name: string) => page.locator('.dv-tab', { has: page.locator('.sh-dock-tab', { hasText: new RegExp(`^${name}$`) }) })
/** Panel ids per group, in DOM order. */
const groups = (page: Page) =>
  page.evaluate(() => [...document.querySelectorAll('.dv-groupview')].map((g) => [...g.querySelectorAll('.dv-tab')].map((t) => (t as HTMLElement).dataset.tabPanelId)))
const groupOf = (page: Page, id: string) => page.locator('.dv-groupview', { has: page.locator(`[data-tab-panel-id="${id}"]`) })
const box = async (l: ReturnType<Page['locator']>) => (await l.boundingBox())!
const dockBox = (page: Page) => box(page.locator('main.dock-host'))
const CLASSIC = [['sidebar'], ['changes'], ['diff', 'history']]
const SMARTSVN = [['dirs', 'sidebar', 'changes', 'history'], ['files'], ['diff'], ['console']]

async function waitClassic(page: Page) {
  await expect(tab(page, 'Changes')).toBeVisible()
  await expect.poll(() => groups(page)).toEqual(CLASSIC)
  await expect(page.getByRole('listbox', { name: 'Unstaged files', exact: true })).toBeVisible()
}

/** Closes every open menu (Escape steps back one level at a time). */
async function closeMenus(page: Page) {
  for (let i = 0; i < 4 && (await page.getByRole('menu').count()); i++) await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
}

/** Opens View ▸ <sub> and returns that submenu. */
async function viewSub(page: Page, sub: 'Panels' | 'Layout') {
  await closeMenus(page)
  await page.getByRole('menuitem', { name: 'View', exact: true }).click()
  await page.getByRole('menuitem', { name: sub, exact: true }).hover()
  const menu = page.getByRole('menu', { name: sub, exact: true })
  await expect(menu).toBeVisible()
  return menu
}
const panelsItem = async (page: Page, name: string) => (await viewSub(page, 'Panels')).getByRole('menuitemcheckbox', { name, exact: true })

async function preset(page: Page, name: 'Classic' | 'SmartSVN Style' | 'Focus on Diff') {
  await (await viewSub(page, 'Layout')).getByRole('menuitemradio', { name, exact: true }).click()
}

async function saveAs(page: Page, name: string) {
  await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Save Current Layout As…' }).click()
  const dlg = page.getByRole('dialog', { name: 'Save Current Layout' })
  await expect(dlg).toBeVisible()
  await dlg.getByLabel('Layout name').fill(name)
  await dlg.getByLabel('Layout name').press('Enter')
  return dlg
}

test.describe('layouts', () => {
  test('View > Panels unchecks console and re-check restores it at the same place', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await preset(page, 'SmartSVN Style')
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    const before = await box(groupOf(page, 'console'))
    const item = await panelsItem(page, 'Console')
    await expect(item).toHaveAttribute('aria-checked', 'true')
    await item.click()
    await expect(tab(page, 'Console')).toBeHidden()
    await expect.poll(() => groups(page)).toEqual(SMARTSVN.slice(0, 3))
    const again = await panelsItem(page, 'Console')
    await expect(again).toHaveAttribute('aria-checked', 'false')
    await again.click()
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    // Same place: across the bottom of the dock, same height.
    const after = await box(groupOf(page, 'console'))
    expect(Math.abs(after.width - before.width)).toBeLessThan(4)
    expect(Math.abs(after.height - before.height)).toBeLessThan(4)
    expect(Math.abs(after.y - before.y)).toBeLessThan(4)
    // A panel sharing a group comes back as a tab of that group.
    await (await panelsItem(page, 'History')).click()
    await expect.poll(() => groups(page)).toEqual([['dirs', 'sidebar', 'changes'], ['files'], ['diff'], ['console']])
    await (await panelsItem(page, 'History')).click()
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    // The ✕ on a tab unticks it too.
    await tab(page, 'Files').hover()
    await tab(page, 'Files').locator('.sh-dock-tab-close').click()
    await expect(await panelsItem(page, 'Files')).toHaveAttribute('aria-checked', 'false')
  })

  test('apply SmartSVN preset shows dirs/files/console', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await preset(page, 'SmartSVN Style')
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    for (const name of ['Folders', 'Files', 'Diff', 'Console']) await expect(tab(page, name)).toBeVisible()
    await expect(page.locator('[data-dock-panel="dirs"]')).toBeVisible()
    await expect(page.locator('[data-dock-panel="files"]')).toBeVisible()
    await expect(page.locator('[data-dock-panel="console"]')).toBeVisible()
    // Geometry: folders 260 px wide, the diff 40 % under the files, the console 180 px (+ its tab strip).
    const d = await dockBox(page)
    expect(Math.abs((await box(groupOf(page, 'dirs'))).width - 260)).toBeLessThan(4)
    const files = await box(groupOf(page, 'files'))
    const diff = await box(groupOf(page, 'diff'))
    expect(diff.y).toBeGreaterThan(files.y + files.height - 4)
    expect(Math.abs(diff.height / (files.height + diff.height) - 0.4)).toBeLessThan(0.03)
    const con = await box(groupOf(page, 'console'))
    expect(Math.abs(con.height - 212)).toBeLessThan(4)
    expect(Math.abs(con.width - d.width)).toBeLessThan(4)
    // The radio mark follows.
    const menu = await viewSub(page, 'Layout')
    await expect(menu.getByRole('menuitemradio', { name: 'SmartSVN Style' })).toHaveAttribute('aria-checked', 'true')
    await expect(menu.getByRole('menuitemradio', { name: 'Classic' })).toHaveAttribute('aria-checked', 'false')
    // Focus on diff: changes 260 | diff, history beside changes, a 120 px console.
    await preset(page, 'Focus on Diff')
    await expect.poll(() => groups(page)).toEqual([['changes', 'history'], ['diff'], ['console']])
    expect(Math.abs((await box(groupOf(page, 'changes'))).width - 260)).toBeLessThan(4)
    expect(Math.abs((await box(groupOf(page, 'console'))).height - 152)).toBeLessThan(4)
  })

  test('after a preset the View radio matches the screen; Ctrl+1 always brings Changes forward', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const viewRadio = async (name: string) => {
      await closeMenus(page)
      await page.getByRole('menuitem', { name: 'View', exact: true }).click()
      const checked = await page.getByRole('menuitemradio', { name: new RegExp(`^${name}`) }).getAttribute('aria-checked')
      await closeMenus(page)
      return checked
    }
    await preset(page, 'SmartSVN Style')
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    // Folders and Files are up front: the view is Explorer.
    await expect(page.locator('[data-dock-panel="dirs"]')).toBeVisible()
    expect(await viewRadio('Explorer')).toBe('true')
    expect(await viewRadio('Local Changes')).toBe('false')
    await page.keyboard.press('Control+1')
    await expect(page.locator('[data-dock-panel="changes"]')).toBeVisible()
    await expect(page.locator('[data-dock-panel="dirs"]')).toBeHidden()
    expect(await viewRadio('Local Changes')).toBe('true')
    // Already the view: Ctrl+1 still brings the panel forward (here: back from hidden).
    await tab(page, 'Changes').hover()
    await tab(page, 'Changes').locator('.sh-dock-tab-close').click()
    await expect(tab(page, 'Changes')).toHaveCount(0)
    await page.keyboard.press('Control+1')
    await expect(page.locator('[data-dock-panel="changes"]')).toBeVisible()
    // Focus on diff: the diff is the active group: Local Changes.
    await preset(page, 'Focus on Diff')
    await expect.poll(() => groups(page)).toEqual([['changes', 'history'], ['diff'], ['console']])
    expect(await viewRadio('Local Changes')).toBe('true')
  })

  test('a layout changed by the user is no longer checked; picking it again re-applies it', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await preset(page, 'SmartSVN Style')
    const smart = async () => (await viewSub(page, 'Layout')).getByRole('menuitemradio', { name: 'SmartSVN Style' })
    await expect(await smart()).toHaveAttribute('aria-checked', 'true')
    await (await panelsItem(page, 'History')).click()
    await expect.poll(() => groups(page)).toEqual([['dirs', 'sidebar', 'changes'], ['files'], ['diff'], ['console']])
    await expect(await smart()).toHaveAttribute('aria-checked', 'false')
    await (await smart()).click()
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    await expect(await smart()).toHaveAttribute('aria-checked', 'true')
  })

  test('save as "Review" then switch presets and back restores it', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await preset(page, 'SmartSVN Style')
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    await (await panelsItem(page, 'History')).click()
    const review = [['dirs', 'sidebar', 'changes'], ['files'], ['diff'], ['console']]
    await expect.poll(() => groups(page)).toEqual(review)
    const dlg = await saveAs(page, 'Review')
    await expect(dlg).toBeHidden()
    await expect(page.getByText('Layout “Review” saved')).toBeVisible()
    await preset(page, 'Classic')
    await expect.poll(() => groups(page)).toEqual(CLASSIC)
    const menu = await viewSub(page, 'Layout')
    await expect(menu.getByRole('menuitemradio', { name: 'Review' })).toHaveAttribute('aria-checked', 'false')
    await menu.getByRole('menuitemradio', { name: 'Review' }).click()
    await expect.poll(() => groups(page)).toEqual(review)
    await expect((await viewSub(page, 'Layout')).getByRole('menuitemradio', { name: 'Review' })).toHaveAttribute('aria-checked', 'true')
    // Saving under the same name asks before replacing it.
    await preset(page, 'Focus on Diff')
    const again = await saveAs(page, 'Review')
    await expect(again.getByText('A layout named “Review” already exists. Replace it?')).toBeVisible()
    await expect(again.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await again.getByRole('button', { name: 'Replace' }).click()
    await expect(again).toBeHidden()
    await preset(page, 'Classic')
    await (await viewSub(page, 'Layout')).getByRole('menuitemradio', { name: 'Review' }).click()
    await expect.poll(() => groups(page)).toEqual([['changes', 'history'], ['diff'], ['console']])
    // Saved layouts survive a restart.
    await page.waitForTimeout(700)
    await page.reload()
    await expect.poll(() => groups(page)).toEqual([['changes', 'history'], ['diff'], ['console']])
    await expect((await viewSub(page, 'Layout')).getByRole('menuitemradio', { name: 'Review' })).toHaveAttribute('aria-checked', 'true')
  })

  test('rename/delete saved layout', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await expect((await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Manage Layouts…' })).toHaveAttribute('aria-disabled', 'true')
    await closeMenus(page)
    await saveAs(page, 'Review')
    await expect(page.getByRole('dialog')).toBeHidden()
    await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Manage Layouts…' }).click()
    const dlg = page.getByRole('dialog', { name: 'Manage Layouts' })
    await expect(dlg.getByText('in use')).toBeVisible()
    await dlg.getByRole('button', { name: 'Rename layout Review' }).click()
    const field = dlg.getByLabel('New name for “Review”')
    await expect(field).toBeFocused()
    await field.fill('Code review')
    await field.press('Enter')
    await expect(dlg.getByText('Code review', { exact: true })).toBeVisible()
    await expect(dlg.getByRole('button', { name: 'Rename layout Code review' })).toBeFocused()
    // A name that is taken is refused with a message.
    await saveTwo(page, dlg)
    await dlg.getByRole('button', { name: 'Rename layout Other' }).click()
    await dlg.getByLabel('New name for “Other”').fill('Code review')
    await dlg.getByLabel('New name for “Other”').press('Enter')
    await expect(dlg.getByRole('alert')).toContainText('A layout named “Code review” already exists')
    await page.keyboard.press('Escape') // cancels the rename, not the dialog
    await expect(dlg).toBeVisible()
    // Delete asks first.
    await dlg.getByRole('button', { name: 'Delete layout Other' }).click()
    await expect(dlg.getByText('Delete the layout “Other”?')).toBeVisible()
    await dlg.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(dlg.getByText('Other', { exact: true })).toBeHidden()
    await page.keyboard.press('Escape')
    await expect(dlg).toBeHidden()
    const menu = await viewSub(page, 'Layout')
    await expect(menu.getByRole('menuitemradio', { name: 'Code review' })).toBeVisible()
    await expect(menu.getByRole('menuitemradio', { name: 'Review', exact: true })).toHaveCount(0)
    await expect(menu.getByRole('menuitemradio', { name: 'Other' })).toHaveCount(0)
    // Renamed and deleted for good (the backend store).
    const saved = await page.evaluate(() => Object.keys(JSON.parse(localStorage.getItem('sh.mock.layouts') ?? '{}').saved ?? {}))
    expect(saved).toEqual(['Code review'])
  })

  test('Show all panels', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await (await viewSub(page, 'Panels')).getByRole('menuitem', { name: 'Show All Panels' }).click()
    const ids = async () => (await groups(page)).flat().sort()
    // Every panel but Projects (list navigation only).
    await expect.poll(ids).toEqual(['changes', 'commit-detail', 'console', 'diff', 'dirs', 'files', 'history', 'sidebar'])
    const menu = await viewSub(page, 'Panels')
    for (const name of ['Navigation', 'Changes', 'Diff', 'History', 'Commit details', 'Folders', 'Files', 'Console']) {
      await expect(menu.getByRole('menuitemcheckbox', { name, exact: true })).toHaveAttribute('aria-checked', 'true')
    }
    await expect(menu.getByRole('menuitemcheckbox', { name: 'Projects', exact: true })).toHaveAttribute('aria-disabled', 'true')
    // The View ▸ Console mark follows the console panel.
    await closeMenus(page)
    await page.getByRole('menuitem', { name: 'View', exact: true }).click()
    await expect(page.getByRole('menuitemcheckbox', { name: /^Console/ })).toHaveAttribute('aria-checked', 'true')
  })

  test('reset to default', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await preset(page, 'SmartSVN Style')
    await expect.poll(() => groups(page)).toEqual(SMARTSVN)
    await (await viewSub(page, 'Panels')).getByRole('menuitem', { name: 'Reset to Default Layout' }).click()
    await expect.poll(() => groups(page)).toEqual(CLASSIC)
    await preset(page, 'Focus on Diff')
    await expect.poll(() => groups(page)).not.toEqual(CLASSIC)
    await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Restore Default' }).click()
    await expect.poll(() => groups(page)).toEqual(CLASSIC)
    await expect((await viewSub(page, 'Layout')).getByRole('menuitemradio', { name: 'Classic' })).toHaveAttribute('aria-checked', 'true')
  })

  test('move panel via palette', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await page.keyboard.press('Control+Shift+P')
    const pal = page.getByRole('dialog', { name: 'Command palette' })
    await pal.getByRole('combobox').fill('move panel history')
    await expect(pal.getByRole('option').first()).toContainText('Move Panel History To…')
    await page.keyboard.press('Enter')
    const moving = page.getByRole('dialog', { name: 'Move the History panel to' })
    await expect(moving).toBeVisible()
    // Every side of each other visible panel; no "tab with Diff" (it already is one).
    await expect(moving.getByRole('option', { name: 'Tab with Navigation' })).toBeVisible()
    await expect(moving.getByRole('option', { name: 'Tab with Diff' })).toHaveCount(0)
    await moving.getByRole('combobox').fill('below changes')
    await expect(moving.getByRole('option').first()).toHaveText('Below Changes')
    await page.keyboard.press('Enter')
    await expect(moving).toBeHidden()
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
    const c = await box(groupOf(page, 'changes'))
    const h = await box(groupOf(page, 'history'))
    expect(h.y).toBeGreaterThan(c.y + c.height - 4)
    expect(Math.abs(h.x - c.x)).toBeLessThan(4)
    // …and as a tab of another group. A hidden panel has nothing to move.
    await page.keyboard.press('Control+Shift+P')
    await pal.getByRole('combobox').fill('move panel')
    await expect(pal.getByRole('option', { name: /Move Panel Navigation/ })).toBeVisible()
    await expect(pal.getByRole('option', { name: /Move Panel Console/ })).toHaveCount(0)
    await pal.getByRole('combobox').fill('move panel navigation')
    await expect(pal.getByRole('option').first()).toContainText('Move Panel Navigation To…')
    await page.keyboard.press('Enter')
    const nav = page.getByRole('dialog', { name: 'Move the Navigation panel to' })
    await nav.getByRole('combobox').fill('tab with diff')
    await expect(nav.getByRole('option').first()).toHaveText('Tab with Diff')
    await page.keyboard.press('Enter')
    await expect.poll(() => groups(page)).toEqual([['changes'], ['history'], ['diff', 'sidebar']])
  })

  test('layout dialog blocks global shortcuts', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Save Current Layout As…' }).click()
    const dlg = page.getByRole('dialog', { name: 'Save Current Layout' })
    await expect(dlg.getByLabel('Layout name')).toBeFocused()
    await page.keyboard.press('Control+Shift+Y')
    await page.keyboard.press('Control+2')
    await page.keyboard.press('Control+Shift+P')
    await page.keyboard.press('F6')
    await page.waitForTimeout(200)
    await expect(page.getByRole('dialog', { name: 'Command palette' })).toHaveCount(0)
    await expect(tab(page, 'Console')).toHaveCount(0)
    expect(await groups(page)).toEqual(CLASSIC)
    await expect(dlg.getByLabel('Layout name')).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(dlg).toBeHidden()
    // The manage dialog too.
    await saveAs(page, 'Review')
    await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Manage Layouts…' }).click()
    await expect(page.getByRole('dialog', { name: 'Manage Layouts' })).toBeVisible()
    await page.keyboard.press('Control+Shift+P')
    await expect(page.getByRole('dialog', { name: 'Command palette' })).toHaveCount(0)
  })

  test('a maximized group: View > Panels shows panels over it, Maximize Panel / Restore, Esc in a list menu', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const d = await dockBox(page)
    const changesWidth = async () => (await box(groupOf(page, 'changes'))).width
    // Maximize from the menu acts on the focused panel's group.
    await page.getByRole('listbox', { name: 'Unstaged files', exact: true }).getByRole('option').first().click()
    await (await viewSub(page, 'Panels')).getByRole('menuitem', { name: 'Maximize Panel' }).click()
    await expect.poll(async () => Math.abs((await changesWidth()) - d.width)).toBeLessThan(4)
    // Esc that closes a file's context menu leaves the group maximized.
    await page.getByRole('listbox', { name: 'Unstaged files', exact: true }).getByRole('option').first().click({ button: 'right' })
    await expect(page.getByRole('menu').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toHaveCount(0)
    await page.waitForTimeout(150)
    expect(Math.abs((await changesWidth()) - d.width)).toBeLessThan(4)
    // Restore from the menu.
    await (await viewSub(page, 'Panels')).getByRole('menuitem', { name: 'Restore Panel' }).click()
    await expect.poll(changesWidth).toBeLessThan(d.width - 300)
    // Showing a panel while maximized restores the dock first, so it is on screen.
    await tab(page, 'Changes').dblclick()
    await expect.poll(async () => Math.abs((await changesWidth()) - d.width)).toBeLessThan(4)
    await (await panelsItem(page, 'Console')).click()
    await expect(page.locator('[data-dock-panel="console"]')).toBeVisible()
    await expect.poll(changesWidth).toBeLessThan(d.width - 300)
    // Ctrl+Shift+Y too: the console (in the layout, behind the maximized group) comes back on screen.
    await tab(page, 'Diff').dblclick()
    await expect(page.locator('[data-dock-panel="console"]')).toBeHidden()
    await page.keyboard.press('Control+Shift+Y')
    await expect(page.locator('[data-dock-panel="console"]')).toBeVisible()
    await expect(groupOf(page, 'changes')).toBeVisible()
    // View ▸ Panels ▸ Console too: behind a maximized History it is shown, not removed.
    await tab(page, 'History').dblclick()
    await expect(page.locator('[data-dock-panel="console"]')).toBeHidden()
    const item = await panelsItem(page, 'Console')
    await expect(item).toHaveAttribute('aria-checked', 'true')
    await item.click()
    await expect(page.locator('[data-dock-panel="console"]')).toBeVisible()
    await expect(groupOf(page, 'changes')).toBeVisible()
    await expect(await panelsItem(page, 'Console')).toHaveAttribute('aria-checked', 'true')
  })
})

/** Saves a second layout ("Other") while the manage dialog is open: close it, save, reopen. */
async function saveTwo(page: Page, dlg: ReturnType<Page['getByRole']>) {
  await dlg.getByRole('button', { name: 'Close' }).click()
  await saveAs(page, 'Other')
  await expect(page.getByRole('dialog')).toBeHidden()
  await (await viewSub(page, 'Layout')).getByRole('menuitem', { name: 'Manage Layouts…' }).click()
  await expect(dlg).toBeVisible()
}
