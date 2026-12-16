// GitHub connection + clone from the account's repository list (dev mock).
import { expect, test } from '@playwright/test'
import { calls, open, spy } from './helpers'

const dialog = (page: import('@playwright/test').Page) => page.getByRole('dialog', { name: 'Clone Git repository' })

async function openGitHubTab(page: import('@playwright/test').Page) {
  await page.getByRole('button', { name: /^From GitHub…/ }).click()
  const dlg = dialog(page)
  await expect(dlg.getByRole('tab', { name: 'GitHub' })).toHaveAttribute('aria-selected', 'true')
  return dlg
}

test.describe('clone from GitHub', () => {
  test('not connected: Connect button and the token path are visible', async ({ page }) => {
    await open(page, 'welcome')
    const dlg = await openGitHubTab(page)
    await expect(dlg.getByRole('button', { name: 'Connect GitHub' })).toBeVisible()
    await expect(dlg.getByRole('button', { name: 'Use a personal access token' })).toBeVisible()
    await expect(dlg.getByRole('button', { name: 'Clone', exact: true })).toBeDisabled()
  })

  test('connect → list → search → select fills the URL → clone opens the repo', async ({ page }) => {
    const errors = await open(page, 'welcome')
    await spy(page, ['StartClone'])
    const dlg = await openGitHubTab(page)
    await dlg.getByRole('button', { name: 'Connect GitHub' }).click()
    const list = dlg.getByRole('listbox', { name: 'GitHub repositories' })
    await expect(list.getByRole('option').first()).toBeVisible({ timeout: 8000 })
    await expect(dlg.getByText('Connected as octocat')).toBeVisible()
    // Virtualized: far fewer rows than the 60 repositories are in the DOM.
    expect(await list.getByRole('option').count()).toBeLessThan(30)
    await dlg.getByRole('searchbox', { name: 'Search repositories' }).fill('ROCKET')
    await expect(list.getByRole('option', { name: /web-portal/ })).toHaveCount(0)
    await list.getByRole('option', { name: /^acme\/rocket(?!-)/ }).click()
    await expect(dlg.getByText('https://github.com/acme/rocket.git')).toBeVisible()
    await expect(dlg.getByLabel('Folder name')).toHaveValue('rocket')
    await dlg.getByRole('radio', { name: 'SSH' }).click()
    await expect(dlg.getByText('git@github.com:acme/rocket.git')).toBeVisible()
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    expect((await calls(page, 'StartClone'))[0]).toEqual(['git@github.com:acme/rocket.git', 'D:\\work\\web-portal\\rocket', false])
    await expect(page.getByRole('tab', { name: /rocket/ })).toHaveAttribute('aria-selected', 'true', { timeout: 8000 })
    expect(errors).toEqual([])
  })

  test('keyboard: arrows move, Enter picks', async ({ page }) => {
    await open(page, 'welcome&ghconnected')
    const dlg = await openGitHubTab(page)
    const list = dlg.getByRole('listbox', { name: 'GitHub repositories' })
    await expect(list.getByRole('option').first()).toBeVisible()
    await list.focus()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await expect(list.getByRole('option', { selected: true })).toHaveCount(1)
    await expect(dlg.getByLabel('Folder name')).not.toHaveValue('')
  })

  test('a remembered login reconnects silently', async ({ page }) => {
    await open(page, 'welcome&ghsaved')
    const dlg = await openGitHubTab(page)
    await expect(dlg.getByText('Connected as octocat')).toBeVisible()
  })

  test('a rejected token (401) shows the error and the Reconnect state', async ({ page }) => {
    await open(page, 'welcome&ghconnected&gh401')
    const dlg = await openGitHubTab(page)
    await expect(dlg.getByRole('alert')).toContainText('GitHub refused the sign-in')
    await expect(dlg.getByRole('button', { name: 'Reconnect' })).toBeVisible()
    await expect(dlg.getByRole('button', { name: 'Use a personal access token' }).first()).toBeVisible()
  })

  test('rate limiting is explained', async ({ page }) => {
    await open(page, 'welcome&ghconnected&ghrate')
    const dlg = await openGitHubTab(page)
    await expect(dlg.getByRole('alert')).toContainText('rate limiting')
  })

  test('a capped list says so', async ({ page }) => {
    await open(page, 'welcome&ghconnected&ghcapped')
    const dlg = await openGitHubTab(page)
    await expect(dlg.locator('[data-gh-capped]')).toContainText('Only the first 60 repositories')
  })

  test('no helper credential points to the personal access token; a bad token is refused, a good one connects', async ({ page }) => {
    await open(page, 'welcome&ghnocred')
    const dlg = await openGitHubTab(page)
    await dlg.getByRole('button', { name: 'Connect GitHub' }).click()
    await expect(dlg.getByRole('alert')).toContainText('no GitHub credentials')
    await dlg.getByRole('button', { name: 'Use a personal access token' }).first().click()
    await dlg.getByLabel('Personal access token').fill('bad')
    await dlg.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(dlg.getByRole('alert')).toContainText('GitHub refused the sign-in')
    await dlg.getByLabel('Personal access token').fill('ghp_good')
    await dlg.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(dlg.getByText('Connected as octocat').first()).toBeVisible()
  })

  test('File > GitHub Account… disconnects', async ({ page }) => {
    await open(page, 'ghconnected')
    await page.getByRole('menuitem', { name: 'File' }).click()
    await page.getByRole('menuitem', { name: 'GitHub Account…' }).click()
    const dlg = page.getByRole('dialog', { name: 'GitHub account' })
    await expect(dlg.getByText('Connected as octocat')).toBeVisible()
    await expect(dlg.getByText(/git push\/pull keeps working/)).toBeVisible()
    await dlg.getByRole('button', { name: 'Disconnect' }).click()
    await expect(dlg.getByRole('button', { name: 'Connect GitHub' })).toBeVisible()
  })
})
