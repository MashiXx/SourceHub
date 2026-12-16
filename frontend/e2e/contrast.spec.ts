// WCAG contrast of the theme tokens as the browser resolves them (app.css custom properties on
// <html data-theme>), both themes. Text pairs need ≥ 4.5:1, non-text boundaries/focus ≥ 3:1.
// Tokens a theme doesn't define (or that aren't plain #rrggbb) are skipped, not failed.
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const SURF = ['chrome', 'surface-0', 'surface-1', 'surface-2', 'surface-3', 'surface-raised', 'hover', 'selection', 'row-alt']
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
  ['commit graph lanes (non-text)', Array.from({ length: 8 }, (_, i) => `graph-${i}`), ['surface-0', 'surface-1', 'surface-2', 'hover', 'selection'], 3],
  ['focus ring (non-text)', ['focus-ring'], [...SURF, 'diff-gutter'], 3],
  ['control border (non-text)', ['border-strong'], ['surface-0', 'surface-1', 'surface-2', 'surface-raised'], 3],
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

// Composited states, measured on the real DOM: each element's text color against the background it
// actually sits on (all translucent ancestor fills — hover, selection, color-mix tints, the modal
// scrim — alpha-composited top-down, colors normalized through a canvas so oklab()/color-mix() work).
type Probe = { label: string; ratio: number; min: number }

async function probe(page: Page, label: string, selector: string, min = 4.5): Promise<Probe[]> {
  return page.evaluate(
    ({ label, selector, min }) => {
      const cv = document.createElement('canvas')
      cv.width = cv.height = 1
      const cx = cv.getContext('2d', { willReadFrequently: true })!
      const rgba = (css: string): [number, number, number, number] => {
        cx.clearRect(0, 0, 1, 1)
        cx.fillStyle = '#000'
        cx.fillStyle = css
        cx.fillRect(0, 0, 1, 1)
        const d = cx.getImageData(0, 0, 1, 1).data
        return [d[0], d[1], d[2], d[3] / 255]
      }
      const over = (top: number[], under: number[]) => [0, 1, 2].map((i) => top[i] * top[3] + under[i] * (1 - top[3]))
      const bgOf = (el: Element) => {
        const chain: Element[] = []
        for (let e: Element | null = el; e; e = e.parentElement) chain.unshift(e)
        let c = [255, 255, 255]
        for (const e of chain) {
          const bg = rgba(getComputedStyle(e).backgroundColor)
          if (bg[3] > 0) c = over(bg, c)
        }
        // A fixed overlay (modal scrim) that does not contain the element sits on top of it.
        return c
      }
      const lum = (c: number[]) => {
        const v = c.map((x) => x / 255).map((x) => (x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
        return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]
      }
      const ratio = (a: number[], b: number[]) => {
        const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p)
        return (x + 0.05) / (y + 0.05)
      }
      const out: { label: string; ratio: number; min: number }[] = []
      for (const el of document.querySelectorAll(selector)) {
        if (!(el as HTMLElement).offsetParent && getComputedStyle(el).position !== 'fixed') continue
        if (!el.textContent?.trim()) continue
        const bg = bgOf(el)
        const fg = over(rgba(getComputedStyle(el).color), bg)
        out.push({ label: `${label} «${el.textContent.trim().slice(0, 24)}»`, ratio: ratio(fg, bg), min })
      }
      return out
    },
    { label, selector, min },
  )
}

/** Effective color of a fixed overlay (scrim) composited over a token color. */
async function scrimOver(page: Page, overlay: string, token: string) {
  return page.evaluate(
    ({ overlay, token }) => {
      const cv = document.createElement('canvas')
      cv.width = cv.height = 1
      const cx = cv.getContext('2d', { willReadFrequently: true })!
      cx.fillStyle = getComputedStyle(document.documentElement).getPropertyValue('--' + token).trim()
      cx.fillRect(0, 0, 1, 1)
      cx.fillStyle = getComputedStyle(document.querySelector(overlay)!).backgroundColor
      cx.fillRect(0, 0, 1, 1)
      const d = cx.getImageData(0, 0, 1, 1).data
      return '#' + [d[0], d[1], d[2]].map((x) => x.toString(16).padStart(2, '0')).join('')
    },
    { overlay, token },
  )
}

