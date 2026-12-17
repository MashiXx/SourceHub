// Branch & tag management against the dev mock (sidebar context menus, toolbar dialog).
import { expect, test } from '@playwright/test'
import { calls, open, spy } from './helpers'

test.describe('branches & tags', () => {
  test('toolbar Branch button → dialog → new branch appears in the sidebar', async ({ page }) => {
    const errors = await open(page)
    await page.getByRole('button', { name: 'Branch', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Create branch' })
    await expect(dialog).toBeVisible()
    // invalid name: inline problem, submit disabled
    await dialog.getByRole('textbox', { name: /Branch name/ }).fill('bad..name')
    await expect(dialog.getByRole('alert')).toContainText('..')
    await expect(dialog.getByRole('button', { name: 'Create branch' })).toBeDisabled()
    await dialog.getByRole('textbox', { name: /Branch name/ }).fill('feature/from-e2e')
    await dialog.getByRole('button', { name: 'Create branch' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('complementary').getByRole('button', { name: /^from-e2e/ })).toBeVisible()
    expect(errors).toEqual([])
  })

  test('double-click a branch checks it out', async ({ page }) => {
    await open(page)
    await spy(page, ['CheckoutBranch'])
    await page.getByRole('button', { name: 'develop', exact: true }).first().dblclick()
    await expect.poll(async () => (await calls(page, 'CheckoutBranch')).length).toBe(1)
    expect((await calls(page, 'CheckoutBranch'))[0].slice(1)).toEqual(['develop'])
  })

  test('branch context menu: keyboard (Shift+F10), rename via dialog', async ({ page }) => {
    await open(page)
    const row = page.getByRole('button', { name: 'develop', exact: true }).first()
    await row.focus()
    await page.keyboard.press('Shift+F10')
    const menu = page.getByRole('menu', { name: 'develop' })
    await expect(menu).toBeVisible()
    await expect(menu.getByRole('menuitem').first()).toBeFocused()
    await menu.getByRole('menuitem', { name: 'Rename…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Rename branch' })
    await dialog.getByRole('textbox', { name: /Branch name/ }).fill('develop-2')
    await dialog.getByRole('button', { name: 'Rename' }).click()
    await expect(page.getByRole('button', { name: 'develop-2', exact: true })).toBeVisible()
  })

  test('Escape closes the context menu and returns focus to the row', async ({ page }) => {
    await open(page)
    const row = page.getByRole('button', { name: 'develop', exact: true }).first()
    await row.click({ button: 'right' })
    const menu = page.getByRole('menu', { name: 'develop' })
    await expect(menu).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
    await expect(row).toBeFocused()
  })

  test('deleting an unmerged branch asks for a force delete', async ({ page }) => {
    await open(page)
    const row = page.getByRole('button', { name: 'crlf-handling', exact: true }).first()
    await row.click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Delete branch…' }).click()
    await page.getByRole('alertdialog', { name: 'Delete branch' }).getByRole('button', { name: 'Delete', exact: true }).click()
    const force = page.getByRole('alertdialog', { name: 'Branch is not merged' })
    await expect(force).toBeVisible()
    await force.getByRole('button', { name: 'Force delete' }).click()
    await expect(row).toBeHidden()
  })

  test('tag menu: push tag calls the backend; SVN repos get no ref menu', async ({ page }) => {
    await open(page)
    await spy(page, ['PushTag'])
    await page.getByRole('button', { name: 'v0.2.0', exact: true }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Push tag to remote' }).click()
    await expect.poll(async () => (await calls(page, 'PushTag')).length).toBe(1)
    expect((await calls(page, 'PushTag'))[0].slice(2)).toEqual(['v0.2.0', false])

    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByRole('button', { name: 'Branch', exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: /^trunk/ }).first().click({ button: 'right' })
    await expect(page.getByRole('menu')).toHaveCount(0)
  })

  test('checkout blocked by local changes offers stash, switch and restore (SmartGit-style)', async ({ page }) => {
    await open(page, 'dirtycheckout')
    await spy(page, ['StashSave', 'CheckoutBranch', 'StashApply'])
    await page.getByRole('button', { name: 'develop', exact: true }).first().dblclick()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await expect(dlg).toContainText('develop')
    await dlg.getByRole('button', { name: 'Stash and switch' }).click()
    await expect(page.getByText('Switched to develop; your changes are back').first()).toBeVisible()
    const save = await calls(page, 'StashSave')
    expect(save[0][1]).toContain('develop')
    expect(save[0][2]).toBe(true) // untracked files too
    expect(await calls(page, 'CheckoutBranch')).toHaveLength(2) // refused, then after the stash
    const apply = await calls(page, 'StashApply')
    expect(apply[0][3]).toBe(true) // popped
  })

  test('a pop conflict after the stash-switch keeps the stash and says only that', async ({ page }) => {
    await open(page, 'dirtycheckout&stashconflict')
    await page.getByRole('button', { name: 'develop', exact: true }).first().dblclick()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dlg.getByRole('button', { name: 'Stash and switch' }).click()
    await expect(page.getByText('your changes stay in the stash').first()).toBeVisible()
    await expect(page.getByText('your changes are back')).toHaveCount(0)
  })

  test('declining the auto-stash leaves everything as it was', async ({ page }) => {
    await open(page, 'dirtycheckout')
    await spy(page, ['StashSave'])
    await page.getByRole('button', { name: 'develop', exact: true }).first().dblclick()
    const dlg = page.getByRole('alertdialog').or(page.getByRole('dialog'))
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    expect(await calls(page, 'StashSave')).toEqual([])
  })

  test('remote branch with an existing local namesake offers "Check out local branch"', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'app-shell', exact: true }).last().click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Check out local branch "feature/app-shell"' })).toBeVisible()
  })
})
