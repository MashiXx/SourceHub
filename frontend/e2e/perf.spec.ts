// Frontend performance with the dev mock (?bigrepo: 5,000 changed files, 10,000 commits,
// 5,000-line diffs). Numbers go to the console and <E2E_RESULTS or tmp/sourcehub-e2e>/perf.json (docs/perf.md).
// The mock answers in ~30 ms, so these measure the UI, not git/svn.
import { expect, test, type Page } from '@playwright/test'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { tmpdir } from 'node:os'
import { open, scrollToEnd, sidebarNav } from './helpers'

const results: Record<string, unknown> = {}

test.afterAll(() => {
  const out = join(process.env.E2E_RESULTS || join(tmpdir(), 'sourcehub-e2e'), 'perf.json')
  mkdirSync(dirname(out), { recursive: true })
  // Merged: a failing test restarts the worker, which runs afterAll once per worker.
  const prev = existsSync(out) ? JSON.parse(readFileSync(out, 'utf8')) : {}
  writeFileSync(out, JSON.stringify({ ...prev, date: new Date().toISOString(), ...results }, null, 2) + '\n')
  console.log(JSON.stringify(results, null, 2))
})

const round = (n: number) => Math.round(n * 10) / 10
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)]

/** Starts collecting long tasks (> 50 ms) in the page. */
async function watchLongTasks(page: Page) {
  await page.evaluate(() => {
    const w = window as any
    w.__long = []
    if (w.__longObs) w.__longObs.disconnect()
    w.__longObs = new PerformanceObserver((l) => { for (const e of l.getEntries()) w.__long.push(e.duration) })
    w.__longObs.observe({ type: 'longtask' })
  })
}
const longTasks = (page: Page) => page.evaluate(() => {
  const l: number[] = (window as any).__long || []
  return { count: l.length, totalMs: Math.round(l.reduce((a, b) => a + b, 0)), maxMs: Math.round(Math.max(0, ...l)) }
})

/**
 * Scrolls the virtual list's scroller by `step` px per animation frame for `ms` (bouncing at the
 * ends) and reports frame statistics plus the long tasks seen meanwhile.
 */
async function scrollStats(page: Page, listName: string, step = 140, ms = 3000) {
  await watchLongTasks(page)
  const frames = await page.getByRole('listbox', { name: listName, exact: true }).evaluate(async (root, [step, ms]) => {
    const all = [root, ...root.querySelectorAll('*')] as HTMLElement[]
    const el = all.find((e) => e.scrollHeight > e.clientHeight + 1 && getComputedStyle(e).overflowY !== 'visible') ?? root
    const times: number[] = []
    let dir = 1
    const start = performance.now()
    await new Promise<void>((done) => {
      const tick = (t: number) => {
        times.push(t)
        const next = el.scrollTop + dir * step
        if (next <= 0 || next >= el.scrollHeight - el.clientHeight) dir = -dir
        el.scrollTop = next
        if (t - start < ms) requestAnimationFrame(tick)
        else done()
      }
      requestAnimationFrame(tick)
    })
    const gaps = times.slice(1).map((t, i) => t - times[i]).sort((a, b) => a - b)
    const dur = times[times.length - 1] - times[0]
    return {
      rows: root.querySelectorAll('[role="option"]').length,
      scrollHeight: el.scrollHeight,
      fps: (times.length - 1) / (dur / 1000),
      frameP50: gaps[Math.floor(gaps.length * 0.5)],
      frameP95: gaps[Math.floor(gaps.length * 0.95)],
      frameMax: gaps[gaps.length - 1],
      over33ms: gaps.filter((g) => g > 33.4).length,
      frames: gaps.length,
    }
  }, [step, ms] as const)
  const lt = await longTasks(page)
  return {
    fps: round(frames.fps), frameP50Ms: round(frames.frameP50), frameP95Ms: round(frames.frameP95), frameMaxMs: round(frames.frameMax),
    framesOver33ms: frames.over33ms, frames: frames.frames, renderedOptions: frames.rows, longTasks: lt,
  }
}

const heapMB = (page: Page) => page.evaluate(() => {
  const m = (performance as any).memory
  return m ? Math.round(m.usedJSHeapSize / 1e5) / 10 : null
})

test('startup: time to first render', async ({ page }) => {
  const runs: Record<string, number[]> = { welcome: [], repo: [], bigrepo: [] }
  const fcp: Record<string, number[]> = { welcome: [], repo: [], bigrepo: [] }
  for (let i = 0; i < 4; i++) {
    for (const [name, query, ready] of [
      ['welcome', 'welcome', () => Array.from(document.querySelectorAll('main button, button')).some((b) => /Open Folder/.test(b.textContent || ''))],
      ['repo', '', () => document.querySelectorAll('[role="listbox"] [role="option"]').length > 0],
      ['bigrepo', 'bigrepo', () => document.querySelectorAll('[role="listbox"] [role="option"]').length > 0],
    ] as const) {
      await open(page, query, { clock: false })
      const t = await page.waitForFunction(ready === undefined ? () => true : (ready as () => boolean), undefined, { polling: 'raf' })
        .then(() => page.evaluate(() => performance.now()))
      if (i > 0) { // first round warms vite's module cache
        runs[name].push(t)
        fcp[name].push(await page.evaluate(() => performance.getEntriesByName('first-contentful-paint')[0]?.startTime ?? 0))
      }
      expect(t).toBeGreaterThan(0)
    }
  }
  results.startup = Object.fromEntries(Object.keys(runs).map((k) => [k, {
    firstContentfulPaintMs: round(median(fcp[k])),
    firstListRenderedMs: round(median(runs[k])),
    samples: runs[k].map(round),
  }]))
  results.note = 'vite dev server (unbundled ES modules, no minification); a production build starts faster'
})

