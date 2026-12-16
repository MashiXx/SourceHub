// macOS rendering, simulated in the browser: the dev mock answers Runtime.Environment() from ?os=darwin.
// (The real thing is verified on a Mac; see docs/nhat-ky-thay-doi.md, Task 16.)
import { expect, test } from '@playwright/test'
import { open } from './helpers'

test.describe('macOS platform', () => {
  test('Welcome shows ⌘O and the title bar reserves room for the traffic lights', async ({ page }) => {
    const errors = await open(page, 'welcome&os=darwin')
    await expect(page.locator('html')).toHaveAttribute('data-os', 'darwin')
    await expect(page.getByRole('button', { name: /Open Folder/ })).toContainText('⌘O')
    await expect(page.locator('[data-traffic-lights]')).toBeVisible()
    const box = await page.locator('[data-traffic-lights]').boundingBox()
    expect(box?.width).toBe(78)
    // The custom min / max / close buttons are gone.
    await expect(page.getByRole('button', { name: 'Minimize' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Close', exact: true })).toHaveCount(0)
    expect(errors).toEqual([])
  })

  test('menus and the palette use ⌘, ⇧ glyphs and Finder', async ({ page }) => {
    await open(page, 'os=darwin')
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
    await page.getByRole('menuitem', { name: 'Repository' }).click()
    await expect(page.getByRole('menuitem', { name: /Reveal in Finder/ })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: /Fetch/ })).toContainText('⇧⌘F')
    await page.keyboard.press('Escape')
    await page.keyboard.press('Meta+Shift+P')
    await expect(page.getByRole('dialog', { name: 'Command palette' })).toBeVisible()
  })

  test('Windows default is unchanged', async ({ page }) => {
    await open(page, 'welcome')
    await expect(page.getByRole('button', { name: /Open Folder/ })).toContainText('Ctrl+O')
    await expect(page.locator('[data-traffic-lights]')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Minimize' })).toHaveCount(1)
  })

  test('GitHub tab on macOS opens the token form first', async ({ page }) => {
    await open(page, 'welcome&os=darwin')
    await page.getByRole('button', { name: /Clone/ }).first().click()
    await page.getByRole('tab', { name: /GitHub/ }).click()
    await expect(page.locator('[data-gh-mac-note]')).toBeVisible()
    await expect(page.getByLabel(/token/i).first()).toBeVisible()
  })
})
