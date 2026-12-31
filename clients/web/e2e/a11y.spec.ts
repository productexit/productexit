import { adminPage } from './fixtures/admin'
import { scan, scanBoth } from './fixtures/a11y'
import { test, expect } from './fixtures/auth'

// Page-by-page axe scans. Flows with dialogs, forms and the keyboard pass are in
// a11y-flows.spec.ts. The helpers are in fixtures/a11y.ts.

const PUBLIC_PATHS = [
  '/',
  '/listings',
  '/login',
  '/signup',
  '/help',
  '/about',
  '/pricing',
  '/valuation',
  '/sold',
  '/newsletter',
  '/legal/terms',
  '/legal/privacy',
  '/legal/fees',
  '/legal/acceptable_use',
  '/legal/cookies',
]

test.describe('a11y public @a11y', () => {
  for (const path of PUBLIC_PATHS) {
    test(`axe ${path}`, async ({ page }) => {
      await page.goto(path)
      await scanBoth(page, path)
    })
  }

  test('axe listing detail', async ({ page, request }) => {
    const res = await request.get('/api/v1/listings')
    const body = (await res.json()) as { listings?: { path: string }[] }
    const first = body.listings?.[0]
    test.skip(!first, 'no published listing to scan')
    await page.goto(first!.path)
    await scanBoth(page, first!.path)
  })
})

// One test, one login: the login rate limit is per email and IP.
test('a11y signed in: studio, studio listing, deal room @a11y', async ({ seller }) => {
  const { page } = seller
  await page.goto('/studio')
  await scanBoth(page, '/studio')

  const listing = page.locator('a[href^="/studio/listings/"]:not([href$="/new"])').first()
  if ((await listing.count()) > 0) {
    await listing.click()
    await page.waitForURL(/\/studio\/listings\/[^/]+$/)
    await scanBoth(page, page.url())
  }

  await page.goto('/deals')
  await page.waitForLoadState('networkidle')
  const deal = page.locator('a[href^="/deals/"]').first()
  if ((await deal.count()) > 0) {
    await deal.click()
    await page.waitForURL(/\/deals\/[^/]+$/)
    await scanBoth(page, page.url())
  }
})

// Every admin portal section, plus one person and one listing detail page.
const ADMIN_PATHS = [
  '/admin',
  '/admin/listings',
  '/admin/disputes',
  '/admin/reports',
  '/admin/review-reports',
  '/admin/legal',
  '/admin/users',
  '/admin/audit',
  '/admin/proof-of-funds',
  '/admin/channel-reviews',
  '/admin/api-keys',
  '/admin/integrations',
  '/admin/kpis',
  '/admin/settings',
  '/admin/billing',
  '/admin/billing/catalog',
  '/admin/boosts',
  '/admin/boosts?tab=done',
  '/admin/emails',
  '/admin/emails/listing_weekly_report',
  '/admin/emails?tab=design',
  '/admin/emails?tab=deliveries',
  '/admin/newsletter',
  '/admin/waitlist',
  '/admin/valuation-leads',
  '/admin/case-studies',
  '/admin/categories',
  '/admin/referrals',
  '/admin/leads',
  '/admin/reviews',
]

// One login for the portal. The account is the a11y admin (fixtures/admin.ts),
// not a demo user, because admin routes need two-factor on.
test('a11y admin portal @a11y', async ({ browser, baseURL }) => {
  test.setTimeout(180_000)
  const page = await adminPage(browser, baseURL)
  try {
    for (const path of ADMIN_PATHS) {
      await page.goto(path)
      await expect(page.getByRole('navigation', { name: 'Admin' })).toBeVisible()
      await scan(page, path)
    }
    for (const [list, pattern] of [
      ['/admin/users', /\/admin\/users\/[^/]+$/],
      ['/admin/listings', /\/admin\/listings\/[^/]+$/],
      ['/admin/boosts', /\/admin\/boosts\/[^/?]+$/],
    ] as const) {
      await page.goto(list)
      await page.waitForLoadState('networkidle')
      const link = page.locator(`main a[href^="${list}/"]`).first()
      if ((await link.count()) === 0) continue
      // A full load, not a click: the client-side transition fades the whole
      // layout in, and axe reads mid-fade colours as contrast failures.
      await page.goto(await link.getAttribute('href') ?? list)
      await expect(page).toHaveURL(pattern)
      await scan(page, page.url())
    }
  } finally {
    await page.context().close()
  }
})

test('a11y admin email editor: Back asks before unsaved changes are lost @a11y', async ({ browser, baseURL }) => {
  const page = await adminPage(browser, baseURL)
  try {
    let leave = false
    let asked = 0
    page.on('dialog', (d) => {
      asked++
      void (leave ? d.accept() : d.dismiss())
    })
    await page.goto('/admin/emails')
    await page.getByRole('link', { name: 'Weekly listing report' }).click()
    const subject = page.getByLabel('Subject', { exact: true })
    const preview = page.getByTitle('Email preview')
    await expect(preview).toBeAttached()
    const entries = await page.evaluate(() => history.length)
    for (const words of ['One', 'Two']) {
      const shown = page.waitForResponse((r) => r.url().endsWith('/preview') && (r.request().postData() ?? '').includes(`"${words}"`))
      await subject.fill(words)
      await shown
      await expect(preview).toHaveAttribute('srcdoc', new RegExp(`<title>${words}</title>`))
    }
    // A new preview must not become a page to go Back through.
    expect(await page.evaluate(() => history.length)).toBe(entries)
    for (const times of [1, 2]) {
      await page.evaluate(() => history.back())
      await expect.poll(() => asked).toBe(times)
      await expect(page).toHaveURL(/listing_weekly_report$/)
      await expect(subject).toHaveValue('Two')
    }
    leave = true
    await page.evaluate(() => history.back())
    await expect(page).toHaveURL(/\/admin\/emails$/)
    await expect(subject).toHaveCount(0)
  } finally {
    await page.context().close()
  }
})