test('changes list: 5,000 files — render + scroll', async ({ page }) => {
  await open(page, 'bigrepo', { clock: false })
  const list = page.getByRole('listbox', { name: 'Unstaged files', exact: true })
  await expect(list.getByRole('option').first()).toBeVisible()
  results.changesList = { heapMB: await heapMB(page), scroll: await scrollStats(page, 'Unstaged files') }
})

test('history: 10,000 commits — paging + scroll', async ({ page }) => {
  await open(page, 'bigrepo', { clock: false })
  await sidebarNav(page, 'History').click()
  const list = page.getByRole('listbox', { name: 'Commit history' })
  await expect(list.getByRole('option').first()).toBeVisible()
  await watchLongTasks(page)
  const t0 = Date.now()
  // Page in all 20 pages of 500 by scrolling to the end until the oldest commit appears.
  for (let i = 0; i < 40; i++) {
    await scrollToEnd(list)
    if (await list.getByRole('option', { name: /change 1:/ }).count()) break
    await page.waitForTimeout(100)
  }
  await expect(list.getByRole('option', { name: /change 1:/ })).toBeVisible()
  const pagingMs = Date.now() - t0
  const pagingLongTasks = await longTasks(page)
  results.history = { pagesLoaded: 20, allPagesMs: pagingMs, pagingLongTasks, heapMB: await heapMB(page), scroll: await scrollStats(page, 'Commit history') }
})

/** Clicks option `index` and returns ms until an editor shows window.__wantDiff's changes, marked. */
async function timeDiffOpen(page: Page, list: import('@playwright/test').Locator, index: number) {
  return list.getByRole('option').nth(index).evaluate(async (el) => {
    const t0 = performance.now()
    ;(el as HTMLElement).click()
    for (;;) {
      await new Promise((r) => requestAnimationFrame(r))
      const marked = document.querySelector('.cm-changedLine, .cm-insertedLine, .cm-changedText, .cm-deletedLine')
      const want = (window as any).__wantDiff as string
      const shown = Array.from(document.querySelectorAll('.cm-editor')).some((e) => e.textContent?.includes('// changed in ' + want))
      if (marked && shown) return performance.now() - t0
      if (performance.now() - t0 > 15000) return -1
    }
  })
}

test('diff: open a 5,000-line file', async ({ page }) => {
  const cold: number[] = []
  const warm: number[] = []
  const files = ['src/module00/file0000.ts', 'src/module04/file0004.ts', 'src/module08/file0008.ts']
  for (let run = 0; run < 4; run++) {
    await open(page, 'bigrepo', { clock: false })
    const list = page.getByRole('listbox', { name: 'Unstaged files', exact: true })
    await expect(list.getByRole('option').first()).toBeVisible()
    await watchLongTasks(page)
    for (const [k, idx] of [0, 4, 8].entries()) {
      await page.evaluate((p) => { (window as any).__wantDiff = p }, files[k])
      const t = await timeDiffOpen(page, list, idx)
      expect(t).toBeGreaterThan(0)
      ;(k === 0 ? cold : warm).push(t)
      await page.waitForTimeout(250)
    }
    if (run === 3) results.diffLongTasksLastRun = await longTasks(page)
  }
  results.diff5000 = {
    firstOpenAfterLoadMsMedian: round(median(cold.slice(1))),
    nextFileMsMedian: round(median(warm)),
    cold: cold.map(round),
    warm: warm.map(round),
    note: 'click → both editors show the file and a change is marked; includes the mock\'s 30 ms delay. First open includes lazy CodeMirror language loading.',
  }
})

test('memory: visit every tab and view (hidden views stay mounted)', async ({ page }) => {
  await open(page, 'bigrepo', { clock: false })
  await expect(page.getByRole('listbox').first()).toBeVisible()
  const gc = async () => {
    const cdp = await page.context().newCDPSession(page)
    await cdp.send('HeapProfiler.collectGarbage')
    await cdp.detach()
    return heapMB(page)
  }
  const domNodes = () => page.evaluate(() => document.getElementsByTagName('*').length)
  const start = { heapMB: await gc(), domNodes: await domNodes() }
  for (const tab of ['SourceHub', 'web-portal', 'new-thing', 'legacy-svn']) {
    await page.getByRole('tab', { name: new RegExp(tab) }).click()
    await sidebarNav(page, 'History').click()
    await page.waitForTimeout(400)
    await sidebarNav(page, /Local Changes/).click()
    await page.waitForTimeout(400)
  }
  results.memory = { afterLoad: start, afterVisitingAll: { heapMB: await gc(), domNodes: await domNodes() }, tabs: 4, bigrepoTab: 'SourceHub (5,000 files, 1 history page)' }
})
