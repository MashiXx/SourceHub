// User flows against the dev mock. The mock does not move files between lists on
// Stage/Unstage, so those flows assert the backend call the UI made (see helpers.spy).
import { expect, test } from '@playwright/test'
import { activeName, calls, open, repoTabs, scrollToEnd, sidebarNav, spy, tapAlt, waitCalls } from './helpers'

test.describe('workspace', () => {
  test('welcome → open a recent repository as a tab', async ({ page }) => {
    const errors = await open(page, 'welcome')
    await expect(repoTabs(page)).toHaveCount(0)
    await page.getByRole('button', { name: /^SourceHub D:\\mashicode\\SourceHub/ }).click()
    const tab = page.getByRole('tab', { name: /SourceHub/ })
    await expect(tab).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toBeVisible()
    expect(errors).toEqual([])
  })

  test('select a file → its diff is shown', async ({ page }) => {
    await open(page)
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /app\.go/ }).click()
    await expect(page.locator('[data-dock-panel="diff"]').getByText('internal/app/app.go', { exact: true })).toBeVisible()
    await expect(page.locator('[data-dock-panel="diff"] .cm-editor').first()).toBeVisible()
    // The mock's app.go diff: an import added on the new side, the old logger import changed on the old side.
    await expect(page.locator('[data-dock-panel="diff"] .cm-merge-b .cm-changedLine').filter({ hasText: '"sourcehub/internal/watch"' })).toBeVisible()
    await expect(page.locator('[data-dock-panel="diff"] .cm-merge-a .cm-changedLine').filter({ hasText: '"log"' })).toBeVisible()
  })

  test('stage / unstage from the keyboard (Space / Enter on the listbox)', async ({ page }) => {
    await open(page)
    await spy(page, ['Stage', 'Unstage'])
    // One list, sorted by name in groups: Changes (app.go, App.svelte ✓, go.sum), New files (dev-mock.ts ✓, tệp mới.txt).
    const list = page.getByRole('listbox', { name: 'Changes', exact: true })
    await list.focus()
    await page.keyboard.press('ArrowDown')
    await expect(list.getByRole('option').first()).toHaveAttribute('aria-selected', 'true')
    await expect(list.getByRole('option').first()).toHaveAttribute('aria-checked', 'false')
    await page.keyboard.press('Space')
    expect((await waitCalls(page, 'Stage'))[0]).toEqual(['d:/mashicode/sourcehub', ['internal/app/app.go']])
    // One local mutation per repo: the next action waits until the stage (and its refresh) finished.
    await expect(page.locator('[data-mutation]')).toHaveCount(0)

    // A ticked row: Space unticks it (unstage).
    const devMock = list.getByRole('option', { name: /dev-mock\.ts/ })
    await expect(devMock).toHaveAttribute('aria-checked', 'true')
    await page.keyboard.press('End')
    await page.keyboard.press('ArrowUp')
    await expect(devMock).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('Space')
    expect((await waitCalls(page, 'Unstage'))[0]).toEqual(['d:/mashicode/sourcehub', ['frontend/src/dev-mock.ts']])
  })

  test('Ctrl+A then Space ticks every file (stages what is not staged yet)', async ({ page }) => {
    await open(page)
    await spy(page, ['Stage'])
    const list = page.getByRole('listbox', { name: 'Changes', exact: true })
    await list.focus()
    await page.keyboard.press('Control+a')
    await expect(list.locator('[role="option"][aria-selected="true"]')).toHaveCount(5)
    await page.keyboard.press('Space')
    const [args] = await waitCalls(page, 'Stage')
    expect(args[1]).toEqual(['internal/app/app.go', 'go.sum', 'thư mục/tệp mới.txt'])
  })

  test('the checkbox of a row and of a group stage / unstage', async ({ page }) => {
    await open(page)
    await spy(page, ['Stage', 'Unstage'])
    const list = page.getByRole('listbox', { name: 'Changes', exact: true })
    await list.getByRole('option', { name: /go\.sum/ }).locator('[data-check]').click()
    expect((await waitCalls(page, 'Stage'))[0]).toEqual(['d:/mashicode/sourcehub', ['go.sum']])
    await expect(page.locator('[data-mutation]')).toHaveCount(0)
    // "New files" is mixed (dev-mock.ts ticked, tệp mới.txt not): its box ticks the rest.
    const group = page.getByRole('checkbox', { name: 'Select all of New files for commit' })
    await expect(group).toHaveAttribute('aria-checked', 'mixed')
    await group.click()
    expect((await waitCalls(page, 'Stage', 2))[1]).toEqual(['d:/mashicode/sourcehub', ['thư mục/tệp mới.txt']])
  })

  test('toolbar: Commit goes to the commit message, Stash opens the stash dialog (Git only)', async ({ page }) => {
    await open(page)
    await sidebarNav(page, 'History').click()
    await page.getByRole('button', { name: 'Commit', exact: true }).first().click()
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeFocused()
    await page.getByRole('button', { name: 'Stash', exact: true }).click()
    await expect(page.getByRole('dialog', { name: 'Stash changes' })).toBeVisible()
    await page.keyboard.press('Escape')
    // SVN has no stash: no button.
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.locator('header').getByRole('button', { name: 'Stash', exact: true })).toHaveCount(0)
  })

  test('toolbar Merge… opens the merge dialog; Theme lives in the title bar', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'Merge…', exact: true }).click()
    await page.getByRole('menuitem', { name: 'feature/diff-viewer' }).click()
    await expect(page.getByRole('dialog', { name: /^Merge into/ })).toBeVisible()
    await page.keyboard.press('Escape')
    // Theme moved from the toolbar to the title bar.
    await expect(page.locator('header').getByRole('button', { name: 'Theme' })).toHaveCount(0)
    await expect(page.locator('.titlebar').getByRole('button', { name: 'Theme' })).toBeVisible()
    // Merge is Git only.
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.locator('header').getByRole('button', { name: 'Merge…', exact: true })).toHaveCount(0)
  })

  test('commit with a message', async ({ page }) => {
    await open(page)
    await spy(page, ['Commit'])
    // The button says how many files go in (the ticked ones).
    const commit = page.getByRole('button', { name: 'Commit 2 files', exact: true })
    await expect(commit).toBeDisabled()
    await page.getByRole('textbox', { name: 'Commit message' }).fill('feat: e2e commit')
    await expect(commit).toBeEnabled()
    await commit.click()
    const [args] = await waitCalls(page, 'Commit')
    expect(args[0]).toBe('d:/mashicode/sourcehub')
    expect(args[1]).toBe('feat: e2e commit')
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toHaveValue('')
  })

  test('History shows uncommitted changes on top and unpushed commits', async ({ page }) => {
    await open(page)
    const list = page.getByRole('listbox', { name: 'Commit history' })
    const row = page.getByRole('button', { name: 'Uncommitted changes (5)' })
    await expect(row).toBeVisible()
    // Marks follow the backend's unpushed hashes, not the first rows (the mock's are rows 1 and 4).
    const marked = list.locator('[role="option"][data-unpushed]')
    await expect(marked).toHaveCount(2)
    await expect(marked.nth(0)).toContainText('feat(app): watch repositories')
    await expect(marked.nth(1)).toContainText('fix(svn): keep the commit selection')
    await expect(list.getByRole('option', { name: /Merge branch 'feature\/diff-viewer'/ })).not.toHaveAttribute('data-unpushed')
    await row.click()
    await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toBeVisible()
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByRole('listbox', { name: 'Commit history' })).toBeVisible()
    await expect(page.getByRole('listbox', { name: 'Commit history' }).locator('[data-unpushed]')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Uncommitted changes/ })).toHaveCount(0)
  })

  test('history pages in more commits while scrolling', async ({ page }) => {
    await open(page, 'bigrepo')
    await spy(page, ['Log'])
    await sidebarNav(page, 'History').click()
    const list = page.getByRole('listbox', { name: 'Commit history' })
    await expect(list.getByRole('option').first()).toContainText('change 10000')
    for (let skip = 500; skip <= 1000; skip += 500) {
      await scrollToEnd(list)
      await expect.poll(async () => (await calls(page, 'Log')).map((a: any) => a[1].skip)).toContain(skip)
    }
    // Rows from the later pages are rendered at the end of the list.
    await scrollToEnd(list)
    await expect(list.getByRole('option', { name: /change (8\d{3}|9[0-4]\d\d):/ }).last()).toBeVisible()
  })
})

