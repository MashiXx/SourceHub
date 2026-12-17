// Hunk and line staging in the Local Changes diff (dev mock: StageLines / DiscardLines).
import { expect, test, type Page } from '@playwright/test'
import { calls, open, spy, waitCalls } from './helpers'
import { mockDiffs } from '../src/dev-mock-data'
import { applySelection, hunkIds, hunks } from '../src/lib/components/line-select'

/** The Diff panel (the History panel beside it shows commit diffs too). */
const dockDiff = (page: import('@playwright/test').Page) => page.locator('[data-dock-panel="diff"]')

const REPO = 'd:/mashicode/sourcehub'
const unstagedList = (page: Page) => page.getByRole('listbox', { name: 'Changes', exact: true })
const stagedList = (page: Page) => page.getByRole('listbox', { name: 'Changes', exact: true })
const after = (page: Page) => page.locator('.cm-merge-b')

async function showAppGo(page: Page) {
  await unstagedList(page).getByRole('option', { name: /app\.go/ }).click()
  await expect(after(page).locator('.cm-hunkHeader').first()).toBeVisible()
}

test.describe('line staging', () => {
  test('stage hunk writes the index side built from the shown diff', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['StageLines', 'DiscardLines'])
    await showAppGo(page)
    const header = after(page).locator('.cm-hunkHeader').first()
    await header.hover()
    // Unstaged diff: Stage hunk + Discard hunk; the old side's header has no buttons.
    await expect(header.getByRole('button')).toHaveText(['Stage hunk', 'Discard hunk…'])
    await expect(page.locator('.cm-merge-a .cm-hunkHeader button')).toHaveCount(0)
    await header.getByRole('button', { name: 'Stage hunk' }).click()
    const [args] = await waitCalls(page, 'StageLines')
    expect(args[0]).toBe(REPO)
    expect(args[1]).toBe('internal/app/app.go')
    // Expected index = the shown old side; content = old side + the first hunk.
    const d = mockDiffs['internal/app/app.go']
    expect(args[2]).toBe(d.old)
    expect(args[3]).toBe(applySelection(d.old, d.new, new Set(hunkIds(hunks(d.old, d.new)!, 0)), 'stage'))
    expect(args[3]).not.toBe(d.old)
    expect(await calls(page, 'DiscardLines')).toHaveLength(0)
    expect(errors).toEqual([])
  })

  test('gutter selection, S stages lines, Escape clears', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines'])
    await showAppGo(page)
    const boxes = after(page).locator('.cm-selGutter .cm-selBox')
    await boxes.first().click()
    const bar = page.getByRole('toolbar', { name: '1 line selected' })
    await expect(bar).toBeVisible()
    await expect(after(page).locator('.cm-line.cm-selLine')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(bar).toBeHidden()
    // Shift+click extends from the anchor.
    await boxes.nth(0).click()
    await boxes.nth(1).click({ modifiers: ['Shift'] })
    await expect(page.getByRole('toolbar', { name: '2 lines selected' })).toBeVisible()
    await page.keyboard.press('s')
    const [args] = await waitCalls(page, 'StageLines')
    expect(args[1]).toBe('internal/app/app.go')
  })

  test('keyboard: ] selects the next hunk, S stages it; hunk buttons are not Tab stops', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines'])
    await showAppGo(page)
    await expect(dockDiff(page).locator('.cm-hunkBtn[tabindex="-1"]').first()).toBeAttached()
    await expect(dockDiff(page).locator('.cm-hunkBtn:not([tabindex="-1"])')).toHaveCount(0)
    const after = dockDiff(page).getByRole('textbox', { name: 'After: app.go' })
    await expect(after).toHaveAttribute('aria-keyshortcuts', '[ ] S Delete Escape')
    await after.focus()
    await page.keyboard.press(']')
    await expect(page.getByRole('toolbar', { name: /lines? selected/ })).toBeVisible()
    await page.keyboard.press('s')
    const [args] = await waitCalls(page, 'StageLines')
    const d = mockDiffs['internal/app/app.go']
    expect(args[3]).toBe(applySelection(d.old, d.new, new Set(hunkIds(hunks(d.old, d.new)!, 0)), 'stage'))
  })

  test('discard lines asks first; a changed file is reported and not overwritten', async ({ page }) => {
    await open(page, 'linechanged')
    await spy(page, ['DiscardLines'])
    await showAppGo(page)
    await after(page).locator('.cm-selGutter .cm-selBox').first().click()
    await page.keyboard.press('Delete')
    const dialog = page.getByRole('alertdialog')
    await expect(dialog).toContainText('Discard 1 selected line in internal/app/app.go?')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    expect(await calls(page, 'DiscardLines')).toHaveLength(0)
    await page.getByRole('toolbar', { name: '1 line selected' }).getByRole('button', { name: /Discard lines/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Discard Lines' }).click()
    await waitCalls(page, 'DiscardLines')
    await expect(page.getByText('changed since you selected lines — review again').first()).toBeVisible()
  })

  test('staged diff offers Unstage only; U unstages selected lines', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines'])
    await stagedList(page).getByRole('option', { name: /App\.svelte/ }).click()
    const header = after(page).locator('.cm-hunkHeader').first()
    await expect(header).toBeVisible()
    await expect(header.getByRole('button')).toHaveText(['Unstage hunk'])
    await after(page).locator('.cm-selGutter .cm-selBox').first().click()
    await page.keyboard.press('s') // not offered here
    await page.keyboard.press('Delete') // not offered here
    await expect(page.getByRole('alertdialog')).toHaveCount(0)
    await page.keyboard.press('u')
    const [args] = await waitCalls(page, 'StageLines')
    expect(args[1]).toBe('frontend/src/App.svelte')
  })

  test('unified view: deleted rows are selectable from the gutter', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines'])
    await unstagedList(page).getByRole('option', { name: /app\.go/ }).click()
    await dockDiff(page).getByRole('button', { name: 'Unified' }).click()
    const rows = dockDiff(page).locator('.cm-selGutter .cm-selRows .cm-selBox')
    await expect(rows.first()).toBeVisible()
    await rows.first().click()
    await expect(page.getByRole('toolbar', { name: '1 line selected' })).toBeVisible()
    await expect(page.locator('.cm-deletedLine.cm-selLine')).toHaveCount(1)
    await page.getByRole('toolbar', { name: '1 line selected' }).getByRole('button', { name: /Stage lines/ }).click()
    await waitCalls(page, 'StageLines')
    await dockDiff(page).getByRole('button', { name: 'Side by side' }).click()
  })

  test('Repository menu: line commands follow the selection', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines'])
    await showAppGo(page)
    await page.getByRole('menuitem', { name: 'Repository' }).click()
    await expect(page.getByRole('menuitem', { name: /Stage Selected Lines/ })).toBeDisabled()
    await page.keyboard.press('Escape')
    await after(page).locator('.cm-selGutter .cm-selBox').first().click()
    await page.getByRole('menuitem', { name: 'Repository' }).click()
    await expect(page.getByRole('menuitem', { name: /Unstage Selected Lines/ })).toBeDisabled()
    await page.getByRole('menuitem', { name: /Stage Selected Lines/ }).first().click()
    const [args] = await waitCalls(page, 'StageLines')
    expect(args[1]).toBe('internal/app/app.go')
  })

  test('S typed outside the diff does nothing', async ({ page }) => {
    await open(page)
    await spy(page, ['StageLines', 'Stage'])
    await showAppGo(page)
    await after(page).locator('.cm-selGutter .cm-selBox').first().click()
    const msg = page.getByRole('textbox', { name: 'Commit message' })
    await msg.click()
    await page.keyboard.type('Ss')
    await expect(msg).toHaveValue('Ss')
    await unstagedList(page).focus()
    await page.keyboard.press('s')
    expect(await calls(page, 'StageLines')).toHaveLength(0)
  })

  test('no line selection for text that is not UTF-8', async ({ page }) => {
    await open(page, 'notutf8')
    await unstagedList(page).getByRole('option', { name: /app\.go/ }).click()
    await expect(after(page).locator('.cm-line').first()).toBeVisible()
    await expect(dockDiff(page).locator('.cm-selGutter')).toHaveCount(0)
    await expect(page.locator('.cm-hunkHeader')).toHaveCount(0)
  })

  test('no line selection for SVN', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option').first().click()
    await expect(page.locator('.cm-editor').first()).toBeVisible()
    await expect(dockDiff(page).locator('.cm-selGutter')).toHaveCount(0)
    await expect(page.locator('.cm-hunkHeader')).toHaveCount(0)
  })
})
