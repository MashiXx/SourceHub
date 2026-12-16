// Status bar (bottom of the window): the running remote operation and the last one's outcome on the
// left, the branch / revision on the right (opens the branch palette, or SVN's Switch dialog).
import { expect, test } from '@playwright/test'
import { open } from './helpers'

test.describe('status bar', () => {
  test('a fetch shows its progress in the status bar, then the outcome', async ({ page }) => {
    const errors = await open(page)
    const bar = page.locator('footer.statusbar')
    await page.getByRole('button', { name: 'Fetch', exact: true }).click()
    // While it runs: the label and a cancel button, at the bottom of the window (not above the dock).
    await expect(bar.getByRole('button', { name: 'Cancel operation' })).toBeVisible()
    const dock = await page.locator('main.dock-host').boundingBox()
    const footer = await bar.boundingBox()
    expect(footer!.y).toBeGreaterThanOrEqual(dock!.y + dock!.height - 1)
    // Done: the outcome stays, and clicking it opens the console.
    await expect(bar.getByRole('button', { name: /Fetch completed · just now/ })).toBeVisible()
    await bar.getByRole('button', { name: /Fetch completed/ }).click()
    await expect(page.locator('[data-dock-panel="console"]')).toBeVisible()
    expect(errors).toEqual([])
  })

  test('the branch chip opens the branch palette (Git) or the Switch dialog (SVN)', async ({ page }) => {
    await open(page)
    const bar = page.locator('footer.statusbar')
    await bar.getByRole('button', { name: /^main/ }).click()
    await expect(page.getByRole('dialog').getByRole('combobox')).toBeVisible()
    await page.keyboard.press('Escape')
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(bar.getByText('r1287')).toBeVisible()
    await bar.getByRole('button', { name: /^trunk/ }).click()
    await expect(page.getByRole('dialog', { name: 'Switch working copy' })).toBeVisible()
  })
})
