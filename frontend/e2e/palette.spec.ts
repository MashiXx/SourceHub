// Command palette (Ctrl+Shift+P): fuzzy search over the command registry, keyboard model,
// recent-first ordering and "Go to branch…" (checkout through the Task 1 flow).
import { expect, test } from '@playwright/test'
import { calls, open, spy, waitCalls } from './helpers'

const palette = (page: import('@playwright/test').Page) => page.getByRole('dialog', { name: 'Command palette' })
const box = (page: import('@playwright/test').Page) => page.getByRole('combobox', { name: 'Type a command…' })

/** The mock opens its tabs asynchronously: repo-bound commands are enabled once the commit box exists. */
const ready = async (page: import('@playwright/test').Page) => {
  const errors = await open(page)
  await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
  return errors
}

test.describe('command palette', () => {
  test('opens with Ctrl+Shift+P, filters fuzzily and runs Fetch with Enter', async ({ page }) => {
    const errors = await ready(page)
    await spy(page, ['StartFetch'])
    await page.keyboard.press('Control+Shift+P')
    await expect(palette(page)).toBeVisible()
    await expect(box(page)).toBeFocused()
    await box(page).fill('ftch')
    const opts = palette(page).getByRole('option')
    await expect(opts.first()).toContainText('Fetch')
    await expect(opts.first()).toHaveAttribute('aria-selected', 'true')
    // The shortcut is shown with the registry's formatting.
    await expect(opts.first()).toContainText('Ctrl')
    await page.keyboard.press('Enter')
    await expect(palette(page)).toBeHidden()
    await waitCalls(page, 'StartFetch')
    expect(errors).toEqual([])
  })

  test('arrow keys move aria-activedescendant; Escape closes and restores focus', async ({ page }) => {
    await ready(page)
    await page.getByRole('textbox', { name: 'Commit message' }).focus()
    await page.keyboard.press('Control+Shift+P')
    const input = box(page)
    const first = await input.getAttribute('aria-activedescendant')
    await page.keyboard.press('ArrowDown')
    const second = await input.getAttribute('aria-activedescendant')
    expect(second).not.toBe(first)
    await expect(page.locator(`#${second}`)).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowUp')
    expect(await input.getAttribute('aria-activedescendant')).toBe(first)
    await page.keyboard.press('Escape')
    await expect(palette(page)).toBeHidden()
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeFocused()
  })

  test('traps focus; scoped diff commands and disabled commands are not listed', async ({ page }) => {
    await ready(page)
    await page.keyboard.press('Control+Shift+P')
    await page.keyboard.press('Tab')
    await expect(palette(page).locator(':focus')).toHaveCount(1)
    await box(page).fill('hunk')
    await expect(palette(page).getByRole('option')).toHaveCount(0)
    await box(page).fill('Cut')
    await expect(palette(page).getByRole('option', { name: /^Cut/ })).toHaveCount(0)
    await box(page).fill('fetch')
    await expect(palette(page).getByRole('option').first()).toContainText('Fetch')
  })

  test('recently run commands come first when the query is empty', async ({ page }) => {
    await ready(page)
    await page.keyboard.press('Control+Shift+P')
    await box(page).fill('zoom in')
    await page.keyboard.press('Enter')
    await page.keyboard.press('Control+Shift+P')
    await expect(palette(page).getByRole('option').first()).toContainText('Zoom In')
    await expect(palette(page).getByText('Recent', { exact: true })).toBeVisible()
  })

  test('Ctrl+P lists local and remote branches and checks out the chosen one', async ({ page }) => {
    const errors = await ready(page)
    await spy(page, ['CheckoutBranch'])
    await page.keyboard.press('Control+P')
    const dlg = page.getByRole('dialog', { name: 'Go to branch' })
    await expect(dlg).toBeVisible()
    await expect(dlg.getByRole('option', { name: /^main/ })).toContainText('current')
    await expect(dlg.getByRole('option', { name: /origin\/develop/ })).toBeVisible()
    await expect(dlg.getByRole('option', { name: /v0\.1\.0/ })).toHaveCount(0) // tags are not branches
    await page.getByRole('combobox').fill('diffv')
    await expect(dlg.getByRole('option').first()).toContainText('feature/diff-viewer')
    await page.keyboard.press('Enter')
    await expect(dlg).toBeHidden()
    const [args] = await waitCalls(page, 'CheckoutBranch')
    expect(args.slice(1)).toEqual(['feature/diff-viewer'])
    expect(errors).toEqual([])
  })

  test('"Go to Branch…" inside the palette switches the list; same repo', async ({ page }) => {
    await ready(page)
    await page.keyboard.press('Control+Shift+P')
    await box(page).fill('go to branch')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('dialog', { name: 'Go to branch' })).toBeVisible()
    await page.keyboard.press('Escape')
    expect((await calls(page, 'CheckoutBranch')).length).toBe(0)
  })
})
