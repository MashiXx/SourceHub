// Dock layout (dockview): drag and drop of panel tabs, persistence across a reload, the Classic
// fallback for a malformed stored layout, and F6 focus cycling (spec §5.4).
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const tab = (page: Page, name: string) => page.locator('.dv-tab', { has: page.locator('.sh-dock-tab', { hasText: new RegExp(`^${name}$`) }) })
/** Panel ids per group, in grid order. */
const groups = (page: Page) =>
  page.evaluate(() =>
    [...document.querySelectorAll('.dv-groupview')].map((g) => [...g.querySelectorAll('.dv-tab')].map((t) => t.getAttribute('data-tab-panel-id') ?? (t as HTMLElement).dataset.tabPanelId)),
  )
const groupOf = (page: Page, id: string) => page.locator('.dv-groupview', { has: page.locator(`[data-tab-panel-id="${id}"]`) })
const saves = (page: Page) => page.evaluate(() => (window as any).__mock?.layoutSaves ?? 0)

async function waitClassic(page: Page) {
  await expect(tab(page, 'Changes')).toBeVisible()
  await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff', 'history']])
  // The panels' views are mounted (they mount once on screen).
  await expect(page.getByRole('listbox', { name: 'Unstaged files', exact: true })).toBeVisible()
  await expect(page.getByRole('navigation').getByRole('button', { name: /Local Changes/ })).toBeVisible()
}

/** Drags a tab onto a point of another panel's group (fractions of its box). */
async function dragTabTo(page: Page, name: string, targetId: string, fx: number, fy: number) {
  const src = await tab(page, name).boundingBox()
  const dst = await groupOf(page, targetId).locator('.dv-content-container').boundingBox()
  if (!src || !dst) throw new Error('no box')
  await page.mouse.move(src.x + src.width / 2, src.y + src.height / 2)
  await page.mouse.down()
  const x = dst.x + dst.width * fx
  const y = dst.y + dst.height * fy
  for (let i = 1; i <= 8; i++) await page.mouse.move(src.x + ((x - src.x) * i) / 8, src.y + ((y - src.y) * i) / 8)
  await page.waitForTimeout(150)
  await page.mouse.move(x, y)
  await page.mouse.up()
}

test.describe('dock layout', () => {
  test('drag panel tab to right edge splits', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await dragTabTo(page, 'History', 'changes', 0.95, 0.5)
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
    // The new group sits to the right of the changes list.
    const a = await groupOf(page, 'changes').boundingBox()
    const b = await groupOf(page, 'history').boundingBox()
    expect(b!.x).toBeGreaterThan(a!.x + a!.width - 2)
  })

  test('drop in centre stacks as tab', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await dragTabTo(page, 'Navigation', 'changes', 0.5, 0.5)
    await expect.poll(() => groups(page)).toEqual([['changes', 'sidebar'], ['diff', 'history']])
    await expect(page.getByRole('navigation').getByRole('button', { name: /Local Changes/ })).toBeVisible()
  })

  test('layout persists after reload', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const before = await saves(page)
    await dragTabTo(page, 'History', 'changes', 0.95, 0.5)
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
    await expect.poll(() => saves(page)).toBeGreaterThan(before)
    await page.waitForTimeout(600) // the last debounced save
    await page.reload()
    await expect(tab(page, 'Changes')).toBeVisible()
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
    // A hidden panel stays hidden: ✕ on the tab, reload.
    await tab(page, 'History').hover()
    await tab(page, 'History').locator('.sh-dock-tab-close').click()
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff']])
    await page.waitForTimeout(700)
    await page.reload()
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff']])
    // …and the History view brings it back where it was.
    await page.keyboard.press('Control+2')
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
  })

  test('malformed saved layout falls back to classic with notice', async ({ page }) => {
    const errors = await open(page, 'layout=broken')
    await waitClassic(page)
    await expect(page.getByText('The saved layout could not be used')).toBeVisible()
    await expect(page.getByRole('listbox', { name: 'Unstaged files', exact: true })).toBeVisible()
    expect(errors).toEqual([])
  })

  test('F6 cycles focus through panels', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const focusedPanel = () => page.evaluate(() => document.activeElement?.closest('[data-dock-panel]')?.getAttribute('data-dock-panel') ?? null)
    await page.keyboard.press('F6')
    await expect.poll(focusedPanel).toBe('sidebar')
    await page.keyboard.press('F6')
    await expect.poll(focusedPanel).toBe('changes')
    await page.keyboard.press('F6')
    await expect.poll(focusedPanel).toBe('diff')
    await page.keyboard.press('F6')
    await expect.poll(focusedPanel).toBe('sidebar') // wraps
    await page.keyboard.press('Shift+F6')
    await expect.poll(focusedPanel).toBe('diff')
    // Blocked while a dialog is open, like every global shortcut.
    await page.keyboard.press('Control+Shift+P')
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('F6')
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await focusedPanel()).toBeNull()
  })
})
