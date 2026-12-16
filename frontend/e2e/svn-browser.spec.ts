// SVN repository browser and revision graph against the dev mock (SVNList / SVNCat / SVNRevisionGraph).
// Calls are recorded in window.__mock.svnCalls.
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const R = 'https://svn.example.com/repo'
const svnCalls = (page: Page, kind: string) =>
  page.evaluate((k) => ((window as any).__mock.svnCalls as any[]).filter((c) => c.kind === k), kind)

async function openSvn(page: Page, query = '') {
  const errors = await open(page, query, { clock: false })
  await page.getByRole('tab', { name: /legacy-svn/ }).click()
  await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
  return errors
}

const item = (page: Page, name: string | RegExp) => page.getByRole('treeitem', { name })

async function openBrowser(page: Page, query = '') {
  const errors = await openSvn(page, query)
  await page.getByRole('button', { name: 'Repo browser' }).click()
  await expect(page.locator('[data-repo-browser]')).toBeVisible()
  await expect(item(page, /^trunk/)).toBeVisible()
  return errors
}

test.describe('repository browser', () => {
  test('lists the root, loads one folder per expand and previews a file', async ({ page }) => {
    const errors = await openBrowser(page)
    // Only the root was listed so far; branches/tags are not read before they are expanded.
    expect((await svnCalls(page, 'list')).map((c) => c.url)).toEqual([R])
    await item(page, /^trunk/).click()
    await expect(item(page, /^src/)).toBeVisible()
    expect((await svnCalls(page, 'list')).map((c) => c.url)).toEqual([R, `${R}/trunk`])
    await item(page, /^src/).click()
    await item(page, /^main\.c/).click()
    const preview = page.locator('[data-browser-preview]')
    await expect(preview.getByText('puts("hello")')).toBeVisible()
    await expect(preview).toContainText('/trunk/src/main.c')
    const cat = await svnCalls(page, 'cat')
    expect(cat).toHaveLength(1)
    expect(cat[0]).toMatchObject({ url: `${R}/trunk/src/main.c`, rev: '' })
    // Collapse and re-expand uses the loaded listing (no second request).
    await item(page, /^src/).click()
    await expect(item(page, /^main\.c/)).toBeHidden()
    await item(page, /^src/).click()
    await expect(item(page, /^main\.c/)).toBeVisible()
    expect((await svnCalls(page, 'list')).filter((c) => c.url.endsWith('/src'))).toHaveLength(1)
    expect(errors).toEqual([])
  })

  test('large, binary and image files and empty folders show their own state', async ({ page }) => {
    await openBrowser(page)
    await item(page, /^trunk/).click()
    const preview = page.locator('[data-browser-preview]')
    await item(page, /^big\.bin/).click()
    await expect(preview).toContainText('too large')
    await item(page, /^data\.bin/).click()
    await expect(preview).toContainText('Binary file')
    await item(page, /^logo\.png/).click()
    await expect(preview.locator('img').first()).toBeVisible()
    await item(page, /^empty/).click()
    await expect(page.getByText('Empty folder')).toBeVisible()
  })

  test('keyboard: arrows move, Right expands, Left collapses', async ({ page }) => {
    await openBrowser(page)
    const tree = page.getByRole('tree', { name: 'Repository folder tree' })
    await tree.focus()
    await page.keyboard.press('ArrowDown') // root
    await page.keyboard.press('ArrowDown') // branches
    await page.keyboard.press('ArrowDown') // tags
    await page.keyboard.press('ArrowDown') // trunk
    await page.keyboard.press('ArrowRight')
    await expect(item(page, /^trunk/)).toHaveAttribute('aria-expanded', 'true')
    await expect(item(page, /^docs/)).toBeVisible()
    await page.keyboard.press('ArrowLeft')
    await expect(item(page, /^docs/)).toBeHidden()
  })

  test('another revision relists the open folders; a bad revision is refused', async ({ page }) => {
    await openBrowser(page)
    await item(page, /^trunk/).click()
    await expect(item(page, /^src/)).toBeVisible()
    const rev = page.getByRole('textbox', { name: 'Revision' })
    await rev.fill('abc')
    await page.getByRole('button', { name: 'Go' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'HEAD or a revision' })).toBeVisible()
    const before = (await svnCalls(page, 'list')).length
    await rev.fill('r1200')
    await page.getByRole('button', { name: 'Go' }).click()
    await expect.poll(async () => (await svnCalls(page, 'list')).filter((c) => c.rev === '1200').length).toBe(2) // root + trunk
    expect((await svnCalls(page, 'list')).length).toBe(before + 2)
  })

  test('a failed folder shows an error with Retry', async ({ page }) => {
    const errors = await openBrowser(page, 'browserfail')
    await item(page, /^trunk/).click()
    await item(page, /^docs/).click()
    await expect(page.getByRole('alert').filter({ hasText: 'E170013' })).toBeVisible()
    await page.evaluate(() => ((window as any).__mock.browserOk = true))
    await page.getByRole('button', { name: 'Retry' }).click()
    await expect(item(page, /^guide\.md/)).toBeVisible()
    expect(errors).toEqual([])
  })

  test('context menu: branch from here, checkout here, copy URL, show log', async ({ page }) => {
    await openBrowser(page)
    await item(page, /^trunk/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Create branch from here…' }).click()
    const dlg = page.getByRole('dialog', { name: 'New branch (SVN)' })
    await expect(dlg.getByTestId('svn-copy-source')).toHaveText(`${R}/trunk`)
    await dlg.getByRole('textbox', { name: /branch name/i }).fill('from browser')
    await dlg.getByRole('checkbox', { name: /Switch the working copy/ }).uncheck()
    await dlg.getByRole('button', { name: 'Create branch' }).click()
    await expect(dlg).toBeHidden()
    expect(await svnCalls(page, 'copy')).toMatchObject([{ src: `${R}/trunk`, dst: `${R}/branches/from%20browser` }])

    // At a chosen revision the source is pegged.
    await page.getByRole('textbox', { name: 'Revision' }).fill('1200')
    await page.getByRole('button', { name: 'Go' }).click()
    await item(page, /^trunk/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Create tag from here…' }).click()
    const tag = page.getByRole('dialog', { name: 'New tag (SVN)' })
    await expect(tag.getByTestId('svn-copy-source')).toHaveText(`${R}/trunk@1200`)
    await page.keyboard.press('Escape')
    await expect(tag).toBeHidden()

    await item(page, /^trunk/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Check out from here…' }).click()
    const co = page.getByRole('dialog', { name: 'Checkout from SVN' })
    await expect(co.getByRole('textbox', { name: 'Repository URL' })).toHaveValue(`${R}/trunk`)
    await page.keyboard.press('Escape')

    await item(page, /^trunk/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Show log (last changed revision)' }).click()
    // Opens the revision itself for the entry's URL (not through the working copy's History).
    const info = page.getByRole('dialog', { name: /^Revision r/ })
    await expect(info.locator('[data-revinfo-paths] li')).toHaveCount(2)
    await expect(info.locator('li[data-in-selection="false"]')).toHaveCount(1)
    // Global shortcuts must not act behind the dialog (Ctrl+W would close the tab).
    await page.keyboard.press('Control+w')
    await expect(info).toBeVisible()
    await expect(page.locator('[data-repo-browser]')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(info).toBeHidden()
    await expect(page.locator('[data-repo-browser]')).toBeVisible()
  })
})

test.describe('revision graph', () => {
  async function openGraph(page: Page, query = '') {
    const errors = await openSvn(page, query)
    await page.getByRole('button', { name: 'Revision graph' }).click()
    await expect(page.locator('[data-rev-graph]')).toBeVisible()
    return errors
  }

  test('draws lanes, copies and merges; a node opens its revision details', async ({ page }) => {
    const errors = await openGraph(page)
    const g = page.locator('[data-rev-graph]')
    await expect(g.locator('g[data-kind="merge"]')).toHaveCount(1)
    await expect(g.locator('g[data-kind="copy"]')).toHaveCount(3)
    await expect(g.locator('[data-edge="merge"]')).toHaveCount(1)
    await expect(g.locator('text.lane-label', { hasText: 'tags/v1.0' })).toBeVisible()
    await expect(g).toContainText('Read 500 revisions')
    await expect(g).toContainText('older revisions were not read')
    const merge = g.locator('g[data-kind="merge"]')
    await expect(merge).toHaveAttribute('aria-label', /r1250 — Merge — trunk — from feature-x/)
    await merge.focus()
    await page.keyboard.press('Enter')
    const info = page.getByRole('dialog', { name: 'Revision r1250' })
    await expect(info).toContainText('Path being viewed: /trunk')
    await expect(info.locator('[data-revinfo-paths] li').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(g).toBeVisible()
    expect(errors).toEqual([])
  })

  test('raising the limit reloads; a failure shows Retry', async ({ page }) => {
    const errors = await openGraph(page, 'graphfail')
    await expect(page.locator('[data-graph-error]')).toContainText('E175002')
    await page.getByRole('button', { name: 'Retry' }).click()
    await expect(page.locator('g[data-kind="merge"]')).toHaveCount(1)
    await page.getByRole('combobox', { name: 'Revisions' }).selectOption('1000')
    await expect.poll(async () => (await svnCalls(page, 'graph')).map((c) => c.limit)).toEqual([500, 500, 1000])
    await expect(page.locator('[data-rev-graph]')).not.toContainText('older revisions were not read')
    expect(errors).toEqual([])
  })

  test('a hidden graph does not reload on ref changes; it reloads when shown again', async ({ page }) => {
    await openGraph(page)
    await expect(page.locator('g[data-kind="merge"]')).toHaveCount(1)
    expect(await svnCalls(page, 'graph')).toHaveLength(1)
    await page.getByRole('button', { name: /^Local Changes/ }).click()
    await page.getByRole('button', { name: 'Refresh' }).click()
    await page.waitForTimeout(600)
    expect(await svnCalls(page, 'graph')).toHaveLength(1)
    await page.getByRole('button', { name: 'Revision graph' }).click()
    await expect.poll(async () => (await svnCalls(page, 'graph')).length).toBe(2)
    await expect(page.locator('[data-graph-note]')).toContainText('newest 100 revisions')
  })
})
