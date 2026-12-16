// Renders the SourceHub icon SVGs to PNGs with headless Chromium.
// usage: node render.cjs <repoRoot> <outDir>
const path = require('path')
const fs = require('fs')
const root = process.argv[2]
const out = process.argv[3]
const { chromium } = require(path.join(root, 'frontend/node_modules/@playwright/test'))

;(async () => {
  const big = fs.readFileSync(path.join(root, 'build/icon/sourcehub.svg'), 'utf8')
  const small = fs.readFileSync(path.join(root, 'build/icon/sourcehub-small.svg'), 'utf8')
  const browser = await chromium.launch({ channel: 'msedge' })
  const page = await browser.newPage()
  const sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256, 1024]
  for (const s of sizes) {
    const svg = s <= 24 ? small : big
    await page.setViewportSize({ width: s, height: s })
    await page.setContent(`<html><body style="margin:0;background:transparent">${svg.replace('<svg ', `<svg width="${s}" height="${s}" `)}</body></html>`)
    await page.screenshot({ path: path.join(out, `icon-${s}.png`), omitBackground: true, clip: { x: 0, y: 0, width: s, height: s } })
  }
  // Preview sheet: sizes on dark and light title-bar backgrounds.
  const row = (bg) => `<div style="background:${bg};padding:16px;display:flex;gap:20px;align-items:center">` +
    [16, 24, 32, 48, 64, 128].map(s => `<img src="data:image/svg+xml;base64,${Buffer.from(s <= 24 ? small : big).toString('base64')}" width="${s}" height="${s}">`).join('') +
    `<span style="font:13px Segoe UI;color:${bg === '#0f1216' ? '#e4e8ee' : '#1f2328'}">SourceHub</span></div>`
  await page.setViewportSize({ width: 560, height: 330 })
  await page.setContent(`<html><body style="margin:0">${row('#0f1216')}${row('#f3f1ec')}</body></html>`)
  await page.screenshot({ path: path.join(out, 'preview.png') })
  await browser.close()
})()
