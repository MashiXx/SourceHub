// Project explorer (folders tree + files table) against the dev mock (ExplorerTree / ExplorerRemote /
// ExplorerLastCommits / ExplorerPrefs, see dev-mock-data.ts). Calls are logged in window.__mock.explorerCalls.
// The console → explorer link (lib/console-explorer.ts) is covered in console.spec.ts.
import { expect, test, type Page } from '@playwright/test'
import { open, sidebarNav } from './helpers'

const explorerCalls = (page: Page, kind: string) =>
  page.evaluate((k) => ((window as any).__mock.explorerCalls as any[]).filter((c) => c.kind === k), kind)

const files = (page: Page) => page.getByRole('grid', { name: 'Files in folder' })
const dirs = (page: Page) => page.getByRole('tree', { name: 'Folders' })
const fileRow = (page: Page, name: string | RegExp) => files(page).getByRole('row', { name })
const count = (page: Page) => page.locator('[data-explorer-count]:visible')
const stateBtn = (page: Page, label: string) => page.getByRole('group', { name: 'Show by state' }).getByRole('button', { name: new RegExp(`^${label} \\d+`) })
/** Names (first cell) of the rows on screen, top to bottom. */
const names = (page: Page) =>
  files(page).locator('[role="row"][data-path]').evaluateAll((rs) =>
    rs.sort((a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top).map((r) => (r.querySelector('[role="gridcell"]')?.textContent ?? '').trim()),
  )

/** Room for every row: the Files grid is virtualized and Classic gives it the lower 40 % of the right column. */
const maximizeFiles = (page: Page) => page.locator('.dv-tab[data-tab-panel-id="files"]').dblclick()
/** The same, for tests that also need the Folders tree beside the files: a taller window. */
const tallWindow = (page: Page) => page.setViewportSize({ width: 1280, height: 1200 })

async function openExplorer(page: Page, query = '', tab?: RegExp) {
  const errors = await open(page, query, { clock: false })
  if (tab) {
    await page.getByRole('tab', { name: tab }).click()
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
  }
  await sidebarNav(page, 'Explorer').click()
  await expect(files(page)).toBeVisible()
  return errors
}

test.describe('project explorer', () => {
  test('tree shows counts and selecting a folder lists files recursively', async ({ page }) => {
    const errors = await openExplorer(page)
    // Loaded once, when shown.
    expect(await explorerCalls(page, 'tree')).toHaveLength(1)
    const internal = dirs(page).getByRole('treeitem', { name: /^internal,/ })
    await expect(internal).toHaveAccessibleName('internal, 10 files, has changes')
    await expect(internal.locator('.count')).toHaveText('10')
    await expect(dirs(page).getByRole('treeitem', { name: /^assets,/ })).toHaveAccessibleName(/assets, 5 files, has changes/)
    await internal.click()
    await expect(internal).toHaveAttribute('aria-selected', 'true')
    await expect(count(page)).toHaveText('10 files')
    // Recursive, with the folder relative to the selected one.
    await expect(fileRow(page, /^app\.go/)).toContainText('app')
    await expect(files(page).locator('[data-path="internal/vcs/git/status.go"]')).toContainText('vcs/git')
    await expect(files(page).locator('[data-path="internal/vcs/svn/status.go"]')).toContainText('vcs/svn')
    // Keyboard: Right expands, Down moves into the children.
    await dirs(page).focus()
    await page.keyboard.press('ArrowRight')
    await expect(internal).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('ArrowDown')
    await expect(dirs(page).getByRole('treeitem', { name: /^app,/ })).toHaveAttribute('aria-selected', 'true')
    await expect(count(page)).toHaveText('4 files')
    // Leaving and coming back does not reload the snapshot.
    await sidebarNav(page, 'History').click()
    await sidebarNav(page, 'Explorer').click()
    await expect(count(page)).toHaveText('4 files')
    expect(await explorerCalls(page, 'tree')).toHaveLength(1)
    expect(errors).toEqual([])
  })

  test('state toggles and type menu filter rows; counts update', async ({ page }) => {
    const errors = await openExplorer(page)
    // Room for every row: the Files grid is virtualized and Classic gives it the lower part of the dock.
    await page.locator('.dv-tab[data-tab-panel-id="files"]').dblclick()
    await expect(count(page)).not.toHaveText('0 files')
    // Ignored files are hidden by default.
    await expect(stateBtn(page, 'Ignored')).toHaveAttribute('aria-pressed', 'false')
    await expect(fileRow(page, /^debug\.log/)).toHaveCount(0)
    await stateBtn(page, 'Ignored').click()
    await expect(fileRow(page, /^debug\.log/)).toBeVisible()
    // The choice is saved per repo (debounced).
    await expect.poll(async () => (await explorerCalls(page, 'setPrefs')).at(-1)?.json ?? '').toContain('"ignored":true')
    await stateBtn(page, 'Ignored').click()

    // Only changed files: switch off Unchanged.
    await stateBtn(page, 'Unchanged').click()
    await expect(fileRow(page, /^README\.md/)).toHaveCount(0)
    await expect(fileRow(page, /^app\.go/)).toBeVisible()
    const changedOnly = await count(page).textContent()

    // Type menu: only .go files.
    await page.getByRole('button', { name: 'File types' }).click()
    await page.getByRole('menuitemcheckbox', { name: '.go' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: 'File types (filtered)' })).toBeVisible()
    await expect(fileRow(page, /^app\.go/)).toBeVisible()
    await expect(fileRow(page, /^go\.sum/)).toHaveCount(0)
    expect(await count(page).textContent()).not.toBe(changedOnly)
    // Counts follow the type filter: one modified .go file, one conflicted, one added, one missing/deleted.
    await expect(stateBtn(page, 'Modified')).toHaveAccessibleName('Modified 1')
    await expect(stateBtn(page, 'Conflicted')).toHaveAccessibleName('Conflicted 1')
    await expect(stateBtn(page, 'Untracked')).toHaveAccessibleName('Untracked 0')

    // Name filter ANDs with the rest.
    await page.getByRole('searchbox', { name: 'Filter by name' }).fill('typ*')
    await expect(count(page)).toHaveText('1 file')
    await expect(fileRow(page, /^types\.go/)).toBeVisible()

    // Groups: unchecking Code hides the .go files.
    await page.getByRole('searchbox', { name: 'Filter by name' }).fill('')
    await page.getByRole('button', { name: 'File types (filtered)' }).click()
    await page.getByRole('menuitem', { name: 'All file types' }).click()
    await page.getByRole('menuitemcheckbox', { name: 'Code' }).click()
    await page.keyboard.press('Escape')
    await expect(fileRow(page, /^app\.go/)).toHaveCount(0)
    await expect(fileRow(page, /^banner\.svg/)).toBeVisible()
    expect(errors).toEqual([])
  })

  test('turning Modified off warns that changed files are hidden; Show turns it back on', async ({ page }) => {
    const errors = await openExplorer(page)
    const note = page.locator('[data-explorer-hidden]:visible')
    await expect(note).toHaveCount(0)
    await expect(files(page)).not.toHaveClass(/filtered-changes/)
    await stateBtn(page, 'Modified').click()
    await expect(note).toContainText('changed file')
    await expect(note).toContainText('hidden by the filter')
    await expect(files(page)).toHaveClass(/filtered-changes/)
    await note.getByRole('button', { name: 'Show' }).click()
    await expect(stateBtn(page, 'Modified')).toHaveAttribute('aria-pressed', 'true')
    await expect(note).toHaveCount(0)
    await expect(files(page)).not.toHaveClass(/filtered-changes/)
    expect(errors).toEqual([])
  })

  test('sorting by Local State', async ({ page }) => {
    await tallWindow(page)
    const errors = await openExplorer(page)
    await dirs(page).getByRole('treeitem', { name: /^internal,/ }).click()
    await expect(count(page)).toHaveText('10 files')
    const header = files(page).getByRole('columnheader', { name: 'Local State' })
    await header.getByRole('button').click()
    await expect(header).toHaveAttribute('aria-sort', 'ascending')
    // Conflicted first, then modified, added, deleted; unchanged last (ties by name).
    expect((await names(page)).slice(0, 4)).toEqual(['types.go', 'app.go', 'explorer.go', 'legacy.go'])
    expect((await names(page)).slice(-2)).toEqual(['status.go', 'xml.go'])
    await header.getByRole('button').click()
    await expect(header).toHaveAttribute('aria-sort', 'descending')
    expect((await names(page))[0]).toBe('blame.go')
    expect((await names(page)).at(-1)).toBe('types.go')
    expect(errors).toEqual([])
  })

  test('header: sort and resize columns with the keyboard', async ({ page }) => {
    const errors = await openExplorer(page)
    await files(page).focus()
    await page.keyboard.press('Tab')
    await expect(page.getByRole('columnheader', { name: 'Name' }).getByRole('button')).toBeFocused()
    await page.keyboard.press('Tab')
    const grip = page.getByRole('separator', { name: 'Resize column Name' })
    await expect(grip).toBeFocused()
    const w0 = Number(await grip.getAttribute('aria-valuenow'))
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('ArrowRight')
    await expect(grip).toHaveAttribute('aria-valuenow', String(w0 + 20))
    await expect(grip).toHaveAttribute('aria-valuemin', '48')
    // The arrows resized only: the row selection did not move.
    await expect(files(page).locator('[role="row"][aria-selected="true"]')).toHaveCount(0)
    await page.keyboard.press('Tab')
    const local = files(page).getByRole('columnheader', { name: 'Local State' })
    await expect(local.getByRole('button')).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(local).toHaveAttribute('aria-sort', 'ascending')
    await page.keyboard.press('Enter')
    await expect(local).toHaveAttribute('aria-sort', 'descending')
    // The new width is saved with the preferences.
    await expect.poll(async () => (await explorerCalls(page, 'setPrefs')).at(-1)?.json ?? '').toContain(`"name":${w0 + 20}`)
    expect(errors).toEqual([])
  })

  test('remote refresh marks server-changed files', async ({ page }) => {
    const errors = await openExplorer(page, '', /legacy-svn/)
    await maximizeFiles(page)
    // SVN asks the server only on request.
    expect(await explorerCalls(page, 'remote')).toHaveLength(0)
    await expect(files(page).getByRole('columnheader', { name: 'Author' })).toBeVisible()
    await expect(files(page).locator('[data-path="src/main.c"]')).toContainText('you')
    const remote = page.locator('[data-explorer-remote]')
    await remote.click()
    await expect(remote).toHaveAttribute('aria-busy', 'true')
    await expect(remote).toHaveAttribute('aria-busy', 'false')
    expect(await explorerCalls(page, 'remote')).toHaveLength(1)
    await expect(files(page).locator('[data-path="src/util.c"]')).toContainText('Modified r1289')
    // A file added on the server shows up although it is not here yet.
    await expect(files(page).locator('[data-path="docs/CHANGES.txt"]')).toContainText('Not here yet')
    await expect(stateBtn(page, 'Changed on server')).toHaveAccessibleName('Changed on server 3')
    // Only server changes.
    for (const s of ['Unchanged', 'Modified', 'Added', 'Untracked', 'Missing/Deleted', 'Conflicted']) await stateBtn(page, s).click()
    await expect(count(page)).toHaveText('3 files')
    expect(errors).toEqual([])
  })

  test('double-click opens diff', async ({ page }) => {
    const errors = await openExplorer(page)
    await fileRow(page, /^app\.go/).dblclick()
    // Only the Diff panel comes up: the explorer stays (Folders is not swapped for Changes).
    await expect(page.locator('.cm-editor').first()).toBeVisible()
    await expect(page.locator('.dv-tab.dv-active-tab', { hasText: 'Diff' })).toBeVisible()
    await expect(page.locator('.dv-tab.dv-active-tab', { hasText: 'Folders' })).toBeVisible()
    await expect(page.locator('.dv-tab.dv-active-tab', { hasText: 'Changes' })).toHaveCount(0)
    await expect(sidebarNav(page, 'Explorer')).toHaveClass(/\bon\b/)
    // The Changes list (when opened) has the same file selected.
    await page.locator('.dv-tab', { hasText: 'Changes' }).click()
    const opt = page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /app\.go/ })
    await expect(opt).toHaveAttribute('aria-selected', 'true')
    // An unchanged file opens with its default app.
    await sidebarNav(page, 'Explorer').click()
    await page.getByRole('searchbox', { name: 'Filter by name' }).fill('readme')
    await fileRow(page, /^README\.md/).dblclick()
    await expect.poll(async () => (await explorerCalls(page, 'open')).map((c) => c.path)).toEqual(['README.md'])
    // A file outside the allowlist (here an extensionless Makefile) is never opened: it is shown in its folder.
    await page.getByRole('searchbox', { name: 'Filter by name' }).fill('makefile')
    await fileRow(page, /^Makefile/).dblclick()
    await expect.poll(async () => (await explorerCalls(page, 'reveal')).map((c) => c.path)).toEqual(['Makefile'])
    await expect(page.getByText('Showed the file in its folder instead of opening it')).toBeVisible()
    expect(errors).toEqual([])
  })

  test('Git Last Rev is asked for the tracked rows on screen only', async ({ page }) => {
    await tallWindow(page)
    const errors = await openExplorer(page)
    await dirs(page).getByRole('treeitem', { name: /^config,/ }).click()
    await expect(files(page).locator('[data-path="config/app.yml"]').getByRole('gridcell').nth(3)).not.toBeEmpty()
    await dirs(page).getByRole('treeitem', { name: /^frontend,/ }).click()
    await expect(files(page).locator('[data-path="frontend/package.json"]').getByRole('gridcell').nth(3)).not.toBeEmpty()
    const asked = (await explorerCalls(page, 'lastCommits')).flatMap((c) => c.paths as string[])
    expect(asked).toContain('config/app.yml')
    expect(asked).not.toContain('config/local.yml') // untracked
    expect(asked).not.toContain('frontend/src/dev-mock.ts') // only added
    expect(asked).not.toContain('scratch.tmp')
    // Each path is asked once per HEAD.
    expect(new Set(asked).size).toBe(asked.length)
    expect(errors).toEqual([])
  })

  test('Ctrl+3 shows the explorer; filters come back from the saved preferences', async ({ page }) => {
    const prefs = JSON.stringify({ v: 1, filter: { states: { unchanged: false }, query: '' }, sort: { col: 'name', dir: 'desc' } })
    const errors = await open(page, `explorerprefs=${encodeURIComponent(prefs)}`, { clock: false })
    await expect(page.getByRole('textbox', { name: 'Commit message' })).toBeVisible()
    await page.getByRole('listbox', { name: 'Changes', exact: true }).focus()
    await page.keyboard.press('Control+3')
    await expect(files(page)).toBeVisible()
    await expect(stateBtn(page, 'Unchanged')).toHaveAttribute('aria-pressed', 'false')
    await expect(files(page).getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'descending')
    expect(errors).toEqual([])
  })

  test('only the shown explorer loads; snapshots of the 3 most recent repos are kept', async ({ page }) => {
    const errors = await openExplorer(page)
    const trees = async (id: string) => (await explorerCalls(page, 'tree')).filter((c) => c.id === id).length
    expect(await trees('d:/mashicode/sourcehub')).toBe(1)
    // Other tabs load nothing until their explorer is shown.
    expect(await trees('d:/work/legacy-svn')).toBe(0)
    for (const tab of [/web-portal/, /new-thing/, /legacy-svn/]) {
      await page.getByRole('tab', { name: tab }).click()
      await sidebarNav(page, 'Explorer').click()
      await expect(count(page)).toHaveText(/\d+ files?/)
    }
    expect(await trees('d:/work/legacy-svn')).toBe(1)
    // A 4th repo pushed the first one out: it reloads when shown again.
    await page.getByRole('tab', { name: /SourceHub/ }).click()
    await expect.poll(() => trees('d:/mashicode/sourcehub')).toBe(2)
    // The SVN repo is still cached.
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await expect(files(page)).toBeVisible()
    expect(await trees('d:/work/legacy-svn')).toBe(1)
    expect(errors).toEqual([])
  })

  test('big tree: the row count of 10 000 generated files', async ({ page }) => {
    const errors = await openExplorer(page, 'bigtree')
    await expect(count(page)).toHaveText(/^100\d\d files$/)
    await dirs(page).getByRole('treeitem', { name: /^gen,/ }).click()
    await expect(count(page)).toHaveText('10000 files')
    expect(errors).toEqual([])
  })

  test('10k files: open + filter under 1.5 s @perf', async ({ page }) => {
    await open(page, 'bigtree', { clock: false })
    const t0 = Date.now()
    await sidebarNav(page, 'Explorer').click()
    await expect(count(page)).toHaveText(/^100\d\d files$/)
    await page.getByRole('searchbox', { name: 'Filter by name' }).fill('file42*')
    await expect(count(page)).toHaveText('100 files')
    const ms = Date.now() - t0
    console.log(`explorer 10k open + filter: ${ms} ms`)
    expect(ms).toBeLessThan(1500)
  })
})
