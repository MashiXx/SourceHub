// Project manager: View ▸ Project Navigation (tabs | list), the Projects panel (switching, groups,
// drag to arrange, missing folders), Ctrl+Shift+O "Switch project" and the list-mode open limit.
import { expect, test, type Page } from '@playwright/test'
import { calls, open, spy, waitCalls } from './helpers'

const panel = (page: Page) => page.getByRole('region', { name: 'Projects panel' })
const tree = (page: Page) => page.getByRole('tree', { name: 'Project list' })
/** A project row by its display name (the accessible name starts with it). */
const row = (page: Page, name: string) => tree(page).getByRole('treeitem', { name: new RegExp(`^${name}(,|$)`) })
const group = (page: Page, name: string) => tree(page).getByRole('treeitem', { name, exact: true })

async function setNav(page: Page, nav: 'Tabs' | 'List') {
  await page.getByRole('menuitem', { name: 'View' }).click()
  await page.getByRole('menuitem', { name: /^Project Navigation/ }).hover()
  await page.getByRole('menuitemradio', { name: new RegExp(`^${nav}`) }).click()
}

/** Opens in list navigation with the mock's four restored repos. */
async function openList(page: Page, query = '') {
  const errors = await open(page, ['nav=list', query].filter(Boolean).join('&'))
  await expect(row(page, 'SourceHub')).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
  return errors
}

/** Drags with real pointer moves (the panel uses pointer events, not HTML5 drag and drop). */
async function dragTo(page: Page, from: import('@playwright/test').Locator, to: import('@playwright/test').Locator, where: 'top' | 'middle' | 'bottom' = 'middle') {
  const a = (await from.boundingBox())!
  const b = (await to.boundingBox())!
  const y = where === 'top' ? b.y + 4 : where === 'bottom' ? b.y + b.height - 4 : b.y + b.height / 2
  await page.mouse.move(a.x + 30, a.y + a.height / 2)
  await page.mouse.down()
  await page.mouse.move(a.x + 30, a.y + a.height / 2 + 8, { steps: 3 })
  await page.mouse.move(b.x + 30, y, { steps: 8 })
  await page.mouse.up()
}

