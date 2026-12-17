// Longest main-thread task while opening a diff (?bigrepo mock: 5,000-line files) and near-limit
// (2 MB) inputs. Measured from a Chromium trace: every top-level task (RunTask) on the page's
// renderer main thread between the click and the diff being shown, i.e. the same tasks the
// Long Tasks API reports, but with their real durations even under 50 ms. Numbers: docs/perf.md.
//
// CodeMirror's background syntax parser runs in requestIdleCallback slices (up to 100 ms) that
// stop as soon as input is pending (navigator.scheduling.isInputPending), so they don't delay
// clicks or keys; they are reported separately (idleParseMaxMs) and not asserted.
import { expect, test, type Browser, type Page } from '@playwright/test'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { tmpdir } from 'node:os'
import { open } from './helpers'

const results: Record<string, unknown> = {}
test.afterAll(() => {
  const out = join(process.env.E2E_RESULTS || join(tmpdir(), 'sourcehub-e2e'), 'perf.json')
  mkdirSync(dirname(out), { recursive: true })
  const prev = existsSync(out) ? JSON.parse(readFileSync(out, 'utf8')) : {}
  writeFileSync(out, JSON.stringify({ ...prev, date: new Date().toISOString(), ...results }, null, 2) + '\n')
  console.log(JSON.stringify(results, null, 2))
})

const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)]
const r1 = (x: number) => Math.round(x * 10) / 10

interface TaskStats {
  /** Longest task on the renderer main thread, idle-time parser slices excluded (ms). */
  longestTaskMs: number
  /** Tasks over 50 ms (idle slices excluded). */
  over50: number
  /** Longest requestIdleCallback task (CodeMirror background parsing; yields to input). */
  idleParseMaxMs: number
}

/** Runs `action` while tracing and returns main-thread task statistics. */
async function traced(browser: Browser, page: Page, action: () => Promise<void>): Promise<TaskStats> {
  await browser.startTracing(page, { categories: ['devtools.timeline', 'disabled-by-default-devtools.timeline'] })
  await action()
  const ev = JSON.parse((await browser.stopTracing()).toString()).traceEvents as any[]
  const mains = new Set(
    ev.filter((e) => e.ph === 'M' && e.name === 'thread_name' && e.args?.name === 'CrRendererMain').map((e) => `${e.pid}:${e.tid}`),
  )
  const onMain = (e: any) => mains.has(`${e.pid}:${e.tid}`)
  const tasks = ev.filter((e) => e.name === 'RunTask' && e.dur && onMain(e))
  const idle = ev.filter((e) => e.name === 'FireIdleCallback' && onMain(e))
  const isIdle = (t: any) => idle.some((i) => i.ts >= t.ts && i.ts < t.ts + t.dur && i.dur > t.dur * 0.8)
  const busy = tasks.filter((t) => !isIdle(t)).map((t) => t.dur / 1000)
  return {
    longestTaskMs: r1(Math.max(0, ...busy)),
    over50: busy.filter((d) => d > 50).length,
    idleParseMaxMs: r1(Math.max(0, ...idle.map((i) => (i.dur ?? 0) / 1000))),
  }
}

/** Clicks the file at `index` and waits until the diff editors show `want` with a marked change. */
async function openDiff(page: Page, index: number, want: string) {
  await page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option').nth(index).click()
  await page.waitForFunction(
    (want) =>
      !!document.querySelector('.cm-changedLine, .cm-insertedLine, .cm-changedText, .cm-deletedLine') &&
      Array.from(document.querySelectorAll('.cm-editor')).some((e) => e.textContent?.includes(want)),
    want,
    { timeout: 15_000 },
  )
  await page.waitForTimeout(300) // first paint, language upgrade
}

const file = (i: number) => `src/module${String(i % 50).padStart(2, '0')}/file${String(i).padStart(4, '0')}.ts`

test('diff: longest main-thread task while opening a 5,000-line diff', async ({ page, browser }) => {
  await open(page, 'bigrepo', { clock: false })
  await expect(page.getByRole('listbox', { name: 'Changes', exact: true }).getByRole('option').first()).toBeVisible()
  // Warm-up: lazy CodeMirror language chunk and worker startup (vite dev server, unbundled).
  await openDiff(page, 0, '// changed in ' + file(0))
  const runs: TaskStats[] = []
  for (const idx of [4, 8, 12, 16, 20]) runs.push(await traced(browser, page, () => openDiff(page, idx, '// changed in ' + file(idx))))
  const longest = runs.map((r) => r.longestTaskMs)
  results.diff5000LongestTask = {
    medianMs: median(longest),
    maxMs: Math.max(...longest),
    samples: longest,
    idleParseMaxMs: Math.max(...runs.map((r) => r.idleParseMaxMs)),
    note: 'renderer main-thread tasks from click to diff shown (warm, split mode); idle-time parser slices excluded',
  }
  expect(median(longest)).toBeLessThan(50)
})

test('diff: near-limit 2 MB inputs keep the UI thread bounded and disclose simplification', async ({ page, browser }) => {
  await open(page, '', { clock: false })
  const list = page.getByRole('listbox', { name: 'Changes', exact: true })
  const out: Record<string, unknown> = {}
  for (const [k, kind] of (['repetitive', 'different'] as const).entries()) {
    await page.evaluate((kind) => {
      const make = (side: string) => {
        const lines: string[] = []
        let size = 0
        for (let i = 0; size < 1_000_000; i++) {
          const l =
            kind === 'repetitive'
              ? side === 'b' && i % 97 === 0
                ? `  value = compute(${i}) // edited\n`
                : '  value = compute(x) + 1;\n'
              : `${side}${i.toString(36)} ${((i * 2654435761) % 1e9).toString(16)} lorem ipsum dolor\n`
          lines.push(l)
          size += l.length
        }
        return lines.join('')
      }
      const a = make('a')
      const b = make('b')
      ;(window as any).go.app.App.FileDiff = (_id: string, r: any) =>
        new Promise((res) => setTimeout(() => res({ path: r.path, old: a, new: b, binary: false, tooLarge: false }), 30))
    }, kind)
    const stats = await traced(browser, page, async () => {
      await list.getByRole('option').nth(k === 0 ? 0 : 2).click()
      await expect(page.locator('[data-dock-panel="diff"]').locator('.diff-stats')).toBeVisible({ timeout: 15_000 })
      await expect(page.locator('[data-dock-panel="diff"]').locator('.cm-editor').first()).toBeVisible()
      await page.waitForTimeout(300)
    })
    const coarse = await page.locator('[data-dock-panel="diff"]').locator('.diff-notice').isVisible()
    out[kind] = { ...stats, coarse }
    if (kind === 'different') await expect(page.locator('[data-dock-panel="diff"]').locator('.diff-notice')).toHaveText(/Simplified diff/)
    else expect(coarse).toBe(false)
    // The diff itself runs in the worker; what remains is CodeMirror building and measuring two
    // ~40,000-line editors (cold, first diff in the page). Bounded, not under 50 ms: see docs/perf.md.
    expect(stats.longestTaskMs).toBeLessThan(150)
  }
  results.diffNearLimit2MB = { ...out, note: 'mock FileDiff returns ~1 MB per side (2 MB total); click → editors + stats shown' }
})
