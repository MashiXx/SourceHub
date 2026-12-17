import { expect, test } from '@playwright/test'
import { open } from './helpers'

test('nothing of the hidden dock shows through the welcome screen', async ({ page }) => {
  await open(page, 'welcome')
  await expect(page.locator('[data-welcome-area]')).toBeVisible()
  await expect(page.locator('.dv-view').first()).toBeAttached()
  // The workspace is `invisible` while no repo is open; a descendant forcing visibility:visible
  // (e.g. Tailwind's `.visible` matching dockview's runtime class) would draw over the welcome screen.
  const leaked = await page.evaluate(() =>
    [...document.querySelectorAll('[role="tabpanel"][aria-hidden="true"] *')]
      .filter((e) => getComputedStyle(e).visibility !== 'hidden')
      .map((e) => `${e.tagName}.${[...e.classList].join('.')}`),
  )
  expect(leaked).toEqual([])
})
