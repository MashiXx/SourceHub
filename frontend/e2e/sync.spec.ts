// Pull blocked by local changes: SmartGit-style stash, pull, restore (dev mock, ?dirtypull).
import { expect, test } from '@playwright/test'
import { calls, open, spy, waitCalls } from './helpers'

test.describe('pull with local changes', () => {
  // These are not about the first-pull question: a mode is already chosen.
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
  })

  test('pull blocked by local changes offers stash, pull and restore', async ({ page }) => {
    await open(page, 'dirtypull')
    await spy(page, ['StashSave', 'StartPull', 'StashApply'])
    await page.getByRole('button', { name: 'Pull', exact: true }).click()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dlg).toContainText('block the pull')
    await dlg.getByRole('button', { name: 'Stash and pull' }).click()
    await expect(page.getByText('Pull completed').first()).toBeVisible()
    const save = await calls(page, 'StashSave')
    expect(save[0][1]).toContain('pull')
    expect(save[0][2]).toBe(true) // untracked files too
    expect(await calls(page, 'StartPull')).toHaveLength(2) // refused, then after the stash
    const apply = await calls(page, 'StashApply')
    expect(apply[0][3]).toBe(true) // popped
  })

  test('a pop conflict after the stash-pull keeps the stash and does not claim success', async ({ page }) => {
    await open(page, 'dirtypull&stashconflict')
    await page.getByRole('button', { name: 'Pull', exact: true }).click()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dlg.getByRole('button', { name: 'Stash and pull' }).click()
    const toasts = page.locator('div[aria-live="polite"], div[aria-live="assertive"]')
    await expect(toasts.getByText('your changes stay in the stash').first()).toBeVisible()
    await expect(toasts.getByText('Pull completed')).toHaveCount(0) // the status bar's last-op text is separate
  })

  test('a stash-pull that fails partway says the changes stay in the stash', async ({ page }) => {
    // The pull after the stash fails (?opfail) and popping the stash back conflicts (?stashconflict).
    await open(page, 'dirtypull&opfail&stashconflict')
    await spy(page, ['StashApply'])
    await page.getByRole('button', { name: 'Pull', exact: true }).click()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dlg.getByRole('button', { name: 'Stash and pull' }).click()
    const toasts = page.locator('div[aria-live="polite"], div[aria-live="assertive"]')
    await expect(toasts.getByText('Pull failed').first()).toBeVisible()
    await expect(toasts.getByText('Pull did not finish, and your changes stay in the stash').first()).toBeVisible()
    expect(await calls(page, 'StashApply')).toHaveLength(1) // the restore was tried
  })

  test('declining the auto-stash leaves everything as it was', async ({ page }) => {
    await open(page, 'dirtypull')
    await spy(page, ['StashSave'])
    await page.getByRole('button', { name: 'Pull', exact: true }).click()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    expect(await calls(page, 'StashSave')).toEqual([])
  })
})

