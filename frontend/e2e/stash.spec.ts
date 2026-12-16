// Stash against the dev mock: save with a message, list in the sidebar, pop, drop with confirm.
import { expect, test } from '@playwright/test'
import { calls, open, spy } from './helpers'

test.describe('stash', () => {
  test('Stash Changes… saves with a message and the stash appears in the sidebar', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['StashSave'])
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await page.getByRole('menuitem', { name: 'Stash Changes…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Stash changes' })
    await expect(dialog).toBeVisible()
    await dialog.getByRole('textbox', { name: /Message/ }).fill('my e2e stash')
    await dialog.getByLabel('Include untracked files').check()
    await dialog.getByRole('button', { name: 'Stash', exact: true }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('button', { name: 'my e2e stash', exact: true })).toBeVisible()
    expect((await calls(page, 'StashSave'))[0].slice(1)).toEqual(['my e2e stash', true, false])
    expect(errors).toEqual([])
  })

  test('selecting a stash shows its files and diff; pop removes it', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'WIP: stash dialog', exact: true }).click()
    await expect(page.getByText('stash@{0}').first()).toBeVisible()
    await expect(page.getByText('internal/vcs/git/stash.go').first()).toBeVisible()
    await page.getByRole('button', { name: /^Pop/ }).click()
    await expect(page.getByRole('button', { name: 'WIP: stash dialog', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'experiment with graph colors', exact: true })).toBeVisible()
  })

  test('drop asks to confirm and names the stash', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'experiment with graph colors', exact: true }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Drop stash…' }).click()
    const dlg = page.getByRole('alertdialog')
    await expect(dlg).toContainText('experiment with graph colors')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('button', { name: 'experiment with graph colors', exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'experiment with graph colors', exact: true }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Drop stash…' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Drop stash', exact: true }).click()
    await expect(page.getByRole('button', { name: 'experiment with graph colors', exact: true })).toHaveCount(0)
  })

  test('a conflicting pop keeps the stash and says so', async ({ page }) => {
    await open(page, 'stashconflict')
    await page.getByRole('button', { name: 'WIP: stash dialog', exact: true }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: /^Pop/ }).click()
    await expect(page.getByText(/The stash was kept/).first()).toBeVisible()
    await expect(page.getByRole('button', { name: 'WIP: stash dialog', exact: true })).toBeVisible()
  })

  test('a stale stash list is refused and reloaded', async ({ page }) => {
    await open(page, 'stashstale')
    await page.getByRole('button', { name: 'experiment with graph colors', exact: true }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: /^Pop/ }).click()
    await expect(page.getByText(/stash list changed/i).first()).toBeVisible()
    // the list was reloaded: the entry that was removed behind our back is gone
    await expect(page.getByRole('button', { name: 'WIP: stash dialog', exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'experiment with graph colors', exact: true })).toBeVisible()
  })

  test('SVN repos have no Stashes section', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByText('Stashes', { exact: true }).filter({ visible: true })).toHaveCount(0)
  })
})
