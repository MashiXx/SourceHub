// Merge / rebase / cherry-pick / revert / reset against the dev mock: sidebar and history
// context menus, the merge-conflict banner flow (Continue disabled until resolved), abort.
import { expect, test } from '@playwright/test'
import { calls, open, sidebarNav, spy } from './helpers'

test.describe('history editing', () => {
  test('merge conflict: banner counts conflicts, Continue waits until they are staged', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['Merge', 'ContinueOp', 'StartPull'])
    await page.getByRole('button', { name: 'diff-viewer', exact: true }).first().click({ button: 'right' })
    await page.getByRole('menuitem', { name: /^Merge "feature\/diff-viewer" into main/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Merge into main' })
    await dialog.getByLabel(/Always create a merge commit/).check()
    await dialog.getByRole('button', { name: 'Merge', exact: true }).click()
    await expect(dialog).toBeHidden()
    await expect.poll(async () => (await calls(page, 'Merge')).length).toBe(1)
    expect((await calls(page, 'Merge'))[0].slice(1)).toEqual(['feature/diff-viewer', { noFF: true, squash: false }])

    const banner = page.getByRole('region', { name: 'Operation in progress' })
    await expect(banner).toContainText('Merging')
    await expect(banner).toContainText('2 conflicted files left')
    await expect(banner.getByRole('button', { name: 'Continue' })).toBeDisabled()
    await expect(banner.getByRole('button', { name: 'Skip' })).toHaveCount(0) // a merge has no skip
    // pull is blocked while the merge is stopped
    await expect(page.getByRole('button', { name: /^Pull/ }).first()).toBeDisabled()

    // resolve: stage both conflicted rows
    for (const [name, left] of [['DiffView.svelte', '1 conflicted file left'], ['diff.go', 'All conflicts resolved']]) {
      const row = page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: new RegExp(name.replace('.', '\\.')) })
      await row.click()
      await page.keyboard.press('Space')
      await expect(banner).toContainText(left) // one mutation at a time: wait for the refresh
    }
    // the commit box offers "Continue merge" (empty message keeps git's default)
    await expect(page.getByRole('button', { name: 'Continue merge' })).toBeEnabled()
    await banner.getByRole('button', { name: 'Continue' }).click()
    await expect(banner).toBeHidden()
    expect((await calls(page, 'ContinueOp')).length).toBe(1)
    expect(errors).toEqual([])
  })

  test('abort asks for a danger confirmation', async ({ page }) => {
    await open(page, 'mergeconflict')
    await spy(page, ['AbortOp'])
    const banner = page.getByRole('region', { name: 'Operation in progress' })
    await banner.getByRole('button', { name: 'Abort' }).click()
    const dlg = page.getByRole('alertdialog')
    await expect(dlg).toContainText('Abort the merge')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(banner).toBeVisible()
    await banner.getByRole('button', { name: 'Abort' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Abort', exact: true }).click()
    await expect(banner).toBeHidden()
    expect((await calls(page, 'AbortOp')).length).toBe(1)
  })

  test('rebase onto a branch: confirm, then the banner shows the step', async ({ page }) => {
    await open(page)
    await spy(page, ['Rebase'])
    await page.getByRole('button', { name: 'develop', exact: true }).first().click({ button: 'right' })
    await page.getByRole('menuitem', { name: /^Rebase main onto "develop"/ }).click()
    await page.getByRole('dialog', { name: 'Rebase' }).getByRole('button', { name: 'Rebase', exact: true }).click()
    const banner = page.getByRole('region', { name: 'Operation in progress' })
    await expect(banner).toContainText('Rebasing')
    await expect(banner).toContainText('step 1/3')
    await expect(banner.getByRole('button', { name: 'Skip' })).toBeVisible()
    expect((await calls(page, 'Rebase'))[0].slice(1)).toEqual(['develop'])
  })

  test('history row menu: cherry-pick, merge commit refused, hard reset confirms', async ({ page }) => {
    await open(page)
    await spy(page, ['CherryPick', 'Reset'])
    await sidebarNav(page, 'History').click()
    const row = page.getByRole('option', { name: /side-by-side view/ })
    await row.click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Cherry-pick this commit' }).click()
    await expect.poll(async () => (await calls(page, 'CherryPick')).length).toBe(1)

    // merge commit: refused with a clear message
    await page.getByRole('option', { name: /Merge branch 'feature\/diff-viewer'/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Cherry-pick this commit' }).click()
    await expect(page.getByText(/is a merge commit/).first()).toBeVisible()

    // keyboard menu on the selected row → reset hard → danger confirm names branch and target
    await row.click()
    await page.keyboard.press('Shift+F10')
    await page.getByRole('menuitem', { name: 'Reset main to here…' }).click()
    const dialog = page.getByRole('dialog', { name: /Reset main to c8d1f02/ })
    await dialog.getByRole('radio', { name: /^Hard/ }).check()
    await dialog.getByRole('button', { name: /Reset Hard/ }).click()
    const confirmDlg = page.getByRole('alertdialog')
    await expect(confirmDlg).toContainText('"main"')
    await expect(confirmDlg).toContainText('c8d1f02')
    await expect(confirmDlg).toContainText('will be lost')
    await confirmDlg.getByRole('button', { name: 'Reset Hard', exact: true }).click()
    await expect.poll(async () => (await calls(page, 'Reset')).length).toBe(1)
    const args = (await calls(page, 'Reset'))[0]
    expect(args[2]).toBe('hard')
    expect(String(args[1])).toMatch(/^c8d1f02/)
  })
})
