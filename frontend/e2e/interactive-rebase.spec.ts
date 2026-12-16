// Interactive rebase against the dev mock: the history menu entry, the list (reorder by drag and
// by Alt+↑/↓, actions, messages), validation, the request sent, and a stop on conflicts.
import { expect, test, type Page } from '@playwright/test'
import { calls, open, sidebarNav, spy, waitCalls } from './helpers'

const mockCalls = (page: Page) => page.evaluate(() => (window as any).__mock.historyCalls as string[])

async function openRebase(page: Page, commit: RegExp) {
  if (!(await page.getByRole('option', { name: commit }).isVisible())) await sidebarNav(page, 'History').click()
  await page.getByRole('option', { name: commit }).click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Interactive rebase from here…' }).click()
  return page.getByRole('dialog', { name: 'Interactive rebase' })
}

const grips = (dlg: ReturnType<Page['getByRole']>) => dlg.getByRole('button', { name: /^Commit [0-9a-f]{7}:/ })

test.describe('interactive rebase', () => {
  test('a merge commit in the range is refused with a clear message', async ({ page }) => {
    await open(page)
    await sidebarNav(page, 'History').click()
    await page.getByRole('option', { name: /perf: virtualize/ }).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Interactive rebase from here…' }).click()
    await expect(page.getByText(/contains a merge commit/)).toBeVisible()
    await expect(page.getByRole('dialog', { name: 'Interactive rebase' })).toHaveCount(0)
  })

  test('the root commit cannot be the start', async ({ page }) => {
    await open(page, 'linear')
    await sidebarNav(page, 'History').click()
    await page.getByRole('option', { name: /Initial commit/ }).click({ button: 'right' })
    await expect(page.getByRole('menuitem', { name: 'Interactive rebase from here…' })).toBeDisabled()
  })

  test('reorder by drag and Alt+Arrow, squash, reword, drop; Start sends the list', async ({ page }) => {
    const errors = await open(page, 'linear')
    await spy(page, ['InteractiveRebase'])
    const dlg = await openRebase(page, /diff: side-by-side/)
    // c8d1f02 is selected; its parent 77a0e19 is the base: 4 commits, oldest first.
    await expect(dlg).toContainText('4 commits after')
    const names = async () => grips(dlg).evaluateAll((els) => els.map((e) => (e.getAttribute('aria-label') ?? '').slice(7, 14)))
    const before = await names()
    expect(before).toEqual(['3b42ced', 'c8d1f02', '5a1670c', 'ed11d0c'])
    const start = dlg.getByRole('button', { name: 'Start rebase' })
    await expect(start).toBeDisabled() // nothing changed yet

    // keyboard: Alt+Down on the first grip moves it down one place and keeps focus on it
    await grips(dlg).first().focus()
    await page.keyboard.press('Alt+ArrowDown')
    expect(await names()).toEqual(['c8d1f02', '3b42ced', '5a1670c', 'ed11d0c'])
    await expect(grips(dlg).nth(1)).toBeFocused()

    // drag: the last row onto the first
    await grips(dlg).nth(3).dragTo(dlg.getByRole('listitem').nth(0))
    expect(await names()).toEqual(['ed11d0c', 'c8d1f02', '3b42ced', '5a1670c'])

    // squash into the previous one needs a kept commit before it: first row squash is refused
    const action = (n: number) => dlg.getByRole('combobox').nth(n)
    await action(0).selectOption('squash')
    await expect(dlg.getByRole('alert')).toContainText('Row 1: squash/fixup needs an earlier commit')
    await expect(start).toBeDisabled()
    await action(0).selectOption('pick')
    await action(1).selectOption('squash')
    await action(2).selectOption('reword')
    const msg = dlg.getByRole('textbox', { name: /New message for 3b42ced/ })
    await expect(msg).toHaveValue(/fix\(svn\)/)
    await msg.fill('')
    await expect(dlg.getByRole('alert')).toContainText('Row 3: a reword message cannot be empty')
    await expect(start).toBeDisabled()
    await msg.fill('ui: split views\n\nlonger body')
    await action(3).selectOption('drop')
    await expect(start).toBeEnabled()
    await start.click()

    await expect(dlg).toBeHidden()
    const [args] = await waitCalls(page, 'InteractiveRebase')
    const req = (args as any[])[2] as { hash: string; action: string; message: string }[]
    expect(req.map((r) => `${r.action} ${r.hash.slice(0, 7)}`)).toEqual(['pick ed11d0c', 'squash c8d1f02', 'reword 3b42ced', 'drop 5a1670c'])
    expect(req[1].message).toBe('') // squash left blank: git's default combined message
    expect(req[2].message).toBe('ui: split views\n\nlonger body')
    expect(await mockCalls(page)).toContain('irebase:77a0e19:pick ed11d0c,squash c8d1f02,reword 3b42ced,drop 5a1670c')
    await expect(page.getByText(/Interactively rebased 4 commits/)).toBeVisible()
    expect(errors).toEqual([])
  })

  test('a custom squash message is sent; Escape closes without running', async ({ page }) => {
    await open(page, 'linear')
    await spy(page, ['InteractiveRebase'])
    let dlg = await openRebase(page, /diff: side-by-side/)
    await expect(grips(dlg).first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(dlg).toBeHidden()
    expect(await calls(page, 'InteractiveRebase')).toHaveLength(0)

    dlg = await openRebase(page, /diff: side-by-side/)
    await dlg.getByRole('combobox').nth(1).selectOption('squash')
    await dlg.getByRole('textbox', { name: /Combined message/ }).fill('joined message')
    await dlg.getByRole('button', { name: 'Start rebase' }).click()
    const [args] = await waitCalls(page, 'InteractiveRebase')
    expect(((args as any[])[2] as any[])[1].message).toBe('joined message')
  })

  test('stopping on conflicts hands over to the operation banner', async ({ page }) => {
    await open(page, 'linear&rebasestop')
    const dlg = await openRebase(page, /diff: side-by-side/)
    await dlg.getByRole('combobox').nth(0).selectOption('edit')
    await expect(dlg.getByText(/stops the rebase at that commit/)).toBeVisible()
    await dlg.getByRole('button', { name: 'Start rebase' }).click()
    const banner = page.getByRole('region', { name: 'Operation in progress' })
    await expect(banner).toContainText('Rebasing')
    await expect(banner.getByRole('button', { name: 'Continue' })).toBeVisible()
    await expect(banner.getByRole('button', { name: 'Abort' })).toBeVisible()
  })
})
