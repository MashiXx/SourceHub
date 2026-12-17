// Accessibility flows (dev mock): file status in option names, Tab out of popup menus (real DOM
// focus), diff side labels / change counts / simplified-diff notice, and the window's Tab order.
import { expect, test, type Locator, type Page } from '@playwright/test'
import { dockPanel, open, sidebarNav, tapAlt } from './helpers'

/** Role + accessible name (aria-label, labelledby, <label>, text) of the focused element. */
function describeActive(page: Page) {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null
    if (!el || el === document.body) return 'body'
    const role = el.getAttribute('role') || el.tagName.toLowerCase()
    const by = el.getAttribute('aria-labelledby')
    const label = (el as HTMLInputElement).labels?.[0]?.textContent
    const name = el.getAttribute('aria-label') || (by && document.getElementById(by)?.textContent) || label || el.textContent || el.getAttribute('title') || ''
    return `${role}:${name.trim().replace(/\s+/g, ' ').slice(0, 48)}`
  })
}

async function press(page: Page, key: string) {
  await page.keyboard.press(key)
  return describeActive(page)
}

/** A stable identity for the focused element (tags it), independent of its changing label. */
function activeKey(page: Page) {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null
    if (!el || el === document.body) return 'body'
    if (!el.dataset.e2eKey) el.dataset.e2eKey = String(((window as any).__e2eKeys = ((window as any).__e2eKeys || 0) + 1))
    return el.tagName + '#' + el.dataset.e2eKey
  })
}
async function pressKey(page: Page, key: string) {
  await page.keyboard.press(key)
  return activeKey(page)
}

const unstaged = (page: Page) => page.getByRole('listbox', { name: 'Changes', exact: true })

async function selectAppGo(page: Page) {
  await unstaged(page).getByRole('option', { name: /^app\.go,/ }).click()
  await expect(page.locator('.cm-editor').first()).toBeVisible()
}

test.describe('file status is part of the option name', () => {
  test('working-tree lists: name, status, folder', async ({ page }) => {
    await open(page)
    const list = unstaged(page)
    await expect(list.getByRole('option', { name: 'app.go, modified, in internal/app', exact: true })).toBeVisible()
    await expect(list.getByRole('option', { name: 'tệp mới.txt, untracked, in thư mục', exact: true })).toBeVisible()
    await expect(list.getByRole('option', { name: 'go.sum, modified', exact: true })).toBeVisible()
    const staged = page.getByRole('listbox', { name: 'Changes', exact: true })
    await expect(staged.getByRole('option', { name: 'dev-mock.ts, added, in frontend/src', exact: true })).toBeVisible()
    // The active descendant points at a real option.
    await list.focus()
    await page.keyboard.press('ArrowDown')
    const ad = await list.getAttribute('aria-activedescendant')
    await expect(page.locator(`[id="${ad}"]`)).toHaveAttribute('aria-selected', 'true')
  })

  test('conflicted files say so', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(page.getByRole('option', { name: 'config.h, conflicted, in src', exact: true })).toBeVisible()
  })

  test('commit detail file list', async ({ page }) => {
    await open(page)
    await sidebarNav(page, 'History').click()
    const history = page.getByRole('listbox', { name: 'Commit history' })
    await history.getByRole('option').first().click()
    // The commit's files (the changes list, in its own panel, lists app.go too).
    const panel = dockPanel(page, 'History')
    await expect(panel.getByRole('option', { name: 'dev-mock.ts, added, in frontend/src', exact: true })).toBeVisible()
    await expect(panel.getByRole('option', { name: 'app.go, modified, in internal/app', exact: true })).toBeVisible()
  })

  test('history option ids are repo-specific and resolve', async ({ page }) => {
    await open(page)
    await sidebarNav(page, 'History').click()
    const history = page.getByRole('listbox', { name: 'Commit history' })
    await expect(history.getByRole('option').first()).toBeVisible()
    const ids = await history.getByRole('option').evaluateAll((els) => els.map((e) => e.id))
    for (const id of ids) expect(id).toMatch(/^commit-[A-Za-z0-9_-]+-[0-9a-f]{8}-[A-Za-z0-9_-]+$/)
    expect(new Set(ids).size).toBe(ids.length)
    await history.focus()
    await page.keyboard.press('ArrowDown')
    const ad = await history.getAttribute('aria-activedescendant')
    await expect(page.locator(`[id="${ad}"]`)).toHaveAttribute('aria-selected', 'true')
  })
})

