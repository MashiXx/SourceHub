// Safety and lifecycle flows against the dev mock: one per-repo busy state, discard
// revalidation, inline diff errors with Retry, watcher health, password transport
// warnings and the activity log.
import { expect, test } from '@playwright/test'
import { calls, open, sidebarNav, spy, waitCalls } from './helpers'

const unstagedList = (page: import('@playwright/test').Page) => page.getByRole('listbox', { name: 'Changes', exact: true })

test.describe('busy state', () => {
  test('a slow stage shows "Staging…" and refuses repeated clicks, keys and shortcuts', async ({ page }) => {
    const errors = await open(page, 'slowstage')
    await spy(page, ['Stage'])
    const list = unstagedList(page)
    await list.focus()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Space')
    const busy = page.locator('[data-mutation="staging"]')
    await expect(busy).toBeVisible()
    await expect(busy).toHaveText(/Staging…/)
    // Everything else that would stage or mutate is refused while the first call runs.
    await page.keyboard.press('Space')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('checkbox', { name: 'Select all of Changes for commit' })).toBeDisabled()
    await page.keyboard.press('Control+Shift+S')
    await list.getByRole('option').first().dblclick()
    await expect(busy).toBeHidden({ timeout: 5000 })
    expect(await calls(page, 'Stage')).toHaveLength(1)
    expect(errors).toEqual([])
  })
})

