// Pull blocked by local changes: SmartGit-style stash, pull, restore (dev mock, ?dirtypull).
import { expect, test } from '@playwright/test'
import { calls, open, spy } from './helpers'

test.describe('pull with local changes', () => {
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
