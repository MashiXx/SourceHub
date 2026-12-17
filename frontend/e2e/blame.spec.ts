// File history and blame against the dev mock: opened from a file row's context menu and from the
// Repository menu commands; blame gutter grouping, uncommitted lines, jump to History, big files,
// binary / not-UTF-8 notices and the SVN entry points.
import { expect, test } from '@playwright/test'
import { calls, open, sidebarNav, spy, waitCalls } from './helpers'

const blame = (page: import('@playwright/test').Page) => page.locator('[data-blame]')
// The Changes list (the History panel beside the Diff lists commit files too).
const fileRow = (page: import('@playwright/test').Page, name: string | RegExp) => page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name })

// Classic gives the History panel the lower part of the dock: maximize it where a test needs the
// commit's file list (the commit detail is cramped otherwise).
const maximizeHistory = (page: import('@playwright/test').Page) => page.locator('.dv-tab[data-tab-panel-id="history"]').dblclick()

test.describe('blame', () => {
  test('row context menu opens Blame; gutter groups lines, uncommitted lines say so', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['Blame'])
    await fileRow(page, /app\.go/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Blame' }).click()
    await expect(blame(page)).toBeVisible()
    await expect(blame(page)).toContainText('internal/app/app.go')
    const [args] = await waitCalls(page, 'Blame')
    expect(args.slice(1)).toEqual(['internal/app/app.go', ''])
    const gutter = blame(page).locator('.cm-blameGutter')
    await expect(gutter).toContainText('Trần Minh Anh')
    await expect(gutter).toContainText('Not committed yet')
    // Only the first line of a group shows the commit.
    expect(await gutter.locator('.cm-blameCell.first').count()).toBeLessThan(await gutter.locator('.cm-blameCell').count())
    // Keyboard: arrows move the current line, the status line describes it.
    await blame(page).locator('.cm-content').focus()
    await page.keyboard.press('ArrowDown')
    await expect(blame(page).getByRole('status')).toContainText('Line 2 of 36')
    // Back returns to Local Changes.
    await blame(page).getByRole('button', { name: 'Back' }).click()
    await expect(blame(page)).toBeHidden()
    await expect(fileRow(page, /app\.go/)).toBeVisible()
    expect(errors).toEqual([])
  })

  test('clicking a gutter commit jumps to it in History', async ({ page }) => {
    const errors = await open(page)
    await fileRow(page, /app\.go/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Blame' }).click()
    const first = blame(page).locator('.cm-blameCell.first:not(.uncommitted)').first()
    await expect(first).toBeVisible()
    await first.click()
    await expect(page.getByRole('listbox', { name: /commit history/i }).getByRole('option', { selected: true })).toContainText('feat(app): watch repositories')
    expect(errors).toEqual([])
  })

  test('Repository menu: file.blame / file.history act on the selected file', async ({ page }) => {
    await open(page)
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await expect(page.getByRole('menuitem', { name: 'Blame Selected File' })).toBeDisabled()
    await page.keyboard.press('Escape')
    await fileRow(page, /app\.go/).click()
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await page.getByRole('menuitem', { name: 'History of Selected File' }).click()
    await expect(page.locator('[data-file-history]')).toBeVisible()
  })

  test('big file (6,000 lines) renders only the visible lines', async ({ page }) => {
    const errors = await open(page, 'bigblame')
    await fileRow(page, /app\.go/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Blame' }).click()
    await expect(blame(page).getByText('6000 lines')).toBeVisible()
    const rendered = await blame(page).locator('.cm-line').count()
    expect(rendered).toBeGreaterThan(5)
    expect(rendered).toBeLessThan(300)
    await blame(page).locator('.cm-content').focus()
    await page.keyboard.press('End')
    await expect(blame(page).getByRole('status')).toContainText('Line 6000 of 6000')
    expect(errors).toEqual([])
  })

  test('binary, non-UTF-8 files show a clear message; untracked rows have no Blame entry', async ({ page }) => {
    const errors = await open(page, 'blamefiles')
    for (const [name, text] of [[/logo\.png/, 'is a binary file'], [/latin1\.txt/, 'not UTF-8 text']] as const) {
      await fileRow(page, name).click({ button: 'right' })
      await page.getByRole('menuitem', { name: 'Blame' }).click()
      await expect(blame(page).getByRole('status').first()).toContainText(text)
      await expect(blame(page).locator('.cm-content')).toHaveCount(0)
      await blame(page).getByRole('button', { name: 'Back' }).click()
    }
    await fileRow(page, /tệp mới/).click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'File history' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Blame' })).toHaveCount(0)
    expect(errors).toEqual([])
  })
})

test.describe('historical files', () => {
  test('a commit file row blames at that commit; the commands follow the visible list', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['Blame'])
    // Select a file in Local Changes, then a file of a commit in History.
    await fileRow(page, /app\.go/).click()
    await sidebarNav(page, 'History').click()
    await maximizeHistory(page)
    await page.getByRole('listbox', { name: 'Commit history' }).getByRole('option').first().click()
    const files = page.getByRole('listbox', { name: /files/i }).last()
    await files.getByRole('option', { name: /App\.svelte/ }).click()
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await page.getByRole('menuitem', { name: 'Blame Selected File' }).click()
    const [args] = await waitCalls(page, 'Blame')
    expect(args[1]).toBe('frontend/src/App.svelte') // the commit's file, not Local Changes' app.go
    expect(String(args[2])).toMatch(/^ed11d0c5a1/) // at the commit
    expect(errors).toEqual([])
  })

  test('row menu of a commit file blames at the commit', async ({ page }) => {
    await open(page)
    await spy(page, ['Blame'])
    await sidebarNav(page, 'History').click()
    await maximizeHistory(page)
    await page.getByRole('listbox', { name: 'Commit history' }).getByRole('option').first().click()
    await page.getByRole('listbox', { name: /files/i }).last().getByRole('option', { name: /app\.go/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Blame' }).click()
    const [args] = await waitCalls(page, 'Blame')
    expect(args.slice(1)).toEqual(['internal/app/app.go', expect.stringMatching(/^ed11d0c5a1/)])
  })
})

test.describe('file history', () => {
  test('row menu opens the history; the diff uses the path at that commit', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['FileLog', 'FileDiff'])
    await fileRow(page, /app\.go/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'File history' }).click()
    const view = page.locator('[data-file-history]')
    await expect(view).toBeVisible()
    const list = view.getByRole('listbox', { name: /Commits that changed app\.go/ })
    await expect(list.getByRole('option')).toHaveCount(7)
    expect((await waitCalls(page, 'FileLog'))[0].slice(1, 2)).toEqual(['internal/app/app.go'])
    // The 5th commit renamed the file (path = new name, oldPath = before); older ones carry the old path.
    await list.getByRole('option').nth(4).click()
    await expect(list.getByRole('option').nth(4)).toContainText('old-name.ts → app.go')
    await expect.poll(async () => (await calls(page, 'FileDiff')).some((a) => (a[1] as any).path === 'internal/app/app.go' && (a[1] as any).oldPath === 'frontend/src/old-name.ts')).toBe(true)
    await list.getByRole('option').nth(5).click()
    await expect.poll(async () => (await calls(page, 'FileDiff')).some((a) => (a[1] as any).path === 'frontend/src/old-name.ts' && (a[1] as any).oldPath === '')).toBe(true)
    // Back returns to where it was opened from.
    await view.getByRole('button', { name: 'Back' }).click()
    await expect(view).toBeHidden()
    expect(errors).toEqual([])
  })

  test('commit file rows and the SVN repo offer file history and blame', async ({ page }) => {
    const errors = await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await fileRow(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Blame' }).click()
    await expect(blame(page).locator('.cm-blameGutter')).toContainText('r1287')
    await blame(page).getByRole('button', { name: 'File history' }).click()
    await expect(page.locator('[data-file-history]')).toBeVisible()
    await page.locator('[data-file-history]').getByRole('button', { name: 'Back' }).click()
    expect(errors).toEqual([])
  })
})
