#!/usr/bin/env node
// Renders the social profile images in docs/social from the logo mark
// (public/brand/mark.svg) and the same tokens as brand-assets.mjs.
//
//   cd clients/web && node scripts/social-assets.mjs
//
// Outputs (docs/social/):
//   profile.png          1000x1000, mark inside the circle crop every network applies
//   cover-x.png          1500x500   X / Twitter header
//   cover-linkedin.png   1584x396   LinkedIn company page cover
//   cover-facebook.png   1640x624   Facebook page cover (2x of 820x312)
// Covers keep the copy centred: networks crop the sides on mobile and lay the
// profile picture over the bottom-left corner.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const outDir = resolve(root, '../../docs/social')

const PLATE = '#0E1024'
const BRAND_300 = '#b8a6fd'
const BRAND_600 = '#5b2fe0'
const WHITE = '#FFFFFF'

// Copy: matches the default OG card (brand-assets.mjs) and seo.go.
const HEADLINE = 'Buy and sell software and SaaS businesses'
const POINTS = ['Verified figures', 'Escrow-protected payment', 'Guided handover']

const markSVG = readFileSync(join(root, 'public', 'brand', 'mark.svg'), 'utf8')
const markPath = /\sd="([^"]+)"/s.exec(markSVG)[1].replace(/\s+/g, ' ').trim()
const viewBox = /viewBox="([^"]+)"/.exec(markSVG)[1]
const mark = (fill) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${viewBox}"><path fill="${fill}" fill-rule="evenodd" d="${markPath}"/></svg>`

const inter = readFileSync(
  join(root, 'node_modules/@fontsource-variable/inter/files/inter-latin-wght-normal.woff2'),
).toString('base64')
const fontCSS = `@font-face{font-family:'Inter Variable';font-weight:100 900;src:url(data:font/woff2;base64,${inter}) format('woff2');}`

function base(width, height, extraCSS, body) {
  return `<!doctype html><html><head><style>${fontCSS}
  *{margin:0;padding:0;box-sizing:border-box}
  html,body{width:${width}px;height:${height}px;overflow:hidden}
  body{background:${PLATE};font-family:'Inter Variable',sans-serif;color:${WHITE};position:relative;
    -webkit-font-smoothing:antialiased}
  ${extraCSS}</style></head><body>${body}</body></html>`
}

function profileHTML(size) {
  // The mark is 0.62 of the side, so its diagonal stays inside a centred circle crop.
  return base(
    size,
    size,
    `.glow{position:absolute;inset:0;background:
      radial-gradient(${size * 0.62}px ${size * 0.62}px at 50% 112%, ${BRAND_600}8c, transparent 70%),
      radial-gradient(${size * 0.5}px ${size * 0.4}px at 50% -10%, ${BRAND_600}33, transparent 70%)}
    .mark{position:absolute;left:50%;top:50%;width:${size * 0.62}px;transform:translate(-50%,-50%)}
    .mark svg{display:block;width:100%;height:auto}`,
    `<div class="glow"></div><div class="mark">${mark(WHITE)}</div>`,
  )
}

/**
 * A cover. `scale` sizes the type against a 500 px-tall X header; `gap` is the
 * space between headline and chips.
 */
function coverHTML(width, height, { scale, headlineWidth }) {
  const s = (n) => Math.round(n * scale)
  const chips = POINTS.map((p) => `<li>${p}</li>`).join('')
  return base(
    width,
    height,
    `.glow{position:absolute;inset:0;background:
      radial-gradient(${width * 0.42}px ${height * 1.1}px at 100% 110%, ${BRAND_600}80, transparent 70%),
      radial-gradient(${width * 0.36}px ${height * 0.9}px at 0% -10%, ${BRAND_600}40, transparent 70%)}
    .grid{position:absolute;inset:0;opacity:.07;background-image:
      linear-gradient(${WHITE} 1px, transparent 1px),linear-gradient(90deg, ${WHITE} 1px, transparent 1px);
      background-size:${s(44)}px ${s(44)}px;background-position:center;
      mask-image:radial-gradient(closest-side at 50% 50%, transparent 35%, #000 100%)}
    .wrap{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center}
    .lockup{display:flex;align-items:center;gap:${s(14)}px;margin-bottom:${s(26)}px}
    .lockup svg{height:${s(34)}px;width:auto;display:block}
    .word{font-size:${s(28)}px;font-weight:700;letter-spacing:-0.035em;line-height:1}
    h1{font-size:${s(58)}px;font-weight:700;letter-spacing:-0.035em;line-height:1.06;max-width:${headlineWidth}px}
    ul{list-style:none;display:flex;gap:${s(12)}px;margin-top:${s(30)}px}
    li{font-size:${s(20)}px;font-weight:500;color:${BRAND_300};padding:${s(8)}px ${s(16)}px;border-radius:999px;
      border:1.5px solid ${BRAND_300}59;background:${BRAND_600}26;letter-spacing:-0.01em}`,
    `<div class="glow"></div><div class="grid"></div>
    <div class="wrap">
      <div class="lockup">${mark(WHITE)}<span class="word">Product Exit</span></div>
      <h1>${HEADLINE}</h1>
      <ul>${chips}</ul>
    </div>`,
  )
}

const browser = await chromium.launch()
const page = await browser.newPage({ deviceScaleFactor: 1 })
async function shoot(html, width, height) {
  await page.setViewportSize({ width, height })
  await page.setContent(html, { waitUntil: 'load' })
  await page.evaluate(() => document.fonts.ready)
  return page.screenshot({ type: 'png', clip: { x: 0, y: 0, width, height } })
}

const out = {
  'profile.png': await shoot(profileHTML(1000), 1000, 1000),
  'cover-x.png': await shoot(coverHTML(1500, 500, { scale: 1, headlineWidth: 760 }), 1500, 500),
  // LinkedIn is very wide and short: one line of headline, no lockup room to spare.
  'cover-linkedin.png': await shoot(coverHTML(1584, 396, { scale: 0.78, headlineWidth: 1100 }), 1584, 396),
  'cover-facebook.png': await shoot(coverHTML(1640, 624, { scale: 1.2, headlineWidth: 900 }), 1640, 624),
}
await browser.close()

mkdirSync(outDir, { recursive: true })
for (const [name, data] of Object.entries(out)) {
  writeFileSync(join(outDir, name), data)
  console.log(`wrote docs/social/${name} (${data.length} bytes)`)
}
