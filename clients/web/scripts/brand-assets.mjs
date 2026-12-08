#!/usr/bin/env node
// Regenerates the brand files in public/ from the logo mark (public/brand/mark.svg)
// and the design tokens (navy plate #0E1024 used by the app icon and dark lockup,
// brand purples and ink from src/index.css, Inter from @fontsource-variable/inter).
//
//   cd clients/web && node scripts/brand-assets.mjs [--preview <dir>]
//
// Renders with Playwright's Chromium (already a devDependency; run
// `npx playwright install chromium` once if it is missing). Outputs:
//   public/og-default.png          1200x630 default link preview
//   public/favicon.svg             rounded plate, scalable
//   public/favicon.ico             16, 32 and 48 px PNGs in one ICO
//   public/apple-touch-icon.png    180x180, full bleed (iOS rounds it)
//   public/icon-192.png, icon-512.png       manifest icons, purpose "any"
//   public/icon-maskable-512.png   manifest icon, purpose "maskable" (mark inside the 80% safe zone)
//   ../../server/internal/service/og_mark.png  white mark, 36 px tall, embedded by the
//                                 per-listing OG renderer (service/og.go)
// Change the mark or the copy below, rerun, and look at every file before committing.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const pub = join(root, 'public')
const previewArg = process.argv.indexOf('--preview')
const previewDir = previewArg > 0 ? resolve(process.argv[previewArg + 1]) : null

// Tokens. PLATE matches the app icon and logo-dark.svg; the rest are src/index.css.
const PLATE = '#0E1024'
const BRAND_300 = '#b8a6fd'
const BRAND_600 = '#5b2fe0'
const WHITE = '#FFFFFF'

// Copy: matches index.html's title and the defaults in server/internal/service/seo.go.
const OG_HEADLINE = 'Buy and sell software and SaaS businesses'
const OG_POINTS = ['Verified figures', 'Escrow-protected payment', 'Guided handover']

// The mark's path and viewBox come from the hand-drawn source so a new logo flows through.
const markSVG = readFileSync(join(pub, 'brand', 'mark.svg'), 'utf8')
const markPath = /\sd="([^"]+)"/s.exec(markSVG)[1].replace(/\s+/g, ' ').trim()
const [vbX, vbY, vbW, vbH] = /viewBox="([^"]+)"/.exec(markSVG)[1].split(/\s+/).map(Number)

/** The mark as an SVG <g>, scaled to `width` px wide and centred on (cx, cy). */
function markGroup(cx, cy, width, fill) {
  const k = width / vbW
  const tx = cx - (vbX + vbW / 2) * k
  const ty = cy - (vbY + vbH / 2) * k
  return `<g transform="translate(${r(tx)} ${r(ty)}) scale(${r(k)})"><path fill="${fill}" fill-rule="evenodd" d="${markPath}"/></g>`
}
const r = (n) => Math.round(n * 1000) / 1000

/**
 * A square icon. `markShare` is the mark's width as a share of the side;
 * `radius` is the plate's corner radius as a share (0 = full bleed).
 */
function iconSVG(size, { markShare, radius, title = true }) {
  const rx = radius ? ` rx="${r(size * radius)}"` : ''
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size} ${size}" width="${size}" height="${size}"${title ? ' role="img" aria-label="Product Exit"' : ''}>`,
    title ? '<title>Product Exit</title>' : '',
    `<rect width="${size}" height="${size}"${rx} fill="${PLATE}"/>`,
    markGroup(size / 2, size / 2, size * markShare, WHITE),
    '</svg>',
  ].join('')
}

const interCSS = ['wght-normal']
  .map((v) => {
    const file = join(root, 'node_modules/@fontsource-variable/inter/files', `inter-latin-${v}.woff2`)
    const data = readFileSync(file).toString('base64')
    return `@font-face{font-family:'Inter Variable';font-weight:100 900;src:url(data:font/woff2;base64,${data}) format('woff2');}`
  })
  .join('')

