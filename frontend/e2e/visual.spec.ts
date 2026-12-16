// Visual baselines: 9 key scenes × 2 themes, compared with Playwright's pixel diff
// (maxDiffPixelRatio 1 %, per-pixel threshold 0.2 — see playwright.config.ts).
// Baselines live in e2e/baselines/; refresh them deliberately with `npm run e2e:update`
// after an intended visual change, and review the PNG diff in the commit.
import { expect, test, type Page } from '@playwright/test'
import { open, sidebarNav } from './helpers'

type Scene = { name: string; query?: string; steps?: (page: Page) => Promise<void> }

const scenes: Scene[] = [
  { name: 'welcome', query: 'welcome' },
  {
    name: 'changes-diff',
    steps: async (page) => {
      await page.getByRole('listbox', { name: 'Unstaged files', exact: true }).getByRole('option', { name: /app\.go/ }).click()
      await expect(page.locator('.cm-editor').first()).toBeVisible()
    },
  },
  {
    name: 'history',
    steps: async (page) => {
      await sidebarNav(page, 'History').click()
      await expect(page.getByRole('listbox', { name: 'Commit history' }).getByRole('option').first()).toBeVisible()
      await expect(page.locator('.cm-editor').first()).toBeVisible()
    },
  },
  {
    name: 'menu-view',
    steps: async (page) => {
      await page.getByRole('menuitem', { name: 'View' }).click()
      await page.getByRole('menuitem', { name: /^Theme/ }).hover()
      await expect(page.getByRole('menuitemradio', { name: /^Light/ })).toBeVisible()
    },
  },
  {
    name: 'dialog-about',
    steps: async (page) => {
      await page.getByRole('menuitem', { name: 'Help' }).click()
      await page.getByRole('menuitem', { name: /About SourceHub/ }).click()
      await expect(page.getByRole('dialog')).toBeVisible()
    },
  },
  // The three layout presets (View ▸ Layout), applied from the menu at the window's dock size.
  ...([
    ['classic', 'Classic'],
    ['smartsvn', 'SmartSVN Style'],
    ['focusdiff', 'Focus on Diff'],
  ] as const).map(([name, item]): Scene => ({
    name: `layout-${name}`,
    steps: async (page) => {
      await expect(page.getByRole('listbox', { name: 'Unstaged files', exact: true })).toBeVisible()
      await page.getByRole('menuitem', { name: 'View', exact: true }).click()
      await page.getByRole('menuitem', { name: 'Layout', exact: true }).hover()
      await page.getByRole('menu', { name: 'Layout', exact: true }).getByRole('menuitemradio', { name: item, exact: true }).click()
      await expect(page.getByRole('menu')).toHaveCount(0)
      await expect(page.locator('[data-dock-panel="diff"]')).toBeVisible()
      if (name === 'smartsvn') await expect(page.getByRole('grid', { name: 'Files in folder' })).toBeVisible()
      await page.mouse.move(0, 0)
    },
  })),
  {
    name: 'svn-changes',
    steps: async (page) => {
      await page.getByRole('tab', { name: /legacy-svn/ }).click()
      await expect(page.getByRole('button', { name: /Update/ }).first()).toBeVisible()
    },
  },
]

for (const theme of ['dark', 'light'] as const) {
  test.describe(`visual ${theme}`, () => {
    for (const s of scenes) {
      test(`${s.name}-${theme}`, async ({ page }) => {
        await open(page, [s.query, `theme=${theme}`].filter(Boolean).join('&'))
        await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
        await page.evaluate(() => document.fonts.ready)
        if (s.steps) await s.steps(page)
        await page.waitForTimeout(400) // let transitions and async highlighting settle
        await expect(page).toHaveScreenshot(`${s.name}-${theme}.png`, { fullPage: true })
      })
    }
  })
}
