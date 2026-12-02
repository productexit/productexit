import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { adminPage } from './fixtures/admin'
import { test, expect } from './fixtures/auth'

// Automated WCAG 2.1 A/AA scan. Fails on serious and critical violations only.
// This does not replace a manual screen reader and keyboard pass.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']

async function scan(page: Page, label: string) {
  await page.waitForLoadState('networkidle')
  // Page transitions fade content in; scanning mid-fade reports false contrast
  // failures. Wait for finite animations to end (skeleton shimmers loop).
  await page.waitForFunction(() =>
    document.getAnimations().every((a) => a.playState !== 'running' || a.effect?.getTiming().iterations === Infinity),
  )
  const { violations } = await new AxeBuilder({ page }).withTags(TAGS).analyze()
  const blocking = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')
  const summary = blocking.map(
    (v) =>
      `${v.id} (${v.impact}): ${v.help}\n` +
      v.nodes.slice(0, 3).map((n) => `    ${n.target.join(' ')}`).join('\n'),
  )
  expect.soft(summary, label).toEqual([])
}

const PUBLIC_PATHS = [
  '/',
  '/login',
  '/signup',
  '/help',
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
      await scan(page, path)
    })
  }

  test('axe listing detail', async ({ page, request }) => {
    const res = await request.get('/api/v1/listings')
    const body = (await res.json()) as { listings?: { path: string }[] }
    const first = body.listings?.[0]
    test.skip(!first, 'no published listing to scan')
    await page.goto(first!.path)
    await scan(page, first!.path)
  })
})

// One test, one login: the login rate limit is per email and IP.
test('a11y signed in: studio, studio listing, deal room @a11y', async ({ seller }) => {
  const { page } = seller
  await page.goto('/studio')
  await scan(page, '/studio')

  const listing = page.locator('a[href^="/studio/listings/"]:not([href$="/new"])').first()
  if ((await listing.count()) > 0) {
    await listing.click()
    await page.waitForURL(/\/studio\/listings\/[^/]+$/)
    await scan(page, page.url())
  }

  await page.goto('/deals')
  await page.waitForLoadState('networkidle')
  const deal = page.locator('a[href^="/deals/"]').first()
  if ((await deal.count()) > 0) {
    await deal.click()
    await page.waitForURL(/\/deals\/[^/]+$/)
    await scan(page, page.url())
  }
})

// Every admin portal section, plus one person and one listing detail page.
const ADMIN_PATHS = [
  '/admin/listings',
  '/admin/disputes',
  '/admin/reports',
  '/admin/review-reports',
  '/admin/legal',
  '/admin/users',
  '/admin/audit',
  '/admin/proof-of-funds',
  '/admin/api-keys',
  '/admin/integrations',
  '/admin/kpis',
  '/admin/settings',
  '/admin/billing',
  '/admin/billing/catalog',
  '/admin/emails',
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
