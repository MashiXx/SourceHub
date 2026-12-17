// Image diff (side by side / swipe / onion skin, never line selection) and the pre-commit review dialog.
import { expect, test } from '@playwright/test'
import { calls, open, spy, waitCalls } from './helpers'

const fileRow = (page: import('@playwright/test').Page, name: string | RegExp) => page.getByRole('option', { name })

test.describe('image diff', () => {
  test('shows before/after images with dimensions, swipe and onion skin', async ({ page }) => {
    const errors = await open(page, 'blamefiles')
    await fileRow(page, /logo\.png/).click()
    const view = page.locator('[data-image-diff]')
    await expect(view).toBeVisible()
    await expect(view.getByRole('img', { name: /Before/ })).toBeVisible()
    await expect(view.getByRole('img', { name: /After/ })).toBeVisible()
    await expect(view.locator('[data-image-meta="old"]')).toContainText('64 × 48 px')
    await expect(view.locator('[data-image-meta="new"]')).toContainText('96 × 64 px')
    await view.getByRole('button', { name: 'Swipe' }).click()
    await expect(view.getByRole('slider', { name: 'Divider position' })).toBeVisible()
    await view.getByRole('button', { name: 'Onion skin' }).click()
    await expect(view.getByRole('slider', { name: 'Opacity of the after image' })).toBeVisible()
    // No text editor, no line selection for an image.
    await expect(page.locator('[data-dock-panel="diff"]').locator('.cm-editor')).toHaveCount(0)
    expect(errors).toEqual([])
  })

  test('a status refresh does not re-transfer an unchanged image', async ({ page }) => {
    await open(page, 'blamefiles')
    await spy(page, ['FileDiff'])
    await fileRow(page, /logo\.png/).click()
    const view = page.locator('[data-image-diff]')
    await expect(view.getByRole('img', { name: /After/ })).toBeVisible()
    await page.keyboard.press('F5')
    await expect.poll(async () => (await calls(page, 'FileDiff')).length).toBeGreaterThanOrEqual(2)
    const reqs = (await calls(page, 'FileDiff')).map((a) => a[1] as { path: string; knownImageKey: string }).filter((r) => /logo\.png/.test(r.path)) // not the History panel's commit diffs
    expect(reqs[0].knownImageKey).toBe('')
    expect(reqs[reqs.length - 1].knownImageKey).toBe('mock-img')
    await expect(view.getByRole('img', { name: /After/ })).toBeVisible() // still shown from the held images
  })
})

test.describe('pre-commit review', () => {
  test('lists the staged files with their diff and the message; Commit uses the commit box path', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['Commit', 'FileDiff'])
    const review = page.getByRole('button', { name: 'Review', exact: true })
    await page.getByRole('textbox', { name: 'Commit message' }).fill('feat: reviewed commit')
    await review.click()
    const dlg = page.getByRole('dialog', { name: 'Review before commit' })
    await expect(dlg).toBeVisible()
    await expect(dlg.locator('[data-review-message]')).toHaveText('feat: reviewed commit')
    const files = dlg.getByRole('listbox', { name: 'Files to commit' }).getByRole('option')
    await expect(files).toHaveCount(2)
    await expect(files.first()).toHaveAttribute('aria-selected', 'true')
    // Lazy: only the selected file's diff was requested so far.
    const staged = async () => (await page.evaluate(() => (window as any).__calls.filter((c: any) => c.name === 'FileDiff' && c.args[1].staged).length))
    await expect.poll(staged).toBe(1)
    await files.nth(1).click()
    await expect.poll(staged).toBe(2)
    await dlg.getByRole('button', { name: 'Commit', exact: true }).click()
    await expect(dlg).toBeHidden()
    const [args] = await waitCalls(page, 'Commit')
    expect(args.slice(1)).toEqual(['feat: reviewed commit', false])
    expect(errors).toEqual([])
  })

  test('Escape closes it; Commit stays disabled without a message; amend names the commit', async ({ page }) => {
    await open(page)
    const review = page.getByRole('button', { name: 'Review', exact: true })
    await review.click()
    const dlg = page.getByRole('dialog', { name: 'Review before commit' })
    await expect(dlg.getByRole('button', { name: 'Commit', exact: true })).toBeDisabled()
    await page.keyboard.press('Escape')
    await expect(dlg).toBeHidden()
    await page.getByRole('checkbox', { name: 'Amend last commit' }).check()
    await review.click()
    await expect(dlg.locator('[data-review-amend]')).toContainText('Amending commit b1b3e2a')
  })
})
