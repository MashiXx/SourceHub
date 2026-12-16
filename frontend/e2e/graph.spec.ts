// Commit graph and commit search in the History view (dev mock).
import { expect, test } from '@playwright/test'
import { calls, open, sidebarNav, spy } from './helpers'

test.describe('history graph and search', () => {
  test('rows carry a graph cell with one node each; the log asks for all refs', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['Log'])
    await sidebarNav(page, 'History').click()
    const list = page.getByRole('listbox', { name: 'Commit history' })
    await expect(list.getByRole('option').first()).toBeVisible()
    const rows = await list.getByRole('option').count()
    expect(rows).toBeGreaterThan(5)
    expect(await list.locator('[role="option"] svg[data-graph] circle').count()).toBe(rows)
    // the merge commit has two outgoing lines
    expect(await list.locator('[role="option"] svg[data-graph] path').count()).toBeGreaterThan(rows)
    const q = (await calls(page, 'Log'))[0][1] as { all: boolean }
    expect(q.all).toBe(true)
    expect(errors).toEqual([])
  })

  test('Ctrl+F focuses the search box; searching filters the list and hides the graph', async ({ page }) => {
    await open(page)
    await spy(page, ['Log'])
    await sidebarNav(page, 'History').click()
    const list = page.getByRole('listbox', { name: 'Commit history' })
    await expect(list.getByRole('option').first()).toBeVisible()
    await page.keyboard.press('Control+f')
    const box = page.getByRole('textbox', { name: 'Search commits' })
    await expect(box).toBeFocused()
    await box.fill('diff')
    await expect(list.getByRole('option')).toHaveCount(4)
    await expect(list.locator('svg[data-graph]')).toHaveCount(0)
    const last = (await calls(page, 'Log')).at(-1)![1] as { search: string; searchKind: string }
    expect(last).toMatchObject({ search: 'diff', searchKind: 'all' })
    // kind: author
    await page.getByRole('combobox', { name: 'Search in' }).selectOption('author')
    await expect(page.getByText('No commit matches "diff"')).toBeVisible()
    // Escape clears and brings the graph back
    await box.press('Escape')
    await expect(list.getByRole('option').first()).toBeVisible()
    await expect(list.locator('[role="option"] svg[data-graph]').first()).toBeVisible()
  })
})
