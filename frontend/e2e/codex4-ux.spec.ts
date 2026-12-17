// Codex round-4 UX fixes: pre-commit review freshness / amend contents / accessible rows, merge editor
// keeping a hand-resolved file, unique ids with History + File history mounted, image diff state per URL.
import { expect, test, type Page } from '@playwright/test'
import { calls, open, sidebarNav, spy, waitCalls } from './helpers'

const IMG_8x4 = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAECAIAAAA8r+mnAAAAEUlEQVR4nGNQaPiPFTFQTwIABtoz4by7ep8AAAAASUVORK5CYII='
const editor = (page: Page) => page.locator('[data-merge-editor]')
const result = (page: Page) => page.getByRole('textbox', { name: 'Merge result' })
const fileRow = (page: Page, name: string | RegExp) => page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name })

test.describe('pre-commit review', () => {
  test('reloads the diff when the status changes and exposes status words', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['FileDiff'])
    await page.getByRole('textbox', { name: 'Commit message' }).fill('feat: x')
    await page.getByRole('button', { name: 'Review', exact: true }).click()
    const dlg = page.getByRole('dialog', { name: 'Review before commit' })
    const opt = dlg.getByRole('listbox', { name: 'Files to commit' }).getByRole('option').first()
    await expect(opt).toHaveAttribute('aria-label', /, (modified|added|deleted|renamed)/)
    const n = async () => (await calls(page, 'FileDiff')).filter((a) => (a[1] as any).staged).length
    await expect.poll(n).toBe(1)
    const before = await n()
    // The index changed on disk: a watcher event reloads the status, so the review reloads its diff.
    await page.evaluate(() => (window as any).__mockEmit('repo:changed', { repoId: 'd:/mashicode/sourcehub', refs: false }))
    await expect.poll(n).toBeGreaterThan(before)
    await expect(dlg.getByRole('button', { name: 'Commit', exact: true })).toBeEnabled()
    expect(errors).toEqual([])
  })

  test('amend lists the staged changes and the changes already in the commit, grouped', async ({ page }) => {
    const errors = await open(page)
    await spy(page, ['CommitFiles', 'FileDiff'])
    await page.getByRole('checkbox', { name: 'Amend last commit' }).check()
    await page.getByRole('textbox', { name: 'Commit message' }).fill('amended')
    await page.getByRole('button', { name: 'Review', exact: true }).click()
    const dlg = page.getByRole('dialog', { name: 'Review before commit' })
    await expect(dlg.locator('[data-review-group="staged"]')).toBeVisible()
    await expect(dlg.locator('[data-review-group="head"]')).toContainText('Already in commit')
    const opts = dlg.getByRole('listbox', { name: 'Files to commit' }).getByRole('option')
    await expect(opts).toHaveCount(2 + 4)
    expect((await waitCalls(page, 'CommitFiles')).map((a) => a[1])).toContain('HEAD')
    await opts.last().click()
    await expect.poll(async () => (await calls(page, 'FileDiff')).some((a) => (a[1] as any).commit === 'HEAD')).toBe(true)
    expect(errors).toEqual([])
  })
})

test.describe('unique ids', () => {
  test('History and File history mounted together have no duplicate ids', async ({ page }) => {
    const errors = await open(page)
    await sidebarNav(page, 'History').click()
    await page.getByRole('listbox', { name: 'Commit history' }).getByRole('option').first().click()
    await sidebarNav(page, /Local changes/i).click()
    await fileRow(page, /app\.go/).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'File history' }).click()
    const view = page.locator('[data-file-history]')
    await expect(view.getByRole('listbox').getByRole('option').first()).toBeVisible()
    await view.getByRole('listbox').getByRole('option').first().click()
    const info = await page.evaluate(() => {
      const ids = [...document.querySelectorAll('[id]')].map((e) => e.id)
      const dup = ids.filter((id, i) => ids.indexOf(id) !== i)
      const active = [...document.querySelectorAll('[aria-activedescendant]')].map((e) => {
        const id = e.getAttribute('aria-activedescendant')!
        return { id, count: document.querySelectorAll(`[id="${id}"]`).length }
      })
      return { dup, active }
    })
    expect(info.dup).toEqual([])
    expect(info.active.filter((a) => a.id.startsWith('commit-')).every((a) => a.count === 1)).toBe(true)
    expect(errors).toEqual([])
  })
})

test.describe('image diff state', () => {
  test('a decode failure and the sizes do not stick to the next image', async ({ page }) => {
    const errors = await open(page, 'blamefiles')
    await fileRow(page, /logo\.png/).click()
    const view = page.locator('[data-image-diff]')
    await expect(view.locator('[data-image-meta="new"]')).toContainText('96 × 64 px')
    const set = (o: object) => page.evaluate((o) => ((window as any).__imgOverride = { 'assets/logo.png': o }), o)
    await set({ key: 'bad', oldImage: '', newImage: 'data:image/png;base64,AAAA' })
    await page.keyboard.press('F5')
    await expect(view.locator('[data-image-meta="new"]')).toContainText("Could not display the image")
    await set({ key: 'ok', oldImage: '', newImage: IMG_8x4 })
    await page.keyboard.press('F5')
    await expect(view.locator('[data-image-meta="new"]')).toContainText('8 × 4 px')
    await expect(view.getByRole('img', { name: /After/ })).toBeVisible()
    expect(errors).toEqual([])
  })
})

test.describe('merge editor keeps a hand-resolved file', () => {
  const openDiffGo = async (page: Page, working: string) => {
    await open(page, 'mergeconflict')
    await page.evaluate((w) => ((window as any).__workingOverride = { 'internal/vcs/git/diff.go': w }), working)
    await spy(page, ['ResolveConflict'])
    await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option', { name: /diff\.go/ }).dblclick()
  }

  test('no markers: starts from the disk file; Save writes it; the merge can be rebuilt', async ({ page }) => {
    await openDiffGo(page, 'my manual\nresolution\n')
    await expect(result(page)).toContainText('my manual')
    await expect(editor(page).locator('[data-merge-from-disk]')).toContainText('starts from it')
    await page.getByRole('button', { name: 'Save & mark resolved' }).click()
    const [args] = await waitCalls(page, 'ResolveConflict')
    expect(args[3]).toBe('my manual\nresolution\n')
  })

  test('rebuild from both sides replaces the disk content', async ({ page }) => {
    await openDiffGo(page, 'my manual\nresolution\n')
    await editor(page).getByRole('button', { name: 'Rebuild the merge from both sides' }).click()
    await expect(result(page)).toContainText('alpha OURS')
    await expect(editor(page).locator('[data-merge-from-disk]')).toHaveCount(0)
  })

  test('unbalanced markers: starts from the disk file and warns on save', async ({ page }) => {
    await openDiffGo(page, 'top\n<<<<<<< HEAD\nours only\n')
    await expect(result(page)).toContainText('ours only')
    await page.getByRole('button', { name: 'Save & mark resolved' }).click()
    const dlg = page.getByRole('alertdialog')
    await expect(dlg).toContainText('conflict markers')
    await dlg.getByRole('button', { name: 'Save anyway' }).click()
    const [args] = await waitCalls(page, 'ResolveConflict')
    expect(args[3]).toBe('top\n<<<<<<< HEAD\nours only\n')
  })
})
