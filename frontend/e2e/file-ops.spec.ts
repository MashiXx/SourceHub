// File operations (context menu of the file rows) and "Update to revision" against the dev mock.
import { expect, test, type Page } from '@playwright/test'
import { calls, open, sidebarNav, spy, waitCalls } from './helpers'

const SVN = 'd:/work/legacy-svn'
const row = (page: Page, name: string | RegExp) => page.getByRole('option', { name })

async function openSvn(page: Page, query = '') {
  const errors = await open(page, query, { clock: false })
  await page.getByRole('tab', { name: /legacy-svn/ }).click()
  return errors
}

test.describe('file operations', () => {
  test('SVN: Add on an untracked file; Ignore goes to svn:ignore, not .gitignore', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['AddFiles', 'IgnoreFiles'])
    await row(page, /notes\.txt/).click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Ignore (add to .gitignore)' })).toHaveCount(0)
    await page.getByRole('menuitem', { name: 'Ignore (add to svn:ignore)' }).click()
    const [ign] = await waitCalls(page, 'IgnoreFiles')
    expect(ign).toEqual([SVN, ['notes.txt']])
    await expect(page.locator('[data-mutation]')).toHaveCount(0) // the row menu is empty while a mutation runs
    await row(page, /notes\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Add to SVN (svn add)' }).click()
    const [args] = await waitCalls(page, 'AddFiles')
    expect(args).toEqual([SVN, ['notes.txt']])
    expect(errors).toEqual([])
  })

  test('Delete asks first; Cancel changes nothing, "stop tracking" keeps the file', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['RemoveFiles'])
    await row(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Delete…' }).click()
    const dlg = page.getByRole('alertdialog')
    await expect(dlg).toContainText('docs/README.txt')
    await expect(dlg).toContainText('uncommitted changes are lost')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    expect(await calls(page, 'RemoveFiles')).toHaveLength(0)

    await row(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Delete…' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Stop tracking only (keep files)' }).click()
    const [args] = await waitCalls(page, 'RemoveFiles')
    expect(args).toEqual([SVN, ['docs/README.txt'], true])
    await expect(page.locator('[data-mutation]')).toHaveCount(0) // the row menu is empty while a mutation runs

    await row(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Delete…' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete files' }).click()
    const all = await waitCalls(page, 'RemoveFiles', 2)
    expect(all[1]).toEqual([SVN, ['docs/README.txt'], false])
    expect(errors).toEqual([])
  })

  test('Rename / Move validates the target and shows the backend refusal inline', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['MoveFile'])
    await row(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Rename / Move…' }).click()
    const dlg = page.getByRole('dialog', { name: 'Rename / Move' })
    const input = dlg.getByRole('textbox')
    await expect(input).toHaveValue('docs/README.txt')
    const submit = dlg.getByRole('button', { name: 'Move' })
    await expect(submit).toBeDisabled() // unchanged
    await input.fill('')
    await expect(submit).toBeDisabled()
    await input.fill('../outside.txt')
    await expect(dlg.getByRole('alert')).toContainText('outside the repository')
    await expect(submit).toBeDisabled()
    await input.fill('/abs/x.txt')
    await expect(dlg.getByRole('alert')).toContainText('not an absolute path')
    await input.fill('docs/existing.txt')
    await submit.click()
    await expect(dlg.getByRole('alert')).toContainText('already exists')
    await expect(dlg).toBeVisible()
    await input.fill('docs/Guide.txt')
    await submit.click()
    await expect(dlg).toBeHidden()
    const all = await waitCalls(page, 'MoveFile', 2)
    expect(all[1]).toEqual([SVN, 'docs/README.txt', 'docs/Guide.txt'])
    expect(errors).toEqual([])
  })

  test('Git: Ignore appends to .gitignore; no svn add; rename available', async ({ page }) => {
    const errors = await open(page, '', { clock: false })
    await spy(page, ['IgnoreFiles'])
    await row(page, /tệp mới\.txt/).click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Add to SVN (svn add)' })).toHaveCount(0)
    await expect(page.getByRole('menuitem', { name: 'Rename / Move…' })).toBeVisible()
    await page.getByRole('menuitem', { name: 'Ignore (add to .gitignore)' }).click()
    const [args] = await waitCalls(page, 'IgnoreFiles')
    expect(args[1]).toEqual(['thư mục/tệp mới.txt'])
    expect(errors).toEqual([])
  })
})

test.describe('update to revision', () => {
  test('dialog: HEAD or a number, validated', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['StartUpdate'])
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await page.getByRole('menuitem', { name: 'Update to Revision…' }).click()
    const dlg = page.getByRole('dialog', { name: 'Update to revision' })
    await expect(dlg).toContainText('r1287')
    await dlg.getByRole('radio', { name: 'A specific revision' }).check()
    const input = dlg.getByRole('textbox')
    const submit = dlg.getByRole('button', { name: 'Update', exact: true })
    await expect(submit).toBeDisabled()
    await input.fill('abc')
    await expect(dlg.getByRole('alert')).toContainText('must be a number')
    await expect(submit).toBeDisabled()
    await input.fill('r1280')
    await submit.click()
    await expect(dlg).toBeHidden()
    const [args] = await waitCalls(page, 'StartUpdate')
    expect(args).toEqual([SVN, '1280'])
    expect(errors).toEqual([])
  })

  test('HEAD sends an empty revision; the Git repo has no such command', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['StartUpdate'])
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await page.getByRole('menuitem', { name: 'Update to Revision…' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click()
    const [args] = await waitCalls(page, 'StartUpdate')
    expect(args).toEqual([SVN, ''])
    await page.getByRole('tab', { name: /sourcehub/i }).click()
    await page.getByRole('menuitem', { name: /Repository/ }).click()
    await expect(page.getByRole('menuitem', { name: 'Update to Revision…' })).toBeDisabled()
    expect(errors).toEqual([])
  })

  test('history row menu opens the dialog with that revision', async ({ page }) => {
    const errors = await openSvn(page)
    await spy(page, ['StartUpdate'])
    await sidebarNav(page, 'History').click()
    const first = page.getByRole('listbox', { name: /commit history/i }).getByRole('option').first()
    await first.click({ button: 'right' })
    await page.getByRole('menuitem', { name: /^Update working copy to r\d+…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Update to revision' })
    await expect(dlg.getByRole('radio', { name: 'A specific revision' })).toBeChecked()
    await expect(dlg.getByRole('textbox')).toHaveValue(/^\d+$/)
    await dlg.getByRole('button', { name: 'Update', exact: true }).click()
    const [args] = await waitCalls(page, 'StartUpdate')
    expect(String(args[1])).toMatch(/^\d+$/)
    expect(errors).toEqual([])
  })

  test('global shortcuts do not fire under an open file dialog', async ({ page }) => {
    const errors = await openSvn(page)
    await row(page, /README\.txt/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Rename / Move…' }).click()
    await expect(page.getByRole('dialog', { name: 'Rename / Move' })).toBeVisible()
    await page.keyboard.press('Control+w') // would close the tab
    await page.waitForTimeout(300)
    await expect(page.getByRole('tab', { name: /legacy-svn/ })).toBeVisible()
    await expect(page.getByRole('dialog', { name: 'Rename / Move' })).toBeVisible()
    expect(errors).toEqual([])
  })
})