test.describe('project manager', () => {
  test('switch to list mode hides tabs and shows panel', async ({ page }) => {
    const errors = await open(page)
    await expect(page.getByRole('tab')).toHaveCount(4)
    await expect(panel(page)).toHaveCount(0)
    await spy(page, ['SetProjectNav', 'CloseRepo'])
    await setNav(page, 'List')
    await expect(page.getByRole('tab')).toHaveCount(0)
    await expect(panel(page)).toBeVisible()
    await waitCalls(page, 'SetProjectNav')
    expect(await calls(page, 'SetProjectNav')).toEqual([['list']])
    // Seeded from the recent list; open repos are marked, the active one is selected.
    await expect(row(page, 'SourceHub')).toHaveAttribute('aria-selected', 'true')
    await expect(row(page, 'SourceHub')).toHaveAccessibleName(/GIT, main, Open, Uncommitted changes/)
    await expect(row(page, 'legacy-svn')).toHaveAccessibleName(/SVN/)
    await expect(tree(page).getByRole('treeitem')).toHaveCount(5)
    // Nothing was closed by the switch.
    expect(await calls(page, 'CloseRepo')).toEqual([])
    expect(errors).toEqual([])
  })

  test('click switches repo; state kept (selected file preserved)', async ({ page }) => {
    await openList(page)
    const unstaged = page.getByRole('listbox', { name: 'Unstaged files', exact: true })
    await unstaged.getByRole('option', { name: /app\.go/ }).click()
    await expect(unstaged.getByRole('option', { name: /app\.go/ })).toHaveAttribute('aria-selected', 'true')
    await row(page, 'legacy-svn').click()
    await expect(row(page, 'legacy-svn')).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('tabpanel', { name: 'legacy-svn' })).toBeVisible()
    await expect(page.getByRole('tabpanel', { name: 'SourceHub' })).toBeHidden()
    await row(page, 'SourceHub').click()
    await expect(row(page, 'SourceHub')).toHaveAttribute('aria-selected', 'true')
    await expect(unstaged.getByRole('option', { name: /app\.go/ })).toHaveAttribute('aria-selected', 'true')
    // Keyboard: arrows move focus between rows, Enter switches.
    await row(page, 'SourceHub').focus()
    await page.keyboard.press('ArrowDown')
    await expect(row(page, 'web-portal')).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(row(page, 'web-portal')).toHaveAttribute('aria-selected', 'true')
  })

  test('drag project into group persists after reload', async ({ page }) => {
    await openList(page)
    await spy(page, ['SaveProjects'])
    await panel(page).getByRole('button', { name: 'New group' }).click()
    const name = tree(page).getByRole('textbox', { name: 'Group name' })
    await expect(name).toBeFocused()
    await name.fill('Clients')
    await name.press('Enter')
    await expect(group(page, 'Clients')).toBeVisible()
    await dragTo(page, row(page, 'web-portal'), group(page, 'Clients'))
    // The project now sits under the group (level 2 below its header) …
    await expect(row(page, 'web-portal')).toHaveAttribute('aria-level', '2')
    const items = tree(page).getByRole('treeitem')
    await expect(items.nth(0)).toHaveAccessibleName('Clients')
    await expect(items.nth(1)).toHaveAccessibleName(/^web-portal/)
    // … reorder by drag inside the unsorted group: legacy-svn above SourceHub.
    await dragTo(page, row(page, 'legacy-svn'), row(page, 'SourceHub'), 'top')
    await expect(items.nth(3)).toHaveAccessibleName(/^legacy-svn/)
    await waitCalls(page, 'SaveProjects')
    await page.waitForTimeout(400) // debounce flushed
    await page.reload()
    await expect(group(page, 'Clients')).toBeVisible()
    const after = tree(page).getByRole('treeitem')
    await expect(after.nth(1)).toHaveAccessibleName(/^web-portal/)
    await expect(after.nth(3)).toHaveAccessibleName(/^legacy-svn/)
    await expect(after.nth(4)).toHaveAccessibleName(/^SourceHub/)
  })

  test('create/rename/delete group', async ({ page }) => {
    await openList(page)
    await panel(page).getByRole('button', { name: 'New group' }).click()
    await tree(page).getByRole('textbox', { name: 'Group name' }).fill('Work')
    await page.keyboard.press('Enter')
    await expect(group(page, 'Work')).toBeFocused()
    // Keyboard move into the group: context menu (Shift+F10) on a project.
    await row(page, 'new-thing').focus()
    await page.keyboard.press('Shift+F10')
    await page.getByRole('menuitem', { name: 'Move to “Work”' }).click()
    await expect(row(page, 'new-thing')).toHaveAttribute('aria-level', '2')
    await expect(tree(page).getByRole('treeitem').nth(1)).toHaveAccessibleName(/^new-thing/)
    // Rename with F2.
    await group(page, 'Work').focus()
    await page.keyboard.press('F2')
    await tree(page).getByRole('textbox', { name: 'Group name' }).fill('Office')
    await page.keyboard.press('Enter')
    await expect(group(page, 'Office')).toBeVisible()
    // Collapse / expand.
    await group(page, 'Office').click()
    await expect(group(page, 'Office')).toHaveAttribute('aria-expanded', 'false')
    await expect(row(page, 'new-thing')).toHaveCount(0)
    await page.keyboard.press('ArrowRight')
    await expect(row(page, 'new-thing')).toBeVisible()
    // Delete: members go back to unsorted (and the group headers disappear with the last group).
    await group(page, 'Office').click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Delete Group' }).click()
    await expect(group(page, 'Office')).toHaveCount(0)
    await expect(row(page, 'new-thing')).toHaveAttribute('aria-level', '1')
    await expect(tree(page).getByRole('treeitem')).toHaveCount(5)
  })

  test('missing project row offers Locate/Remove', async ({ page }) => {
    await openList(page, 'manyprojects')
    const missing = row(page, 'thư viện tiện ích')
    await expect(missing).toHaveAccessibleName(/Folder not found/)
    await spy(page, ['RelocateProject', 'OpenRepo'])
    await missing.click({ button: 'right' })
    const menu = page.getByRole('menu')
    await expect(menu.getByRole('menuitem')).toHaveText(['Locate Folder…', 'Remove from List'])
    // Locate: the picked folder is a working copy → the row is no longer missing; the entry that
    // already listed that folder (proj-01) gives way to it.
    await page.evaluate(() => ((window as any).__mock.pickFolder = 'D:\\work\\proj-01'))
    await menu.getByRole('menuitem', { name: 'Locate Folder…' }).click()
    await waitCalls(page, 'RelocateProject')
    expect((await calls(page, 'RelocateProject'))[0]).toEqual(['C:\\Users\\dev\\Projects\\thư viện tiện ích', 'D:\\work\\proj-01'])
    await expect(row(page, 'thư viện tiện ích')).not.toHaveAccessibleName(/Folder not found/)
    await expect(row(page, 'proj-01')).toHaveCount(0)
    expect(await calls(page, 'OpenRepo')).toEqual([])

    // Without ?manyprojects that folder does not exist: the row is missing again; Remove drops it.
    await page.goto('?lang=en&nav=list')
    const gone = row(page, 'thư viện tiện ích')
    await expect(gone).toHaveAccessibleName(/Folder not found/)
    await gone.click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Remove from List' }).click()
    await expect(row(page, 'thư viện tiện ích')).toHaveCount(0)
    await expect(row(page, 'SourceHub')).toBeVisible()
  })

  test('Ctrl+Shift+O palette switches project', async ({ page }) => {
    await open(page) // tabs mode: the palette works in both modes
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
    await page.keyboard.press('Control+Shift+O')
    const dlg = page.getByRole('dialog', { name: 'Switch project' })
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('option').first()).toContainText('SourceHub')
    // Missing folders are not offered.
    await expect(dlg.getByRole('option', { name: /thư viện/ })).toHaveCount(0)
    await page.keyboard.type('legacy')
    await expect(dlg.getByRole('option').first()).toContainText('legacy-svn')
    await page.keyboard.press('Enter')
    await expect(dlg).toBeHidden()
    await expect(page.getByRole('tab', { name: /legacy-svn/ })).toHaveAttribute('aria-selected', 'true')
  })

  test('11th open repo closes LRU', async ({ page }) => {
    await openList(page, 'manyprojects')
    await spy(page, ['CloseRepo', 'OpenRepo'])
    // Visit the restored repos so new-thing is the least recently used one.
    for (const n of ['new-thing', 'legacy-svn', 'web-portal', 'SourceHub']) await row(page, n).click()
    // 4 open + proj-01 … proj-06 = 10: nothing closes.
    for (let i = 1; i <= 6; i++) {
      await row(page, `proj-0${i}`).click()
      await expect(row(page, `proj-0${i}`)).toHaveAttribute('aria-selected', 'true')
    }
    expect(await calls(page, 'CloseRepo')).toEqual([])
    await expect(tree(page).getByRole('treeitem', { name: /, Open/ })).toHaveCount(10)
    // The 11th closes the least recently used idle repo (new-thing), which stays in the list.
    await row(page, 'proj-07').click()
    await waitCalls(page, 'CloseRepo')
    expect(await calls(page, 'CloseRepo')).toEqual([['d:/work/new-thing']])
    await expect(tree(page).getByRole('treeitem', { name: /, Open/ })).toHaveCount(10)
    await expect(row(page, 'new-thing')).not.toHaveAccessibleName(/Open/)
    await expect(row(page, 'proj-07')).toHaveAttribute('aria-selected', 'true')
  })

  test('back to tabs mode shows the same open repos as tabs', async ({ page }) => {
    await openList(page, 'manyprojects')
    await row(page, 'proj-02').click()
    await expect(row(page, 'proj-02')).toHaveAttribute('aria-selected', 'true')
    await spy(page, ['CloseRepo'])
    await setNav(page, 'Tabs')
    await expect(panel(page)).toHaveCount(0)
    const tabs = page.getByRole('tab')
    await expect(tabs).toHaveCount(5)
    await expect(tabs.nth(4)).toHaveAccessibleName(/^proj-02/)
    await expect(page.getByRole('tab', { name: /proj-02/ })).toHaveAttribute('aria-selected', 'true')
    expect(await calls(page, 'CloseRepo')).toEqual([])
    // Ctrl+W closes the current project (it stays in the list).
    await page.keyboard.press('Control+w')
    await expect(page.getByRole('tab')).toHaveCount(4)
    await setNav(page, 'List')
    await expect(row(page, 'proj-02')).toBeVisible()
    await expect(row(page, 'proj-02')).not.toHaveAccessibleName(/Open/)
  })
})