const failed = (ps: Probe[]) => ps.filter((p) => p.ratio < p.min).map((p) => `${p.label} = ${p.ratio.toFixed(2)} < ${p.min}`)

for (const theme of ['dark', 'light'] as const) {
  test(`composited contrast ${theme}`, async ({ page }) => {
    await open(page, `theme=${theme}`)
    const probes: Probe[] = []
    const list = page.getByRole('listbox', { name: 'Unstaged files', exact: true })
    const row = list.getByRole('option', { name: /app\.go/ })

    // Selected row + pointer hover (selection wins over hover), incl. status letter and row action.
    await row.click()
    await row.hover()
    probes.push(...(await probe(page, 'selected+hover row', '[role="listbox"] [role="option"][aria-selected="true"] span, [role="option"][aria-selected="true"] button')))

    // Plain row under hover (muted directory text on the hover wash).
    await list.getByRole('option', { name: /go\.sum/ }).hover()
    probes.push(...(await probe(page, 'hover row', '[role="option"]:hover span')))

    // Keyboard focus on the selected row: its 2px inset focus bar against the selection fill.
    await list.focus()
    const bar = await page.evaluate(() => {
      const r = document.querySelector('[role="listbox"]:focus-within [role="option"].focused') as HTMLElement | null
      if (!r) return null
      const cs = getComputedStyle(r)
      return { shadow: cs.boxShadow, bg: cs.backgroundColor }
    })
    expect(bar?.shadow ?? '').toContain('inset')
    const tok = await tokens(page, ['focus-ring', 'selection', 'text-muted', 'row-alt', 'surface-0', 'surface-1', 'surface-raised'])
    const fr = ratio(tok['focus-ring'], tok.selection)
    probes.push({ label: 'focus bar on selection', ratio: fr, min: 3 })
    probes.push({ label: 'muted on row-alt', ratio: ratio(tok['text-muted'], tok['row-alt']), min: 4.5 })

    // Sidebar (frame) and history metadata on the content surface.
    probes.push(...(await probe(page, 'sidebar', 'nav button span, aside .section-label')))
    await sidebarNavLocal(page)
    probes.push(...(await probe(page, 'history row', '[aria-label="Commit history"] [role="option"] div, [aria-label="Commit history"] [role="option"] .ref-chip')))

    // Modal: dialog text on its card, and the card set off from the scrimmed window behind it.
    await page.getByRole('menuitem', { name: 'Help' }).click()
    await page.getByRole('menuitem', { name: /About SourceHub/ }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    probes.push(...(await probe(page, 'dialog', '[role="dialog"] h2, [role="dialog"] p, [role="dialog"] div, [role="dialog"] button')))
    const overlay = '.bg-scrim'
    for (const under of ['surface-0', 'surface-1']) {
      const backdrop = await scrimOver(page, overlay, under)
      // Non-text: the dialog surface must stand apart from the dimmed window (≥ 1.2:1 luminance step).
      probes.push({ label: `dialog card vs scrim over ${under} (${backdrop})`, ratio: ratio(tok['surface-raised'], backdrop), min: 1.2 })
    }

    console.log(`composited ${theme}: ${probes.length} probes; min ${Math.min(...probes.map((p) => p.ratio)).toFixed(2)}`)
    expect(probes.length).toBeGreaterThan(20)
    expect(failed(probes)).toEqual([])
  })

  test(`composited contrast ${theme}: tinted notices`, async ({ page }) => {
    await open(page, `welcome&nogit&theme=${theme}`)
    // The git-missing notice uses a translucent semantic tint (bg-modified/10) over the frame.
    await expect(page.locator('.bg-modified\\/10').first()).toBeVisible()
    const probes = await probe(page, 'git notice', '.bg-modified\\/10 div')
    expect(probes.length).toBeGreaterThan(0)
    expect(failed(probes)).toEqual([])
  })
}

async function sidebarNavLocal(page: Page) {
  await page.getByRole('navigation').getByRole('button', { name: 'History' }).click()
  await expect(page.getByRole('listbox', { name: 'Commit history' }).getByRole('option').first()).toBeVisible()
}
