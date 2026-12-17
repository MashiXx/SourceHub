// Dock layout (dockview): drag and drop of panel tabs, persistence across a reload, the Classic
// fallback for a malformed stored layout, and F6 focus cycling (spec §5.4).
import { expect, test, type Page } from '@playwright/test'
import { open, sidebarNav } from './helpers'
import { PRESETS } from '../src/lib/dock/layouts'

const tab = (page: Page, name: string) => page.locator('.dv-tab', { has: page.locator('.sh-dock-tab', { hasText: new RegExp(`^${name}$`) }) })
/** Panel ids per group, in grid order. */
const groups = (page: Page) =>
  page.evaluate(() =>
    [...document.querySelectorAll('.dv-groupview')].map((g) => [...g.querySelectorAll('.dv-tab')].map((t) => t.getAttribute('data-tab-panel-id') ?? (t as HTMLElement).dataset.tabPanelId)),
  )
const groupOf = (page: Page, id: string) => page.locator('.dv-groupview', { has: page.locator(`[data-tab-panel-id="${id}"]`) })
const box = async (l: ReturnType<Page['locator']>) => (await l.boundingBox())!
const dockBox = (page: Page) => box(page.locator('main.dock-host'))
const saves = (page: Page) => page.evaluate(() => (window as any).__mock?.layoutSaves ?? 0)