test.describe('discard', () => {
  test('files changed since the confirmation are not discarded', async ({ page }) => {
    await open(page, 'discardchanged')
    await spy(page, ['Status', 'FingerprintsCancelable', 'DiscardChecked', 'Discard'])
    await unstagedList(page).getByRole('option', { name: /go\.sum/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: /Discard Changes/ }).click()
    const dialog = page.getByRole('alertdialog')
    await expect(dialog).toBeVisible()
    // Fresh status and fingerprints were taken for the dialog's list.
    expect((await calls(page, 'FingerprintsCancelable'))[0]).toEqual(['d:/mashicode/sourcehub', ['go.sum'], expect.any(String)])
    await dialog.getByRole('button', { name: 'Discard', exact: true }).click()
    const [args] = await waitCalls(page, 'DiscardChecked')
    expect(args[0]).toBe('d:/mashicode/sourcehub')
    expect(typeof args[1]).toBe('number') // the tab's generation
    expect(args[3]).toEqual({ 'go.sum': expect.any(String) })
    await expect(page.getByText('Files changed since you confirmed — review again').first()).toBeVisible()
    expect(await calls(page, 'Discard')).toHaveLength(0)
  })

  test('a confirmed discard goes through the checked call', async ({ page }) => {
    await open(page)
    await spy(page, ['DiscardChecked'])
    await unstagedList(page).getByRole('option', { name: /go\.sum/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: /Discard Changes/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Discard', exact: true }).click()
    const [args] = await waitCalls(page, 'DiscardChecked')
    expect((args[2] as any[]).map((c) => c.path)).toEqual(['go.sum'])
  })
})

test.describe('diff errors', () => {
  test('a failed diff keeps the file selected, explains the error and retries', async ({ page }) => {
    await open(page, 'diffail')
    const opt = unstagedList(page).getByRole('option', { name: /app\.go/ })
    await opt.click()
    const panel = page.locator('[data-dock-panel="diff"]').locator('[data-diff-error]')
    await expect(panel).toBeVisible()
    await expect(panel).toContainText("Couldn't load the diff of app.go")
    await expect(page.getByText('Select a file to view its changes')).toHaveCount(0)
    await expect(opt).toHaveAttribute('aria-selected', 'true')
    await panel.getByRole('button', { name: 'Details' }).click()
    await expect(panel).toContainText('inflate: data stream error')
    // Still failing: the panel stays (persistent, not a toast).
    await panel.getByRole('button', { name: 'Retry' }).click()
    await expect(panel).toBeVisible()
    await page.evaluate(() => ((window as any).__mock.diffFail = false))
    await panel.getByRole('button', { name: 'Retry' }).click()
    await expect(panel).toBeHidden()
    await expect(page.locator('[data-dock-panel="diff"]').locator('.cm-editor').first()).toBeVisible()
  })

  test('commit detail shows the same inline error', async ({ page }) => {
    await open(page, 'diffail')
    await sidebarNav(page, /^History/).click()
    await page.getByRole('listbox').getByRole('option').first().click()
    await expect(page.locator('[data-dock-panel="history"] [data-diff-error]').first()).toBeVisible({ timeout: 5000 })
  })
})

test.describe('watcher and credentials', () => {
  test('a degraded watcher shows "Auto-refresh limited"', async ({ page }) => {
    await open(page, 'watchdegraded')
    await expect(page.locator('[data-watch-issue]')).toHaveText(/Auto-refresh limited/)
  })

  test('a failing watcher health check is not shown as healthy', async ({ page }) => {
    await open(page, 'watchstatusfail')
    await expect(page.locator('[data-watch-issue]')).toHaveText(/Auto-refresh status unknown/)
  })

  test('svn < 1.10: sign-in and checkout warn that the password is on the command line', async ({ page }) => {
    await open(page, 'oldsvn', { clock: false })
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('button', { name: /Update/ }).first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.locator('[data-password-argv-warning]')).toBeVisible({ timeout: 5000 })
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeHidden()
    await page.keyboard.press('Alt+F')
    await page.getByRole('menuitem', { name: /Checkout SVN/ }).click()
    await expect(page.getByRole('dialog').locator('[data-password-argv-warning]')).toContainText('1.9.7')
  })

  test('svn ≥ 1.10: no password warning', async ({ page }) => {
    await open(page, '', { clock: false })
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('button', { name: /Update/ }).first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible({ timeout: 5000 })
    await expect(dialog.locator('[data-password-argv-warning]')).toHaveCount(0)
  })
})

test.describe('activity log', () => {
  test('errors stay reviewable in Help › Activity log', async ({ page }) => {
    await open(page, 'discardchanged')
    await unstagedList(page).getByRole('option', { name: /go\.sum/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: /Discard Changes/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Discard', exact: true }).click()
    await expect(page.getByText('Files changed since you confirmed — review again').first()).toBeVisible()
    await page.keyboard.press('Alt+H')
    await page.getByRole('menuitem', { name: 'Activity Log' }).click()
    const log = page.locator('[data-activity-log]')
    await expect(log).toBeVisible()
    await expect(log.locator('[data-activity-kind="error"]').first()).toContainText('Files changed since you confirmed')
    await page.keyboard.press('Escape')
    await expect(log).toBeHidden()
  })
})

test.describe('commit scope and settings notices', () => {
  test('svn commit that needs unselected rows offers to select them', async ({ page }) => {
    await open(page, 'commitneedschildren', { clock: false })
    await spy(page, ['Stage'])
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('textbox', { name: 'Commit message' }).fill('fix: config')
    await page.getByRole('button', { name: /^Commit \d+ files?$/ }).click()
    const dialog = page.getByRole('dialog').or(page.getByRole('alertdialog'))
    await expect(dialog).toContainText('notes.txt')
    await dialog.getByRole('button', { name: 'Also select these 2 items' }).click()
    const [args] = await waitCalls(page, 'Stage')
    expect(args).toEqual(['d:/work/legacy-svn', ['docs/README.txt', 'notes.txt']])
    await expect(page.getByText('Selected 2 more items — review them and commit again').first()).toBeVisible()
  })

  test('a corrupt settings file is reported once at startup with its backup path', async ({ page }) => {
    await open(page, 'corruptsettings')
    await expect(page.getByText('The settings file was corrupt — default settings are used').first()).toBeVisible()
    await expect(page.getByText(/settings\.json\.corrupt-20261215T100000Z\.bak/).first()).toBeVisible()
  })
})