test.describe('keyboard', () => {
  test('menu bar: Alt focuses, arrows move, Esc closes and returns focus', async ({ page }) => {
    await open(page)
    const msg = page.getByRole('textbox', { name: 'Commit message' })
    await msg.focus()
    await tapAlt(page)
    await expect.poll(() => activeName(page)).toBe('File')
    await page.keyboard.press('ArrowRight')
    await expect.poll(() => activeName(page)).toBe('Edit')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowDown') // opens View
    const menu = page.getByRole('menu').first()
    await expect(menu).toBeVisible()
    await expect.poll(() => page.evaluate(() => document.activeElement?.getAttribute('role'))).toMatch(/menuitem/)
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Escape') // menu → bar item
    await expect(menu).toBeHidden()
    await page.keyboard.press('Escape') // bar → previously focused element
    await expect(msg).toBeFocused()
  })

  test('Alt+H opens Help by access key', async ({ page }) => {
    await open(page)
    await page.getByRole('textbox', { name: 'Commit message' }).focus()
    await page.keyboard.press('Alt+KeyH')
    await expect(page.getByRole('menuitem', { name: /About SourceHub/ })).toBeVisible()
    await page.keyboard.press('Escape')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeFocused()
  })

  test('dialog: Tab is trapped, Esc closes, focus returns', async ({ page }) => {
    await open(page)
    const msg = page.getByRole('textbox', { name: 'Commit message' })
    await msg.focus()
    await page.keyboard.press('Alt+KeyH')
    await page.getByRole('menuitem', { name: /About SourceHub/ }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    const inside = () => dialog.evaluate((d) => d.contains(document.activeElement))
    await expect.poll(inside).toBe(true)
    for (let i = 0; i < 8; i++) {
      await page.keyboard.press('Tab')
      expect(await inside()).toBe(true)
    }
    for (let i = 0; i < 4; i++) {
      await page.keyboard.press('Shift+Tab')
      expect(await inside()).toBe(true)
    }
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(msg).toBeFocused()
  })

  test('F10 focuses the menu bar', async ({ page }) => {
    await open(page)
    const msg = page.getByRole('textbox', { name: 'Commit message' })
    await msg.focus()
    await page.keyboard.press('F10')
    await expect.poll(() => activeName(page)).toBe('File')
    await page.keyboard.press('Escape')
    await expect(msg).toBeFocused()
  })

  test('theme menu: Enter opens with focus on an item, arrows move, Esc returns focus', async ({ page }) => {
    await open(page, 'theme=dark')
    const btn = page.getByRole('button', { name: 'Theme' }).first()
    await btn.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeVisible()
    const role = () => page.evaluate(() => document.activeElement?.getAttribute('role') || '')
    await expect.poll(role).toMatch(/^menuitem/)
    const first = await activeName(page)
    await page.keyboard.press('ArrowDown')
    await expect.poll(() => activeName(page)).not.toBe(first)
    await page.keyboard.press('Escape')
    await expect(page.getByRole('menu')).toBeHidden()
    await expect(btn).toBeFocused()
  })

  test('repository tabs: arrow keys switch tabs', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /SourceHub/ }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('tab', { name: /web-portal/ })).toHaveAttribute('aria-selected', 'true')
  })
})