function ogHTML() {
  const points = OG_POINTS.map((p) => `<li>${p}</li>`).join('')
  return `<!doctype html><html><head><style>${interCSS}
  *{margin:0;padding:0;box-sizing:border-box}
  html,body{width:1200px;height:630px;overflow:hidden}
  body{background:${PLATE};font-family:'Inter Variable',sans-serif;color:${WHITE};position:relative;
    -webkit-font-smoothing:antialiased}
  .glow{position:absolute;inset:0;background:
    radial-gradient(620px 520px at 1120px 640px, ${BRAND_600}73, transparent 70%),
    radial-gradient(420px 360px at 1180px 40px, ${BRAND_600}2e, transparent 70%)}
  .grid{position:absolute;inset:0;opacity:.07;background-image:
    linear-gradient(${WHITE} 1px, transparent 1px),linear-gradient(90deg, ${WHITE} 1px, transparent 1px);
    background-size:48px 48px;mask-image:linear-gradient(115deg, transparent 35%, #000 100%)}
  .wrap{position:absolute;left:88px;right:88px;top:82px;bottom:78px;display:flex;flex-direction:column}
  .lockup{display:flex;align-items:center;gap:24px}
  .lockup svg{height:62px;width:auto;display:block}
  .word{font-size:50px;font-weight:700;letter-spacing:-0.035em;line-height:1}
  h1{margin-top:auto;font-size:76px;font-weight:700;letter-spacing:-0.035em;line-height:1.04;max-width:900px}
  ul{list-style:none;display:flex;gap:16px;margin-top:40px}
  li{font-size:26px;font-weight:500;color:${BRAND_300};padding:10px 20px;border-radius:999px;
    border:1.5px solid ${BRAND_300}59;background:${BRAND_600}26;letter-spacing:-0.01em}
  </style></head><body><div class="glow"></div><div class="grid"></div>
  <div class="wrap">
    <div class="lockup">
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="${vbX} ${vbY} ${vbW} ${vbH}"><path fill="${WHITE}" fill-rule="evenodd" d="${markPath}"/></svg>
      <span class="word">Product Exit</span>
    </div>
    <h1>${OG_HEADLINE}</h1>
    <ul>${points}</ul>
  </div></body></html>`
}

/** ICO with PNG payloads (supported by every browser that asks for /favicon.ico). */
function ico(pngs) {
  const header = Buffer.alloc(6)
  header.writeUInt16LE(0, 0)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(pngs.length, 4)
  const dir = Buffer.alloc(16 * pngs.length)
  let offset = 6 + dir.length
  pngs.forEach(({ size, data }, i) => {
    const o = i * 16
    dir.writeUInt8(size >= 256 ? 0 : size, o)
    dir.writeUInt8(size >= 256 ? 0 : size, o + 1)
    dir.writeUInt8(0, o + 2)
    dir.writeUInt8(0, o + 3)
    dir.writeUInt16LE(1, o + 4)
    dir.writeUInt16LE(32, o + 6)
    dir.writeUInt32LE(data.length, o + 8)
    dir.writeUInt32LE(offset, o + 12)
    offset += data.length
  })
  return Buffer.concat([header, dir, ...pngs.map((p) => p.data)])
}

const browser = await chromium.launch()
const page = await browser.newPage({ deviceScaleFactor: 1 })

async function shoot(html, width, height, transparent) {
  await page.setViewportSize({ width, height })
  await page.setContent(html, { waitUntil: 'load' })
  await page.evaluate(() => document.fonts.ready)
  return page.screenshot({ type: 'png', omitBackground: transparent, clip: { x: 0, y: 0, width, height } })
}
const page0 = (svg, size) =>
  `<!doctype html><html><head><style>*{margin:0}html,body{width:${size}px;height:${size}px;background:transparent}svg{display:block}</style></head><body>${svg}</body></html>`
