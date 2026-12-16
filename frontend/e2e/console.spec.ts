// Console panel (View › Console, Ctrl+Shift+Y): live command output from console:lines events
// (dev-mock fakes the backend's batches), filters, Clear, and a 20 000-line flood.
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

// Every mounted repo tab hosts a panel (until the dock layout); only the active tab's is shown.
const consolePanel = (page: Page) => page.locator('[role="tabpanel"]:not([hidden]) [data-console]')

async function openSvnWithConsole(page: Page, query = 'nosvnauth') {
  await open(page, query)
  await page.getByRole('tab', { name: /legacy-svn/ }).click()
  await page.keyboard.press('Control+Shift+Y')
  await expect(consolePanel(page)).toBeVisible()
}

async function runUpdate(page: Page) {
  await page.getByRole('button', { name: /Update/ }).first().click()
}

test.describe('console', () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => localStorage.removeItem('sh.consoleOpen'))
  })

  test('Ctrl+Shift+Y opens console', async ({ page }) => {
    await open(page)
    await expect(consolePanel(page)).toHaveCount(0)
    await page.keyboard.press('Control+Shift+Y')
    await expect(consolePanel(page)).toBeVisible()
    await expect(consolePanel(page).getByRole('toolbar')).toBeVisible()
    await expect(consolePanel(page).locator('[data-console-empty]')).toBeVisible()
    await page.keyboard.press('Control+Shift+Y')
    await expect(consolePanel(page)).toHaveCount(0)
  })

  test('with no repo open, Ctrl+Shift+Y shows the console under the welcome screen with clone output', async ({ page }) => {
    await open(page, 'welcome&clonefail')
    const welcomeConsole = page.locator('[data-welcome-area] [data-console]')
    await expect(welcomeConsole).toHaveCount(0)
    await page.keyboard.press('Control+Shift+Y')
    await expect(welcomeConsole).toBeVisible()
    await expect(page.getByRole('button', { name: /^Clone…/ })).toBeVisible()
    // A clone runs before its repo is open (repoId ''): the default "This repo" scope still shows it.
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await dlg.getByLabel('Repository URL or path').fill('https://github.com/acme/private.git')
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    await expect(dlg.getByRole('alert')).toBeVisible({ timeout: 8000 })
    await page.keyboard.press('Escape')
    await expect(dlg).toHaveCount(0)
    await expect(welcomeConsole.locator('[data-kind="cmd"]', { hasText: 'git clone' })).toBeVisible()
    await expect(welcomeConsole.locator('[data-kind="exit"][data-code="128"]')).toBeVisible()
    await expect(welcomeConsole.getByText('Receiving objects: 100% (12/12), done.')).toBeVisible()
    // The close button and the shortcut both hide it again.
    await welcomeConsole.getByRole('button', { name: 'Close console' }).click()
    await expect(welcomeConsole).toHaveCount(0)
    await page.keyboard.press('Control+Shift+Y')
    await expect(welcomeConsole).toBeVisible()
    await page.keyboard.press('Control+Shift+Y')
    await expect(welcomeConsole).toHaveCount(0)
  })

  test('a clone\'s output stays in the dock console (This repo scope) once the clone opens', async ({ page }) => {
    await open(page, 'welcome')
    await page.keyboard.press('Control+Shift+Y')
    await page.getByRole('button', { name: /^Clone…/ }).click()
    const dlg = page.getByRole('dialog', { name: 'Clone Git repository' })
    await dlg.getByLabel('Repository URL or path').fill('https://github.com/acme/rocket.git')
    await dlg.getByRole('button', { name: 'Browse for the parent folder' }).click()
    await dlg.getByRole('button', { name: 'Clone', exact: true }).click()
    await expect(page.getByRole('tab', { name: /rocket/ })).toHaveAttribute('aria-selected', 'true', { timeout: 8000 })
    const panel = consolePanel(page)
    await expect(panel).toBeVisible()
    await expect(panel.getByRole('button', { name: 'This repo' })).toHaveAttribute('aria-pressed', 'true')
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'git clone' })).toBeVisible()
  })

  test('svn update streams file lines and ends with ✓', async ({ page }) => {
    await openSvnWithConsole(page)
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'svn update' })).toBeVisible()
    // Lines arrive while the command runs (before its exit line).
    await expect(panel.locator('button[data-code]').first()).toBeVisible()
    await expect(panel.locator('[data-kind="exit"]')).toHaveCount(0)
    const exit = panel.locator('[data-kind="exit"][data-code="0"]')
    await expect(exit).toBeVisible({ timeout: 5000 })
    await expect(exit).toContainText('✓')
    await expect(exit).toContainText(/Done in/)
    // Follow is on: the last output line is in view next to the exit line.
    await expect(panel.getByText('Updated to revision 1289.')).toBeVisible()
    // File rows are coloured by their status code.
    await panel.getByRole('searchbox', { name: 'Search the console' }).fill('config.h')
    const conflict = panel.locator('button[data-code="C"]')
    await expect(conflict).toHaveCount(1)
    await expect(conflict).toHaveClass(/text-conflict/)
    // Screen readers get one announcement for the finished command.
    await expect(panel.getByRole('log')).toHaveText(/svn update --non-interactive: done in/)
  })

  test('clicking clear empties', async ({ page }) => {
    await openSvnWithConsole(page)
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('[data-kind="exit"]')).toBeVisible({ timeout: 5000 })
    await panel.getByRole('button', { name: 'Clear' }).click()
    await expect(panel.locator('[data-kind]')).toHaveCount(0)
    await expect(panel.locator('[data-console-empty]')).toBeVisible()
    // The backend ring was cleared too: reopening the panel loads nothing back.
    await page.keyboard.press('Control+Shift+Y')
    await page.keyboard.press('Control+Shift+Y')
    await expect(panel.locator('[data-console-empty]')).toBeVisible()
  })

  test('background toggle reveals status commands', async ({ page }) => {
    await openSvnWithConsole(page)
    const panel = consolePanel(page)
    const background = panel.getByRole('button', { name: 'Background commands' })
    await expect(background).toHaveAttribute('aria-pressed', 'false')
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'svn status' })).toHaveCount(0)
    await background.click()
    await expect(background).toHaveAttribute('aria-pressed', 'true')
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'svn status' }).first()).toBeVisible()
    // Scope "This repo" hides the other tabs' git status; "All" shows them.
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'git status' })).toHaveCount(0)
    await panel.getByRole('button', { name: 'All', exact: true }).click()
    await expect(panel.locator('[data-kind="cmd"]', { hasText: 'git status' }).first()).toBeVisible()
  })

  test('console streams 20k lines', async ({ page }) => {
    await openSvnWithConsole(page, 'nosvnauth&consoleflood')
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('[data-kind="exit"][data-code="0"]')).toBeVisible({ timeout: 15_000 })
    await expect(panel.getByText('Updated to revision 1289.')).toBeVisible()
    // The UI stays responsive: a toolbar click is handled within a second.
    const follow = panel.getByRole('button', { name: 'Follow' })
    const t0 = Date.now()
    await follow.click()
    await expect(follow).toHaveAttribute('aria-pressed', 'false')
    expect(Date.now() - t0).toBeLessThan(1000)
  })

  test('console stays responsive while 20k lines stream in', async ({ page }) => {
    await openSvnWithConsole(page, 'nosvnauth&consoleflood')
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('button[data-code]').first()).toBeVisible()
    const background = panel.getByRole('button', { name: 'Background commands' })
    const t0 = Date.now()
    await background.click()
    await expect(background).toHaveAttribute('aria-pressed', 'true')
    expect(Date.now() - t0).toBeLessThan(1000)
    // Background status commands are shown now, so look for the update's own last line.
    await expect(panel.getByText('Updated to revision 1289.')).toBeVisible({ timeout: 15_000 })
  })

  test('console gets a usable height on a short window', async ({ page }) => {
    await page.setViewportSize({ width: 1000, height: 600 })
    await openSvnWithConsole(page)
    const box = await consolePanel(page).boundingBox()
    expect(box!.height).toBeGreaterThanOrEqual(120)
    // Shrinking the window further keeps the console at its minimum instead of hiding it.
    await page.setViewportSize({ width: 1000, height: 420 })
    await expect.poll(async () => (await consolePanel(page).boundingBox())!.height).toBeGreaterThanOrEqual(119)
  })

  test('scrolling up turns Follow off and keeps the view still; the bottom turns it on', async ({ page }) => {
    await openSvnWithConsole(page, 'nosvnauth&consoleflood')
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.getByText('Updated to revision 1289.')).toBeVisible({ timeout: 15_000 })
    const follow = panel.getByRole('button', { name: 'Follow' })
    await expect(follow).toHaveAttribute('aria-pressed', 'true')
    const scroller = panel.locator('.lines > div').first()
    const topRow = () =>
      scroller.evaluate((el) => {
        const r = el.getBoundingClientRect()
        return document.elementFromPoint(r.left + 40, r.top + 4)?.closest('[data-kind]')?.textContent?.trim() ?? ''
      })
    await scroller.evaluate((el) => (el.scrollTop = el.scrollHeight / 2))
    await expect(follow).toHaveAttribute('aria-pressed', 'false')
    const before = await topRow()
    expect(before).not.toBe('')
    // 600 new lines: the 5000-line cap drops the oldest ones above the viewport.
    await page.evaluate(() => {
      const lines = Array.from({ length: 600 }, (_, i) => ({ seq: 1e9 + i, proc: 1e6, repoId: 'd:/work/legacy-svn', kind: i ? 'out' : 'cmd', text: i ? `U    late/file${i}.c` : 'svn update late', class: 'write', user: true, code: 0, millis: 0, time: Date.now() }))
      ;(window as any).__mockEmit('console:lines', lines)
    })
    await expect(panel.getByText('U    late/file599.c')).toHaveCount(0) // not scrolled to the new lines
    await page.waitForTimeout(200)
    expect(await topRow()).toBe(before)
    await expect(follow).toHaveAttribute('aria-pressed', 'false')
    // Back at the bottom: Follow is on again and new lines are followed.
    await scroller.evaluate((el) => (el.scrollTop = el.scrollHeight))
    await expect(follow).toHaveAttribute('aria-pressed', 'true')
    await expect(panel.getByText('U    late/file599.c')).toBeVisible()
    await page.evaluate(() => (window as any).__mockEmit('console:lines', [{ seq: 2e9, proc: 1e6, repoId: 'd:/work/legacy-svn', kind: 'out', text: 'U    late/last.c', class: 'write', user: true, code: 0, millis: 0, time: Date.now() }]))
    await expect(panel.getByText('U    late/last.c')).toBeVisible()
  })

  test('console file click selects file in explorer', async ({ page }) => {
    await openSvnWithConsole(page)
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('[data-kind="exit"][data-code="0"]')).toBeVisible({ timeout: 5000 })
    // The update's conflicted file: the explorer opens on it, selected and in view.
    await panel.locator('button[data-code="C"]', { hasText: 'src/config.h' }).click()
    const grid = page.getByRole('grid', { name: 'Files in folder' })
    await expect(grid).toBeVisible()
    const row = grid.locator('[role="row"][data-path="src/config.h"]')
    await expect(row).toHaveAttribute('aria-selected', 'true')
    await expect(row).toBeInViewport()
    await expect(grid.locator('[role="row"][aria-selected="true"]')).toHaveCount(1)
    // A path given relative to an update target below the root (".../util.h", "./…") resolves too.
    await page.evaluate(() =>
      (window as any).__mockEmit('console:lines', [
        { seq: 3e9, proc: 2e6, repoId: 'd:/work/legacy-svn', kind: 'cmd', text: 'svn update src', class: 'write', user: true, code: 0, millis: 0, time: Date.now() },
        { seq: 3e9 + 1, proc: 2e6, repoId: 'd:/work/legacy-svn', kind: 'out', text: 'U    ./util.h', class: 'write', user: true, code: 0, millis: 0, time: Date.now() },
        { seq: 3e9 + 2, proc: 2e6, repoId: 'd:/work/legacy-svn', kind: 'out', text: 'U    nowhere/ghost.c', class: 'write', user: true, code: 0, millis: 0, time: Date.now() },
      ]),
    )
    await panel.locator('button[data-code]', { hasText: './util.h' }).click()
    await expect(grid.locator('[role="row"][data-path="src/util.h"]')).toHaveAttribute('aria-selected', 'true')
    // A path the explorer doesn't have: a short note, the selection stays.
    await panel.locator('button[data-code]', { hasText: 'nowhere/ghost.c' }).click()
    await expect(page.getByText('nowhere/ghost.c is not in the explorer')).toBeVisible()
    await expect(grid.locator('[role="row"][data-path="src/util.h"]')).toHaveAttribute('aria-selected', 'true')
  })

  test('console file click shows the explorer even when Files is hidden or the console is maximized', async ({ page }) => {
    const dockTab = (name: string) => page.locator('.dv-tab', { has: page.locator('.sh-dock-tab', { hasText: new RegExp(`^${name}$`) }) })
    await openSvnWithConsole(page)
    await runUpdate(page)
    const panel = consolePanel(page)
    await expect(panel.locator('[data-kind="exit"][data-code="0"]')).toBeVisible({ timeout: 5000 })
    const grid = page.getByRole('grid', { name: 'Files in folder' })
    // The view already is the explorer, but its Files panel was closed.
    await page.keyboard.press('Control+3')
    await expect(grid).toBeVisible()
    await dockTab('Files').focus()
    await page.keyboard.press('Delete')
    await expect(page.locator('[data-dock-panel="files"]')).toHaveCount(0)
    await panel.locator('button[data-code="C"]', { hasText: 'src/config.h' }).click()
    await expect(grid).toBeVisible()
    await expect(grid.locator('[role="row"][data-path="src/config.h"]')).toHaveAttribute('aria-selected', 'true')
    // The console group is maximized: a file click restores the dock and shows the file.
    await dockTab('Console').dblclick()
    await expect(grid).toBeHidden()
    await panel.locator('button[data-code]', { hasText: 'src/util.c' }).click()
    await expect(grid).toBeVisible()
    await expect(grid.locator('[role="row"][data-path="src/util.c"]')).toHaveAttribute('aria-selected', 'true')
  })

  test('shortcut blocked while a dialog is open', async ({ page }) => {
    await open(page)
    await page.keyboard.press('Control+Shift+P')
    const palette = page.getByRole('dialog')
    await expect(palette).toBeVisible()
    await page.keyboard.press('Control+Shift+Y')
    await expect(consolePanel(page)).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(palette).toBeHidden()
    await page.keyboard.press('Control+Shift+Y')
    await expect(consolePanel(page)).toBeVisible()
  })
})