test.describe('Tab out of popup menus moves focus to the adjacent control', () => {
  /** What Tab / Shift+Tab reach from `trigger` when no menu is open. */
  async function neighbours(page: Page, trigger: Locator) {
    await trigger.focus()
    const next = await pressKey(page, 'Tab')
    await trigger.focus()
    const prev = await pressKey(page, 'Shift+Tab')
    expect(next).not.toBe('body')
    return { next, prev }
  }

  test('toolbar split-button menu (Pull options)', async ({ page }) => {
    await open(page)
    const chev = page.getByRole('button', { name: 'Pull options' })
    const { next, prev } = await neighbours(page, chev)
    for (const [key, want] of [['Tab', next], ['Shift+Tab', prev]] as const) {
      await chev.focus()
      await page.keyboard.press('Enter')
      const menu = page.getByRole('menu', { name: 'Pull options' })
      await expect(menu).toBeVisible()
      await expect.poll(() => describeActive(page)).toMatch(/^menuitem/)
      expect(await pressKey(page, key)).toBe(want)
      await expect(menu).toBeHidden()
      expect(await activeKey(page)).toBe(want) // still there after the menu is gone
    }
  })

  test('theme menu', async ({ page }) => {
    await open(page)
    await expect(page.getByRole('tab').first()).toBeVisible() // the tabs are the control after Theme: measure with them in place
    const btn = page.getByRole('button', { name: 'Theme' }).first()
    const { next, prev } = await neighbours(page, btn)
    for (const [key, want] of [['Tab', next], ['Shift+Tab', prev]] as const) {
      await btn.focus()
      await page.keyboard.press('Enter')
      await expect(page.getByRole('menu')).toBeVisible()
      await expect.poll(() => describeActive(page)).toMatch(/^menuitem/)
      expect(await pressKey(page, key)).toBe(want)
      await expect(page.getByRole('menu')).toBeHidden()
      expect(await activeKey(page)).toBe(want)
    }
  })

  test('file list context menu (Shift+F10)', async ({ page }) => {
    await open(page)
    const list = unstaged(page)
    const { next, prev } = await neighbours(page, list)
    expect(next).not.toBe('body')
    for (const [key, want] of [['Tab', next], ['Shift+Tab', prev]] as const) {
      await list.focus()
      await page.keyboard.press('Shift+F10')
      const menu = page.getByRole('menu', { name: 'Changes', exact: true })
      await expect(menu).toBeVisible()
      await expect.poll(() => describeActive(page)).toMatch(/^menuitem/)
      expect(await pressKey(page, key)).toBe(want)
      await expect(menu).toBeHidden()
      expect(await activeKey(page)).toBe(want)
    }
  })

  test('menu bar dropdown', async ({ page }) => {
    await open(page)
    const msg = page.getByRole('textbox', { name: 'Commit message' })
    // Tab from the bar itself (no menu open) reaches the first control after the bar.
    await msg.focus()
    await page.keyboard.press('F10')
    await expect.poll(() => activeIs(page, 'File')).toBe(true)
    const next = await pressKey(page, 'Tab')
    expect(await describeActive(page)).not.toMatch(/^menuitem/)
    // Tab from an open dropdown goes to the same place, not back to the commit message.
    await msg.focus()
    await page.keyboard.press('Alt+KeyV')
    await expect(page.getByRole('menu').first()).toBeVisible()
    expect(await pressKey(page, 'Tab')).toBe(next)
    await expect(page.getByRole('menu')).toHaveCount(0)
    // Nothing precedes the menu bar: Shift+Tab closes and returns to where the user was.
    await msg.focus()
    await tapAlt(page)
    await page.keyboard.press('ArrowDown')
    await expect(page.getByRole('menu').first()).toBeVisible()
    await page.keyboard.press('Shift+Tab')
    await expect(page.getByRole('menu')).toHaveCount(0)
    await expect(msg).toBeFocused()
  })
})

function activeIs(page: Page, name: string) {
  return page.evaluate((name) => document.activeElement?.textContent?.trim() === name, name)
}