async function icon(size, opts, transparent) {
  return shoot(page0(iconSVG(size, { ...opts, title: false }), size), size, size, transparent)
}

// Rounded plate for "any" icons and the favicon; small sizes use a larger mark
// and tighter corners so it stays legible in a browser tab.
const ROUNDED = { markShare: 0.7, radius: 0.226 }
const SMALL = { markShare: 0.9, radius: 0.2 }
// At 16 px every pixel counts: the mark nearly fills the tile.
const TINY = { markShare: 0.96, radius: 0.15 }
const FULL = { markShare: 0.7, radius: 0 }
// Maskable: launchers crop to a circle of 80% of the side, so the mark's
// diagonal must stay inside it (0.62 wide is ~0.70 diagonal, inside 0.8).
const MASKABLE = { markShare: 0.62, radius: 0 }

const out = {
  'og-default.png': await shoot(ogHTML(), 1200, 630, false),
  'apple-touch-icon.png': await icon(180, FULL, false),
  'icon-192.png': await icon(192, ROUNDED, true),
  'icon-512.png': await icon(512, ROUNDED, true),
  'icon-maskable-512.png': await icon(512, MASKABLE, false),
  'favicon.ico': ico([
    { size: 16, data: await icon(16, TINY, true) },
    { size: 32, data: await icon(32, SMALL, true) },
    { size: 48, data: await icon(48, SMALL, true) },
  ]),
  'favicon.svg': Buffer.from(iconSVG(256, ROUNDED) + '\n'),
}

// The per-listing OG card draws this mark beside "Product Exit" (Go has no SVG renderer).
const OG_MARK_HEIGHT = 36
const ogMarkWidth = Math.round((OG_MARK_HEIGHT * vbW) / vbH)
const ogMark = await shoot(
  `<!doctype html><html><head><style>*{margin:0}html,body{background:transparent}svg{display:block}</style></head><body>` +
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vbX} ${vbY} ${vbW} ${vbH}" width="${ogMarkWidth}" height="${OG_MARK_HEIGHT}" preserveAspectRatio="xMidYMid meet">` +
    `<path fill="${WHITE}" fill-rule="evenodd" d="${markPath}"/></svg></body></html>`,
  ogMarkWidth,
  OG_MARK_HEIGHT,
  true,
)
writeFileSync(join(root, '../../server/internal/service/og_mark.png'), ogMark)
console.log(`wrote server/internal/service/og_mark.png (${ogMark.length} bytes)`)

for (const [name, data] of Object.entries(out)) {
  writeFileSync(join(pub, name), data)
  console.log(`wrote public/${name} (${data.length} bytes)`)
}

if (previewDir) {
  mkdirSync(previewDir, { recursive: true })
  for (const [name, data] of Object.entries(out)) writeFileSync(join(previewDir, name), data)
  // Small-size previews, upscaled with nearest-neighbour so pixels are visible.
  const p2 = await browser.newPage()
  for (const s of [16, 32, 48]) {
    const png = (await icon(s, s === 16 ? TINY : SMALL, true)).toString('base64')
    await p2.setViewportSize({ width: s * 8, height: s * 8 })
    await p2.setContent(
      `<body style="margin:0;background:#ddd"><img src="data:image/png;base64,${png}" style="width:${s * 8}px;image-rendering:pixelated"></body>`,
    )
    writeFileSync(join(previewDir, `favicon-${s}-x8.png`), await p2.screenshot())
  }
  // The OG card at the size a chat app shows it.
  await p2.setViewportSize({ width: 400, height: 210 })
  await p2.setContent(
    `<body style="margin:0"><img src="data:image/png;base64,${out['og-default.png'].toString('base64')}" style="width:400px"></body>`,
  )
  writeFileSync(join(previewDir, 'og-default-400w.png'), await p2.screenshot())
  console.log(`previews in ${previewDir}`)
}
await browser.close()
