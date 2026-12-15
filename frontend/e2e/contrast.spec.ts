// WCAG contrast of the theme tokens as the browser resolves them (app.css custom properties on
// <html data-theme>), both themes. Text pairs need ≥ 4.5:1, non-text boundaries/focus ≥ 3:1.
// Tokens a theme doesn't define (or that aren't plain #rrggbb) are skipped, not failed.
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const SURF = ['chrome', 'surface-0', 'surface-1', 'surface-2', 'surface-3', 'hover', 'selection', 'row-alt']
const SEM = ['accent', 'added', 'deleted', 'modified', 'renamed', 'untracked', 'conflict']
const SYN = ['syn-keyword', 'syn-string', 'syn-number', 'syn-comment', 'syn-function', 'syn-type', 'syn-tag', 'syn-property', 'syn-variable', 'syn-punct']
const groups: [string, string[], string[], number][] = [
  ['text on surfaces', ['text', 'text-muted', ...SEM], SURF, 4.5],
  ['selection text', ['selection-text'], ['selection'], 4.5],
  ['chips', ['text', 'text-muted'], ['chip-bg'], 4.5],
  ['badges', ['badge-text'], ['badge-bg'], 4.5],
  ['buttons', ['button-primary-text'], ['button-primary', 'button-primary-hover', 'button-danger', 'button-danger-hover'], 4.5],
  ['diff text', ['text'], ['diff-add-line', 'diff-del-line', 'diff-add-text', 'diff-del-text'], 4.5],
  ['diff gutter', ['text-muted'], ['diff-gutter'], 4.5],
  ['syntax', SYN, ['surface-1', 'diff-add-line', 'diff-del-line', 'diff-add-text', 'diff-del-text'], 4.5],
  ['focus ring (non-text)', ['focus-ring'], [...SURF, 'diff-gutter'], 3],
  ['control border (non-text)', ['border-strong'], ['surface-0', 'surface-1', 'surface-2'], 3],
]

const lum = (h: string) => {
  const c = [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]
}
const ratio = (a: string, b: string) => {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p)
  return (x + 0.05) / (y + 0.05)
}

async function tokens(page: Page, names: string[]) {
  return page.evaluate((names) => {
    const cs = getComputedStyle(document.documentElement)
    return Object.fromEntries(names.map((n) => [n, cs.getPropertyValue('--' + n).trim().toLowerCase()]))
  }, names)
}

for (const theme of ['dark', 'light'] as const) {
  test(`contrast ${theme}`, async ({ page }) => {
    await open(page, `theme=${theme}`)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    const names = [...new Set(groups.flatMap(([, f, b]) => [...f, ...b]))]
    const t = await tokens(page, names)
    const hex = (n: string) => (/^#[0-9a-f]{6}$/.test(t[n]) ? t[n] : null)
    const failures: string[] = []
    let checked = 0
    for (const [group, fgs, bgs, min] of groups) {
      for (const fg of fgs) for (const bg of bgs) {
        const a = hex(fg), b = hex(bg)
        if (!a || !b) continue
        checked++
        const r = ratio(a, b)
        if (r < min) failures.push(`${group}: --${fg} ${a} on --${bg} ${b} = ${r.toFixed(2)} < ${min}`)
      }
    }
    console.log(`contrast ${theme}: ${checked} pairs checked, ${failures.length} below minimum`)
    expect(checked).toBeGreaterThan(100)
    expect(failures).toEqual([])
  })
}
