import { expect, type Page } from '@playwright/test'

/** Fixed wall clock so relative dates ("2 hours ago") and screenshots are stable. */
export const FIXED_NOW = new Date('2026-12-15T10:00:00')

/** Opens the app with the dev mock. `query` is the mock's URL params (without "?"). */
export async function open(page: Page, query = '', opts: { clock?: boolean } = {}) {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  if (opts.clock !== false) await page.clock.setFixedTime(FIXED_NOW)
  await page.goto('?' + ['lang=en', query].filter(Boolean).join('&'))
  const ready = () => page.waitForFunction(() => !!(window as any).go?.app?.App && !!document.querySelector('[role="menubar"]'), undefined, { timeout: 15_000 })
  // vite may still be re-optimizing deps on the very first request (other edits); reload once.
  await ready().catch(async () => { await page.reload(); await ready() })
  return errors
}

/**
 * Records calls to the given mock backend methods (window.go.app.App.*) into window.__calls.
 * The wailsjs bindings look the method up at call time, so wrapping after load is enough.
 */
export async function spy(page: Page, names: string[]) {
  await page.evaluate((names) => {
    const w = window as any
    w.__calls = w.__calls || []
    for (const n of names) {
      const orig = w.go.app.App[n]
      w.go.app.App[n] = (...args: unknown[]) => {
        w.__calls.push({ name: n, args: JSON.parse(JSON.stringify(args)) })
        return orig(...args)
      }
    }
  }, names)
}

export async function calls(page: Page, name: string): Promise<unknown[][]> {
  return page.evaluate((name) => ((window as any).__calls || []).filter((c: any) => c.name === name).map((c: any) => c.args), name)
}

/** Waits until the mock backend method was called `n` times, returns all calls. */
export async function waitCalls(page: Page, name: string, n = 1) {
  await expect.poll(async () => (await calls(page, name)).length, { message: `${name} called ${n}×` }).toBeGreaterThanOrEqual(n)
  return calls(page, name)
}

/** Accessible name of document.activeElement (aria-label or trimmed text). */
export function activeName(page: Page) {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null
    if (!el) return ''
    return (el.getAttribute('aria-label') || el.textContent || '').trim()
  })
}

/** Presses and releases Alt alone (the menu-bar access key). */
export async function tapAlt(page: Page) {
  await page.keyboard.down('Alt')
  await page.keyboard.up('Alt')
}

export const sidebarNav = (page: Page, name: RegExp | string) =>
  page.getByRole('navigation').getByRole('button', { name })

/** Scrolls the virtual list inside `list` (the listbox or its scrolling child) to the bottom. */
export async function scrollToEnd(list: import('@playwright/test').Locator) {
  await list.evaluate((root) => {
    const all = [root, ...root.querySelectorAll('*')] as HTMLElement[]
    const el = all.find((e) => e.scrollHeight > e.clientHeight + 1 && getComputedStyle(e).overflowY !== 'visible') ?? root
    el.scrollTop = el.scrollHeight
    el.dispatchEvent(new Event('scroll'))
  })
}

/** The repository tabs of the tab bar (the dock's panel tabs are tabs too). */
export const repoTabs = (page: Page) => page.getByRole('tablist', { name: /^Open repositories/ }).getByRole('tab')

/** A dock panel's landmark ("History panel", "Changes panel"…). */
export const dockPanel = (page: Page, name: string) => page.getByRole('region', { name: `${name} panel`, exact: true })