async function waitClassic(page: Page) {
  await expect(tab(page, 'Changes')).toBeVisible()
  await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
  // The panels' views are mounted (they mount once on screen).
  await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toBeVisible()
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
    await expect.poll(() => groups(page)).toEqual([['changes', 'sidebar'], ['diff'], ['history']])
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
    await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toBeVisible()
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
    await expect.poll(focusedPanel).toBe('history')
    await page.keyboard.press('F6')
    await expect.poll(focusedPanel).toBe('sidebar') // wraps
    await page.keyboard.press('Shift+F6')
    await expect.poll(focusedPanel).toBe('history')
    // Blocked while a dialog is open, like every global shortcut.
    await page.keyboard.press('Control+Shift+P')
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('F6')
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await focusedPanel()).toBeNull()
  })

  test('console toggled three times spans the whole dock (Classic and SmartSVN)', async ({ page }) => {
    for (const query of ['', 'layout=' + encodeURIComponent(JSON.stringify(PRESETS.smartsvn({ width: 1280, height: 640 })))]) {
      await open(page, query)
      if (!query) await waitClassic(page)
      else await expect(tab(page, 'Console')).toBeVisible()
      // Classic starts without the console (shown, hidden, shown); SmartSVN with it (one more).
      for (let i = 0; i < (query ? 4 : 3); i++) {
        const shown = await tab(page, 'Console').isVisible()
        await page.keyboard.press('Control+Shift+Y')
        await expect(tab(page, 'Console')).toBeVisible({ visible: !shown })
      }
      await expect(tab(page, 'Console')).toBeVisible()
      const d = await dockBox(page)
      await expect.poll(async () => Math.abs((await box(groupOf(page, 'console'))).width - d.width)).toBeLessThan(4)
      // …and it is under everything else.
      const c = await box(groupOf(page, 'console'))
      expect(c.y + c.height).toBeGreaterThan(d.y + d.height - 4)
    }
  })

  test('Delete on a focused tab hides the panel in place; Backspace does nothing', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await tab(page, 'Changes').focus()
    await page.keyboard.press('Backspace')
    await page.waitForTimeout(200)
    expect(await groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
    await tab(page, 'History').focus()
    await page.keyboard.press('Delete')
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff']])
    // It comes back at its spot (a tab of the diff group).
    await page.keyboard.press('Control+2')
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
    // A panel alone in its group keeps its side too.
    await tab(page, 'Changes').focus()
    await page.keyboard.press('Delete')
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['diff'], ['history']])
    await page.keyboard.press('Control+1')
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
  })

  test('Classic: History and Diff stay side by side; a file picked in the changes list keeps both', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await page.keyboard.press('Control+2')
    await expect(page.locator('[data-dock-panel="history"]')).toBeVisible()
    await expect(page.locator('[data-dock-panel="diff"]')).toBeVisible()
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option').first().click()
    await expect(page.locator('[data-dock-panel="diff"]')).toBeVisible()
    await expect(page.locator('[data-dock-panel="history"]')).toBeVisible()
  })

  test('Classic: picking History keeps the Diff on screen', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /app\.go/ }).first().click()
    await sidebarNav(page, 'History').click()
    await expect(page.locator('[data-dock-panel="diff"] .cm-editor').first()).toBeVisible()
    await expect(page.getByRole('listbox', { name: 'Commit history' })).toBeVisible()
  })

  test('double-click on a tab maximizes its group; again or Esc restores', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const d = await dockBox(page)
    const historyWidth = async () => (await box(groupOf(page, 'history'))).width
    await tab(page, 'History').dblclick()
    await expect(page.locator('[data-dock-panel="history"]')).toBeVisible()
    await expect.poll(async () => Math.abs((await historyWidth()) - d.width)).toBeLessThan(4)
    await expect(groupOf(page, 'changes')).toBeHidden()
    await tab(page, 'History').dblclick()
    await expect.poll(historyWidth).toBeLessThan(d.width - 300)
    await expect(groupOf(page, 'changes')).toBeVisible()
    // Esc inside the dock restores too.
    await tab(page, 'History').dblclick()
    await expect.poll(async () => Math.abs((await historyWidth()) - d.width)).toBeLessThan(4)
    await page.keyboard.press('Escape')
    await expect.poll(historyWidth).toBeLessThan(d.width - 300)
  })

  test('Esc in a panel field keeps the group maximized; Esc on the dock chrome restores', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    await page.keyboard.press('Control+Shift+Y')
    await expect(tab(page, 'Console')).toBeVisible()
    const d = await dockBox(page)
    const consoleWidth = async () => (await box(groupOf(page, 'console'))).width
    await tab(page, 'Console').dblclick()
    await expect.poll(async () => Math.abs((await consoleWidth()) - d.width)).toBeLessThan(4)
    const search = page.locator('[data-dock-panel="console"]').getByRole('searchbox', { name: 'Search the console' })
    await search.fill('abc')
    await search.press('Escape')
    await page.waitForTimeout(150)
    await expect(groupOf(page, 'changes')).toBeHidden()
    expect(Math.abs((await consoleWidth()) - d.width)).toBeLessThan(4)
    // From the tab (dock chrome) Esc restores.
    await tab(page, 'Console').focus()
    await page.keyboard.press('Escape')
    await expect(groupOf(page, 'changes')).toBeVisible()
  })

  test('a corrupt layouts file is reported once', async ({ page }) => {
    await open(page, 'layoutsbackup')
    await waitClassic(page)
    await expect(page.getByText('The layouts file was damaged')).toBeVisible()
    await expect(page.getByText('layouts.json.corrupt-20261216.bak')).toBeVisible()
  })

  test('lock layout: panels resize but cannot be moved or closed; the lock survives a reload', async ({ page }) => {
    await open(page)
    await waitClassic(page)
    const lock = page.locator('.statusbar').getByRole('button', { name: 'Lock Layout' })
    await expect(lock).toHaveAttribute('aria-pressed', 'false')
    await lock.click()
    await expect(lock).toHaveAttribute('aria-pressed', 'true')
    // No drag: the tab stays where it was.
    await dragTabTo(page, 'History', 'changes', 0.95, 0.5)
    await page.waitForTimeout(200)
    expect(await groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
    // No ✕, and Delete on a tab does nothing.
    await tab(page, 'History').hover()
    await expect(tab(page, 'History').locator('.sh-dock-tab-close')).toBeHidden()
    await tab(page, 'History').focus()
    await page.keyboard.press('Delete')
    await page.waitForTimeout(200)
    expect(await groups(page)).toEqual([['sidebar'], ['changes'], ['diff'], ['history']])
    // The sash between the sidebar and the changes list still resizes.
    const before = (await box(groupOf(page, 'sidebar'))).width
    const sash = page.locator('.dv-sash').first()
    const s = await box(sash)
    await page.mouse.move(s.x + s.width / 2, s.y + s.height / 2)
    await page.mouse.down()
    await page.mouse.move(s.x + s.width / 2 + 60, s.y + s.height / 2, { steps: 6 })
    await page.mouse.up()
    await expect.poll(async () => (await box(groupOf(page, 'sidebar'))).width).toBeGreaterThan(before + 30)
    // Still locked after a reload; unlocking brings dragging and ✕ back.
    await page.reload()
    await waitClassic(page)
    await expect(lock).toHaveAttribute('aria-pressed', 'true')
    await expect(page.locator('main.dock-host')).toHaveClass(/dock-locked/)
    await lock.click()
    await expect(page.locator('main.dock-host')).not.toHaveClass(/dock-locked/)
    await dragTabTo(page, 'History', 'changes', 0.95, 0.5)
    await expect.poll(() => groups(page)).toEqual([['sidebar'], ['changes'], ['history'], ['diff']])
  })
})
