import { expect, test, type Page } from '@playwright/test'

// CSP Playwright project (`npm run test:e2e`). Money-flow tests are `@money`
// in money.spec.ts and run only as `npm run test:e2e:money`.
//
// Smoke test for the Content-Security-Policy (epic 27.1). It loads the main
// surfaces and fails on any CSP violation the browser reports, so a policy
// that blocks a script, style, image, frame or request shows up here before
// it reaches users. The policy is enforced.
//
// Needs the stack from playwright.config.ts with the dev seeds (demo login
// priya@productexit.invalid). Environment overrides:
//   E2E_PASSWORD      demo password (default productexit-demo)
//   E2E_VIDEO_PATH    a listing path whose featured video should load (optional)
//   E2E_DEAL_PATH     a deal room path to load instead of the first one in /deals (optional)

const PASSWORD = process.env.E2E_PASSWORD ?? 'productexit-demo'
const VIDEO_PATH = process.env.E2E_VIDEO_PATH
const DEAL_PATH = process.env.E2E_DEAL_PATH

interface Violation {
  directive: string
  blocked: string
  page: string
}

// Recorded before any page script runs, so violations during load are kept.
const recordViolations = () => {
  const w = window as unknown as { __cspViolations: Violation[] }
  w.__cspViolations = []
  document.addEventListener('securitypolicyviolation', (e) => {
    w.__cspViolations.push({
      directive: e.effectiveDirective,
      blocked: e.blockedURI,
      page: location.pathname,
    })
  })
}

async function visit(page: Page, path: string, violations: Violation[]) {
  await page.goto(path, { waitUntil: 'networkidle' })
  // Let lazy routes and TanStack Query requests settle after the first paint.
  await page.waitForLoadState('networkidle')
  const found = await page.evaluate(
    () => (window as unknown as { __cspViolations?: Violation[] }).__cspViolations ?? [],
  )
  violations.push(...found.map((v) => ({ ...v, page: path })))
}

// Finds a live listing path from the public marketplace API.
async function firstListingPath(page: Page): Promise<string> {
  const res = await page.request.get('/api/v1/listings')
  expect(res.ok()).toBeTruthy()
  const match = (await res.text()).match(/\/listings\/[a-z0-9-]+-[0-9a-f]{8}\b/)
  expect(match, 'the marketplace has at least one listing').not.toBeNull()
  return match![0]
}

test('marketplace, listing, deal room and Studio load without CSP violations', async ({ page }) => {
  await page.addInitScript(recordViolations)
  const violations: Violation[] = []

  // Public pages: marketplace, a listing, and its featured video when one is set.
  await visit(page, '/', violations)
  await visit(page, '/listings', violations)
  const listing = await firstListingPath(page)
  await visit(page, listing, violations)
  if (VIDEO_PATH) await visit(page, VIDEO_PATH, violations)

  // Signed-in pages.
  await visit(page, '/login', violations)
  await page.getByLabel('Email').fill('priya@productexit.invalid')
  await page.getByLabel('Password').fill(PASSWORD)
  await page.getByRole('button', { name: 'Log in' }).click()
  await page.waitForURL((url) => !url.pathname.startsWith('/login'))

  await visit(page, '/studio', violations)

  // The first deal room in the demo user's list, unless E2E_DEAL_PATH names one.
  let dealPath = DEAL_PATH
  if (!dealPath) {
    await visit(page, '/deals', violations)
    dealPath = await page.locator('a[href^="/deals/"]').first().getAttribute('href') ?? undefined
    expect(dealPath, 'the demo user has at least one deal').toBeTruthy()
  }
  await visit(page, dealPath!, violations)

  // PDF previews (attachments, NDAs, the data room) are blob URLs in a frame.
  await page.evaluate(async () => {
    const frame = document.createElement('iframe')
    frame.src = URL.createObjectURL(new Blob(['%PDF-1.4'], { type: 'application/pdf' }))
    document.body.append(frame)
    await new Promise((done) => setTimeout(done, 500))
  })
  violations.push(...await page.evaluate(() => (window as unknown as { __cspViolations: Violation[] }).__cspViolations))

  // The policy blocks, rather than only reporting.
  const policy = (await page.request.get('/login')).headers()
  expect(policy['content-security-policy']).toContain("script-src 'self'")
  expect(policy['content-security-policy-report-only']).toBeUndefined()

  expect(violations, JSON.stringify(violations, null, 2)).toEqual([])
})

// nginx decides these statuses, so only the production image can be checked.
test('search engines get a real status and title for each address', async ({ request }) => {
  const missing = await request.get('/no-such-page')
  expect(missing.status()).toBe(404)
  expect(await missing.text()).toContain('<div id="root">')
  expect(missing.headers()['x-content-type-options']).toBe('nosniff')

  for (const path of ['/login', '/studio/listings/new', '/admin/users', '/team/join']) {
    expect((await request.get(path)).status(), path).toBe(200)
  }

  const valuation = await request.get('/valuation')
  expect(valuation.status()).toBe(200)
  expect(await valuation.text()).toContain('<title>What is my SaaS worth?')
})
