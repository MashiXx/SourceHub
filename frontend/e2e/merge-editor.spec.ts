// Three-way merge editor against the dev mock: opened from the operation banner and from a
// conflicted row; per-conflict choices, F7 navigation, save (expected working text is sent),
// the unresolved-conflict confirmation, whole-file choices and the SVN entry point.
import { expect, test } from '@playwright/test'
import { open, spy, waitCalls } from './helpers'

const editor = (page: import('@playwright/test').Page) => page.locator('[data-merge-editor]')
const result = (page: import('@playwright/test').Page) => page.getByRole('textbox', { name: 'Merge result' })

test.describe('merge editor', () => {
  test('banner Resolve… opens the editor; take choices, F7, save marks resolved', async ({ page }) => {
    const errors = await open(page, 'mergeconflict')
    await spy(page, ['ResolveConflict', 'ConflictSides'])
    const banner = page.getByRole('region', { name: 'Operation in progress' })
    await banner.getByRole('button', { name: 'Resolve…' }).click()
    await expect(editor(page)).toBeVisible()
    await expect(editor(page)).toContainText('DiffView.svelte')
    await expect(editor(page)).toContainText('Current (ours) — HEAD (main)')
    await expect(editor(page)).toContainText('Incoming (theirs) — feature/diff-viewer')
    const status = editor(page).getByRole('toolbar', { name: 'Current conflict' }).getByRole('status')
    await expect(status).toContainText('Conflict 1 of 2 · 2 unresolved')
    // Conflict 1 (header + alpha, adjacent changes) takes theirs.
    await page.getByRole('button', { name: /^Take theirs/ }).click()
    await expect(status).toContainText('1 unresolved')
    await expect(result(page)).toContainText('alpha THEIRS')
    // F7 goes to the next unresolved conflict; both, ours first.
    await page.keyboard.press('F7')
    await expect(status).toContainText('Conflict 2 of 2')
    await page.getByRole('button', { name: 'Both (ours first)' }).click()
    await expect(status).toContainText('0 unresolved')
    await page.getByRole('button', { name: 'Save & mark resolved' }).click()
    const [args] = await waitCalls(page, 'ResolveConflict')
    expect(args[1]).toBe('frontend/src/lib/components/DiffView.svelte')
    expect(String(args[2])).toContain('<<<<<<< HEAD') // the working text the editor loaded
    expect(args[3]).toBe('HEADER\nalpha THEIRS\nkeep 1\nkeep 2\nbeta OURS\nbeta THEIRS\nkeep 3\ntail\n')
    // Moves on to the next conflicted file.
    await expect(editor(page)).toContainText('diff.go')
    await expect(banner).toContainText('1 conflicted file left')
    expect(errors).toEqual([])
  })

  test('saving with unresolved conflicts asks first', async ({ page }) => {
    await open(page, 'mergeconflict')
    await spy(page, ['ResolveConflict'])
    await page.getByRole('region', { name: 'Operation in progress' }).getByRole('button', { name: 'Resolve…' }).click()
    await expect(result(page)).toContainText('alpha OURS')
    await page.getByRole('button', { name: 'Save & mark resolved' }).click()
    const dlg = page.getByRole('alertdialog')
    await expect(dlg).toContainText('2 conflict chunks are not resolved')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    expect(await page.evaluate(() => ((window as any).__calls || []).length)).toBe(0)
  })

  test('double-click on a conflicted row opens it; Use theirs file; back to Local Changes', async ({ page }) => {
    await open(page, 'mergeconflict')
    await spy(page, ['ResolveConflictSide'])
    const row = page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /diff\.go/ })
    await row.dblclick()
    await expect(editor(page)).toContainText('diff.go')
    await editor(page).getByRole('button', { name: 'Use the whole file of Incoming (theirs) — feature/diff-viewer' }).click()
    await page.getByRole('dialog', { name: "Use one side's whole file" }).getByRole('button', { name: 'Use this file' }).click()
    const [args] = await waitCalls(page, 'ResolveConflictSide')
    expect(args.slice(1)).toEqual(['internal/vcs/git/diff.go', 'theirs', 'h-internal/vcs/git/diff.go'])
    // Back to Local Changes.
    await editor(page).getByRole('button', { name: 'Back to Local Changes' }).click()
    await expect(editor(page)).toBeHidden()
    await expect(page.getByRole('listbox', { name: 'Changes', exact: true })).toBeVisible()
  })

  test('SVN: Enter on a conflicted row opens the editor with SVN roles', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    const row = page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /config\.h/ })
    await row.click()
    await page.keyboard.press('Enter')
    await expect(editor(page)).toContainText('Mine (ours) — r1287')
    await expect(editor(page)).toContainText('Repository (theirs) — r1289')
  })

  test('a working file partly resolved elsewhere keeps those edits; only its markers are conflicts', async ({ page }) => {
    const errors = await open(page, 'mergeconflict')
    await spy(page, ['ResolveConflict'])
    const row = page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /diff\.go/ })
    await row.dblclick()
    await expect(result(page)).toContainText('alpha MANUAL')
    await expect(result(page)).toContainText('HEADER edited')
    const status = editor(page).getByRole('toolbar', { name: 'Current conflict' }).getByRole('status')
    await expect(status).toContainText('Conflict 1 of 1 · 1 unresolved')
    await expect(editor(page).getByText('The file on disk differs from this merge')).toHaveCount(0)
    await page.getByRole('button', { name: /^Take ours/ }).click()
    await page.getByRole('button', { name: 'Save & mark resolved' }).click()
    const [args] = await waitCalls(page, 'ResolveConflict')
    expect(args[3]).toBe('HEADER edited\nalpha MANUAL\nkeep 1\nkeep 2\nbeta OURS\nkeep 3\ntail\n')
    expect(errors).toEqual([])
  })

  test('conflicted file: quick actions on the diff', async ({ page }) => {
    const errors = await open(page, 'mergeconflict')
    await spy(page, ['ResolveConflictSide', 'Resolve'])
    const list = page.getByRole('listbox', { name: 'Changes', exact: true })
    const row = list.getByRole('option', { name: /diff\.go/ })
    await row.click()
    const bar = page.locator('[data-dock-panel="diff"]').getByRole('toolbar', { name: 'Conflict actions' })
    await expect(bar).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Open merge editor' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Take ours' })).toBeVisible()
    await bar.getByRole('button', { name: 'Take theirs' }).click()
    await page.getByRole('dialog', { name: "Use one side's whole file" }).getByRole('button', { name: 'Use this file' }).click()
    const [args] = await waitCalls(page, 'ResolveConflictSide')
    expect(args.slice(1)).toEqual(['internal/vcs/git/diff.go', 'theirs', 'h-internal/vcs/git/diff.go'])
    await expect(bar).toBeHidden()
    await expect(page.getByRole('region', { name: 'Operation in progress' })).toContainText('1 conflicted file left')
    expect(errors).toEqual([])
  })

  test('conflicted file: Open merge editor from the diff bar (Git has no Mark resolved)', async ({ page }) => {
    await open(page, 'mergeconflict')
    const list = page.getByRole('listbox', { name: 'Changes', exact: true })
    await list.getByRole('option', { name: /DiffView\.svelte/ }).click()
    const bar = page.locator('[data-dock-panel="diff"]').getByRole('toolbar', { name: 'Conflict actions' })
    await expect(bar.getByRole('button', { name: 'Mark resolved' })).toHaveCount(0)
    await bar.getByRole('button', { name: 'Open merge editor' }).click()
    await expect(editor(page)).toContainText('DiffView.svelte')
  })

  test('SVN: conflicted file diff bar uses SVN wording', async ({ page }) => {
    await open(page)
    await page.getByRole('tab', { name: /legacy-svn/ }).click()
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /config\.h/ }).click()
    const bar = page.locator('[data-dock-panel="diff"]').getByRole('toolbar', { name: 'Conflict actions' })
    await expect(bar.getByRole('button', { name: 'Take mine' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Take repository version' })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Take ours' })).toHaveCount(0)
    await spy(page, ['Resolve'])
    await bar.getByRole('button', { name: 'Mark resolved' }).click()
    const [args] = await waitCalls(page, 'Resolve')
    expect(args[1]).toEqual(['src/config.h'])
    await expect(bar).toBeHidden()
  })
})