test.describe('diff accessibility', () => {
  test('sides are labelled and the change counts describe them', async ({ page }) => {
    await open(page)
    await selectAppGo(page)
    const before = dockPanel(page, 'Diff').getByRole('textbox', { name: 'Before: app.go' })
    const after = dockPanel(page, 'Diff').getByRole('textbox', { name: 'After: app.go' })
    await expect(before).toBeVisible()
    await expect(after).toBeVisible()
    await expect(after).toHaveAccessibleDescription(/^\d+ additions?, \d+ deletions?$/)
    await expect(dockPanel(page, 'Diff').locator('.diff-sides')).toContainText('Before')
    await expect(dockPanel(page, 'Diff').locator('.diff-sides')).toContainText('After')
    await expect(dockPanel(page, 'Diff').locator('.diff-notice')).toHaveCount(0)
    await dockPanel(page, 'Diff').getByRole('button', { name: 'Unified' }).click()
    const unified = dockPanel(page, 'Diff').getByRole('textbox', { name: 'Unified diff: app.go' })
    await expect(unified).toBeVisible()
    await expect(unified).toHaveAccessibleDescription(/additions?, .*deletions?/)
    await expect(dockPanel(page, 'Diff').locator('.diff-sides')).toHaveCount(0)
    await dockPanel(page, 'Diff').getByRole('button', { name: 'Side by side' }).click()
  })

  test('a simplified (coarse) diff is disclosed', async ({ page }) => {
    await open(page)
    await page.evaluate(() => {
      const make = (p: string) => Array.from({ length: 6000 }, (_, i) => `${p}${i} ${(i * 7919) % 104729}`).join('\n') + '\n'
      ;(window as any).go.app.App.FileDiff = (_id: string, r: any) =>
        new Promise((res) => setTimeout(() => res({ path: r.path, old: make('old'), new: make('new'), binary: false, tooLarge: false }), 30))
    })
    await selectAppGo(page)
    const notice = dockPanel(page, 'Diff').locator('.diff-notice')
    await expect(notice).toHaveText('Simplified diff — file too large or too different for a precise comparison')
    await expect(dockPanel(page, 'Diff').getByRole('textbox', { name: 'After: app.go' })).toHaveAccessibleDescription(/6000 additions, 6000 deletions Simplified diff/)
  })
})

test('Tab order: menu bar → tabs → toolbar → sidebar → lists → commit box → diff, no traps', async ({ page }) => {
  await open(page)
  await selectAppGo(page)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  const seq: string[] = []
  const keys: string[] = []
  for (let i = 0; i < 80; i++) {
    const d = await press(page, 'Tab')
    const k = await activeKey(page)
    if (k === keys[0]) break // wrapped around
    seq.push(d)
    keys.push(k)
  }
  // Start the cycle at the menu bar (the window's first stop).
  const start = Math.max(0, seq.findIndex((s) => /^menuitem:File$/.test(s)))
  seq.push(...seq.splice(0, start))
  keys.push(...keys.splice(0, start))
  console.log('Tab order:\n' + seq.join('\n'))
  const at = (re: RegExp) => {
    const i = seq.findIndex((s) => re.test(s))
    expect(i, `${re} reachable by Tab`).toBeGreaterThanOrEqual(0)
    return i
  }
  const order = [
    at(/^menuitem:File$/),
    at(/^button:Theme$/),
    at(/^tab:SourceHub/),
    at(/^button:Fetch$/),
    at(/^button:Merge…$/),
    at(/^button:Local Changes/),
    at(/^button:History$/),
    at(/^listbox:Changes$/),
    at(/^textarea:Commit message$/),
    at(/^button:Side by side$/),
    at(/^textbox:Before: app\.go$/),
    at(/^textbox:After: app\.go$/),
  ]
  expect([...order].sort((a, b) => a - b)).toEqual(order)
  // Every stop has a name and is visited once per cycle (nothing traps focus).
  const stops = seq.filter((s) => s !== 'body')
  // Cycle detection relied on the first stop recurring.
  expect(stops.length).toBeLessThan(79)
  for (const s of stops) expect(s, 'named tab stop').toMatch(/^[^:]+:.+/)
  expect(new Set(keys).size).toBe(keys.length)
  // Shift+Tab walks the same stops backwards.
  const back: string[] = []
  await page.getByRole('menuitem', { name: 'File' }).focus()
  for (let i = 0; i < stops.length + 2 && back.length < stops.length - 1; i++) {
    const d = await press(page, 'Shift+Tab')
    if (d !== 'body') back.push(d)
  }
  expect(back).toEqual([...stops].slice(1).reverse())
})
