// End-to-end tests against the vite dev server + dev mock backend (src/dev-mock.ts).
// Run from frontend/:  npm run e2e            (flows + visual compare + perf)
//                      npm run e2e:update     (rewrite visual baselines)
//                      npm run e2e:perf       (perf measurements only; writes <E2E_RESULTS>/perf.json)
// Env: E2E_PORT (default 5231; an already running vite on that port is reused),
//      E2E_RESULTS (artifacts + perf.json; default <tmp>/sourcehub-e2e),
//      E2E_CHROMIUM (browser executable; default: the cached Chromium 1255 below if present, else Playwright's own).
import { defineConfig, devices } from '@playwright/test'
import { existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const port = Number(process.env.E2E_PORT || 5231)
const cached = join(process.env.LOCALAPPDATA || '', 'ms-playwright', 'chromium-1255', 'chrome-win64', 'chrome.exe')
// Outputs live outside frontend/ so vite's file watcher doesn't reload the page under test.
const resultsDir = process.env.E2E_RESULTS || join(tmpdir(), 'sourcehub-e2e')
const executablePath = process.env.E2E_CHROMIUM || (existsSync(cached) ? cached : undefined)

export default defineConfig({
  testDir: '.',
  outputDir: join(resultsDir, 'artifacts'),
  snapshotPathTemplate: '{testDir}/baselines/{arg}{ext}',
  fullyParallel: false,
  workers: 1, // the perf numbers and the shared mock server stay undisturbed
  retries: 0,
  timeout: 60_000,
  reporter: [['list']],
  expect: {
    timeout: 5_000,
    toHaveScreenshot: { maxDiffPixelRatio: 0.01, threshold: 0.2, animations: 'disabled', caret: 'hide' },
  },
  use: {
    ...devices['Desktop Chrome'],
    baseURL: `http://localhost:${port}/`,
    viewport: { width: 1280, height: 800 },
    deviceScaleFactor: 1,
    launchOptions: executablePath ? { executablePath } : {},
    trace: 'retain-on-failure',
  },
  webServer: {
    command: `npx vite --port ${port} --strictPort`,
    cwd: '..',
    url: `http://localhost:${port}/`,
    reuseExistingServer: true,
    timeout: 60_000,
  },
})