test.describe('settings', () => {
  test('theme toggle switches light / dark', async ({ page }) => {
    await open(page, 'theme=dark')
    const html = page.locator('html')
    await expect(html).toHaveAttribute('data-theme', 'dark')
    const bg = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
    const darkBg = await bg()
    await page.getByRole('button', { name: 'Theme' }).first().click()
    await page.getByRole('menuitemradio', { name: /^Light/ }).click()
    await expect(html).toHaveAttribute('data-theme', 'light')
    expect(await bg()).not.toBe(darkBg)
    await page.getByRole('button', { name: 'Theme' }).first().click()
    await page.getByRole('menuitemradio', { name: /^Dark/ }).click()
    await expect(html).toHaveAttribute('data-theme', 'dark')
  })

  test('language switches vi ⇄ en from the View menu', async ({ page }) => {
    await open(page)
    await expect(page.getByRole('menuitem', { name: 'View' })).toBeVisible()
    await page.getByRole('menuitem', { name: 'View' }).click()
    await page.getByRole('menuitem', { name: /^Language/ }).hover()
    await page.getByRole('menuitemradio', { name: /Tiếng Việt/ }).click()
    await expect(page.getByRole('menuitem', { name: 'Xem' })).toBeVisible()
    await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toHaveCount(0)
    await page.getByRole('menuitem', { name: 'Xem' }).click()
    await page.getByRole('menuitem', { name: /^Ngôn ngữ/ }).hover()
    await page.getByRole('menuitemradio', { name: /English/ }).click()
    await expect(page.getByRole('menuitem', { name: 'View' })).toBeVisible()
  })
})

test.describe('svn', () => {
  test('Update → sign-in dialog → retry succeeds', async ({ page }) => {
    await open(page, '', { clock: false }) // the op tracker times with Date.now()
    await spy(page, ['SetCredentials', 'StartPull'])
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('button', { name: /Update/ }).first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible({ timeout: 5000 })
    await dialog.getByRole('textbox').first().fill('alice')
    await dialog.locator('input[type="password"]').fill('s3cret')
    await dialog.getByRole('button', { name: /Sign in/i }).click()
    await expect(dialog).toBeHidden()
    const creds = await waitCalls(page, 'SetCredentials')
    expect(creds[0][2]).toBe('alice') // (id, generation, user, pass)
    await waitCalls(page, 'StartPull', 2) // the retry
    // Retry succeeded: the "2 updates" count on the Update button is gone.
    await expect(page.getByRole('button', { name: /^2 Update/ })).toHaveCount(0, { timeout: 5000 })
    await expect(page.getByRole('button', { name: /Update/ }).first()).toBeVisible()
  })

  test('checkout dialog: Cancel closes it and returns focus', async ({ page }) => {
    await open(page, 'welcome')
    const opener = page.getByRole('button', { name: /Checkout SVN/ })
    await opener.click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeHidden()
    await expect(opener).toBeFocused()
  })

  test('no pull-mode chooser for SVN (only for Git)', async ({ page }) => {
    await open(page)
    await expect(page.getByRole('button', { name: 'Pull options' })).toBeVisible()
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByRole('button', { name: /Update/ }).first()).toBeVisible()
    await expect(page.getByRole('button', { name: 'Pull options' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Push options' })).toHaveCount(0)
  })
})