test.describe('first pull and Synchronize', () => {
  test('first Pull asks merge or rebase once', async ({ page }) => {
    await page.addInitScript(() => localStorage.removeItem('sh.pullMode'))
    await open(page, '', { clock: false })
    await spy(page, ['StartPull'])
    const pull = page.getByRole('button', { name: /^(1 )?Pull$/ }).first()
    await pull.click()
    const dlg = page.getByRole('dialog').or(page.getByRole('alertdialog'))
    await expect(dlg).toContainText('How should Pull')
    await dlg.getByRole('button', { name: 'Rebase' }).click()
    const first = await waitCalls(page, 'StartPull', 1)
    expect(first[0][1]).toBe(true)
    await expect(page.getByText('Pull completed').first()).toBeVisible()
    await pull.click()
    await expect(dlg).toHaveCount(0)
    expect((await waitCalls(page, 'StartPull', 2))[1][1]).toBe(true)
  })

  test('dismissing the first-pull question runs nothing', async ({ page }) => {
    await page.addInitScript(() => localStorage.removeItem('sh.pullMode'))
    await open(page, '', { clock: false })
    await spy(page, ['StartPull'])
    await page.getByRole('button', { name: /Pull$/ }).first().click()
    const dlg = page.getByRole('dialog').or(page.getByRole('alertdialog'))
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    expect(await calls(page, 'StartPull')).toEqual([])
  })

  test('Synchronize pulls then pushes', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
    await open(page, '', { clock: false })
    await spy(page, ['StartPull', 'StartPush'])
    await page.getByRole('button', { name: 'Push options' }).click()
    await page.getByRole('menuitem', { name: 'Synchronize' }).click()
    await waitCalls(page, 'StartPush', 1)
    const order = await page.evaluate(() => (window as any).__calls.map((c: any) => c.name))
    expect(order).toEqual(['StartPull', 'StartPush'])
    await expect(page.getByText('Synchronize completed').first()).toBeVisible()
  })

  test('a failed pull stops Synchronize before the push', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
    await open(page, 'opfail', { clock: false })
    await spy(page, ['StartPull', 'StartPush'])
    await page.getByRole('button', { name: 'Push options' }).click()
    await page.getByRole('menuitem', { name: 'Synchronize' }).click()
    await expect(page.getByText('Pull failed').first()).toBeVisible()
    expect(await calls(page, 'StartPull')).toHaveLength(1)
    expect(await calls(page, 'StartPush')).toEqual([])
  })

  test('Synchronize with only a pull to do pulls and says it completed', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
    await open(page, 'syncpullonly', { clock: false })
    await spy(page, ['StartPull', 'StartPush'])
    await page.getByRole('button', { name: 'Push options' }).click()
    await page.getByRole('menuitem', { name: 'Synchronize' }).click()
    await expect(page.getByText('Synchronize completed').first()).toBeVisible()
    expect(await calls(page, 'StartPull')).toHaveLength(1)
    expect(await calls(page, 'StartPush')).toEqual([])
  })

  test('Synchronize when in sync pulls (nothing comes) and pushes nothing', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
    await open(page, 'syncnoop', { clock: false })
    await spy(page, ['StartPull', 'StartPush'])
    await page.getByRole('button', { name: 'Push options' }).click()
    await page.getByRole('menuitem', { name: 'Synchronize' }).click()
    await expect(page.getByText('Already in sync').first()).toBeVisible()
    expect(await calls(page, 'StartPull')).toHaveLength(1) // the behind count may be stale: always pull
    expect(await calls(page, 'StartPush')).toEqual([])
  })

  test('Synchronize pulls commits the last fetch did not see', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('sh.pullMode', 'merge'))
    await open(page, 'incoming&syncnoop', { clock: false })
    const tab = page.getByRole('tab', { name: /SourceHub/i })
    await expect(tab.locator('[data-incoming]')).toBeVisible()
    await spy(page, ['StartPull', 'StartPush'])
    await page.getByRole('button', { name: 'Push options' }).click()
    await page.getByRole('menuitem', { name: 'Synchronize' }).click()
    await expect(page.getByText('Synchronize completed').first()).toBeVisible()
    expect(await calls(page, 'StartPull')).toHaveLength(1)
    expect(await calls(page, 'StartPush')).toEqual([])
    await expect(tab.locator('[data-incoming]')).toHaveCount(0)
  })

  test('SVN tabs have no Synchronize', async ({ page }) => {
    await open(page, '', { clock: false })
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByRole('button', { name: 'Push options' })).toHaveCount(0)
    await page.getByRole('menuitem', { name: 'Repository' }).click()
    await expect(page.getByRole('menuitem', { name: /^Synchronize/ })).toBeDisabled()
  })
})

test.describe('background detection of incoming changes', () => {
  /** Records the repo id of every RemoteHeads call from page load on (window.__asked). */
  const askedSpy = (page: import('@playwright/test').Page) =>
    page.addInitScript(() => {
      const w = window as any
      w.__asked = []
      const t = setInterval(() => {
        const a = w.go?.app?.App
        if (!a || a.__spied) return
        a.__spied = true
        const orig = a.RemoteHeads
        a.RemoteHeads = (...args: unknown[]) => (w.__asked.push(args[0]), orig(...args))
        clearInterval(t)
      }, 0)
    })
  const sourcehub = (page: import('@playwright/test').Page) => page.getByRole('tab', { name: /SourceHub/i })

  test('a new commit on the remote marks the tab and the Pull button until a fetch', async ({ page }) => {
    await open(page, 'incoming&syncnoop', { clock: false })
    await expect(sourcehub(page).locator('[data-incoming]')).toBeVisible()
    await expect(sourcehub(page)).toHaveAccessibleName(/New changes on the remote/)
    await expect(page.locator('button.op-btn').filter({ hasText: /Pull/ })).toContainText('new')
    await page.getByRole('button', { name: 'Fetch', exact: true }).click()
    await expect(page.getByText('Fetch completed').first()).toBeVisible()
    await expect(sourcehub(page).locator('[data-incoming]')).toHaveCount(0)
    await expect(page.locator('button.op-btn').filter({ hasText: /Pull/ })).not.toContainText('new')
  })

  test('nothing new on the remote: no mark; SVN tabs are never asked', async ({ page }) => {
    await askedSpy(page)
    await open(page, '', { clock: false })
    await expect(sourcehub(page)).toBeVisible()
    // The Git tab was asked, so the spy works; the SVN tab never is.
    await expect.poll(() => page.evaluate(() => (window as any).__asked)).toContain('d:/mashicode/sourcehub')
    await expect(sourcehub(page).locator('[data-incoming]')).toHaveCount(0)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.locator('[data-incoming]')).toHaveCount(0)
    expect(await page.evaluate(() => (window as any).__asked)).not.toContain('d:/work/legacy-svn')
  })

  test('an unreachable remote is ignored quietly', async ({ page }) => {
    await askedSpy(page)
    await open(page, 'incomingfail', { clock: false })
    await expect.poll(() => page.evaluate(() => (window as any).__asked)).toContain('d:/mashicode/sourcehub') // the failing call happened
    await expect(sourcehub(page)).toBeVisible()
    await expect(page.locator('[data-incoming]')).toHaveCount(0)
    await expect(page.getByRole('status').filter({ hasText: /fail|error/i })).toHaveCount(0)
  })
})
