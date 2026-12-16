// Clone / Init flows against the dev mock (File menu and Welcome actions).
import { expect, test } from '@playwright/test'
import { open } from './helpers'

test.describe('clone and init', () => {
  test('welcome offers Open, Clone, New repository and Checkout SVN', async ({ page }) => {
    await open(page, 'welcome')
    for (const n of [/Open Folder/, /^Clone…/, /^New Repository…/, /Checkout SVN/]) await expect(page.getByRole('button', { name: n })).toBeVisible()
  })

  test('clone from a URL opens the repo as a tab; the folder name follows the URL', async ({ page }) => {
    const errors = await open(page, 'welcome')
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await expect(dlg.getByRole('tab', { name: 'URL' })).toHaveAttribute('aria-selected', 'true')
    await expect(dlg.getByRole('button', { name: 'Clone', exact: true })).toBeDisabled()
    await dlg.getByLabel('Repository URL or path').fill('https://github.com/acme/rocket.git')
    await expect(dlg.getByLabel('Folder name')).toHaveValue('rocket')
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await expect(dlg.getByText(/Will clone into: D:\\work\\web-portal\\rocket/)).toBeVisible()
    await dlg.getByLabel('Also clone submodules (--recurse-submodules)').check()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    await expect(dlg.getByText('Cloning…')).toBeVisible()
    await expect(page.getByRole('tab', { name: /rocket/ })).toHaveAttribute('aria-selected', 'true', { timeout: 8000 })
    await expect(dlg).toHaveCount(0)
    expect(errors).toEqual([])
  })

  test('an invalid URL is flagged and cannot be submitted', async ({ page }) => {
    await open(page, 'welcome')
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await dlg.getByLabel('Repository URL or path').fill('--upload-pack=evil')
    await expect(dlg.getByText('This address cannot be cloned.')).toBeVisible()
    await expect(dlg.getByRole('button', { name: 'Clone', exact: true })).toBeDisabled()
  })

  test('Escape while cloning cancels it and keeps the dialog', async ({ page }) => {
    await open(page, 'welcome')
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await dlg.getByLabel('Repository URL or path').fill('https://github.com/acme/rocket.git')
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    await expect(dlg.getByText('Cloning…')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dlg.getByText('Cloning…')).toHaveCount(0)
    await expect(dlg).toBeVisible()
    await expect(page.getByRole('tab', { name: /rocket/ })).toHaveCount(0)
  })

  test('an auth failure is shown with a clear message', async ({ page }) => {
    await open(page, 'welcome&clonefail')
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await dlg.getByLabel('Repository URL or path').fill('https://github.com/acme/private.git')
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    await expect(dlg.getByRole('alert')).toContainText('Sign-in required or no access to https://github.com/acme/private.git', { timeout: 8000 })
  })

  test('File > Initialize reports a folder that already is a repository', async ({ page }) => {
    await open(page)
    await page.getByRole('menuitem', { name: 'File' }).click()
    await expect(page.getByRole('menuitem', { name: 'Clone Git Repository…' })).toBeVisible()
    await page.getByRole('menuitem', { name: 'Initialize Git Repository…' }).click()
    // The mock's folder picker returns an existing repo: init is refused with already_repo.
    await expect(page.getByText('Could not create the Git repository')).toBeVisible()
    await expect(page.getByText(/is already a Git repository/)).toBeVisible()
  })
})
