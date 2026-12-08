import { expect, test, type Browser, type Page } from '@playwright/test'
import { api, productOf, record, requireOk, str } from './fixtures/api'
import { deleteProduct } from './fixtures/db'
import { publishBasicListing } from './fixtures/listing'

// Onboarding panels for a brand-new buyer and seller (`npx playwright test
// --project=onboarding`). Needs `make dev`: SKIP_EMAIL_VERIFICATION=true and no
// Turnstile, like the money tests. Platform settings are never changed here,
// because other people share the dev database: the review-mode and KYC copy is
// checked by answering GET /api/v1/settings in the browser only.

type Fresh = { page: Page; token: string }

async function signUp(browser: Browser, baseURL: string | undefined, label: string): Promise<Fresh> {
  const context = await browser.newContext({ baseURL })
  const page = await context.newPage()
  const settings = await api(page, '', 'GET', '/api/v1/settings')
  requireOk(settings, 'settings')
  const siteKey = record(settings.body, 'settings').turnstileSiteKey
  test.skip(typeof siteKey === 'string' && siteKey !== '', 'Turnstile is enabled, so signup cannot be completed.')

  const email = `e2e-onboarding-${label}-${Date.now().toString(36)}@productexit.invalid`
  await page.goto('/signup')
  await page.getByLabel('Display name').fill(`E2E ${label}`)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill('productexit-e2e-pw')
  await page.getByLabel('Country of residence').selectOption('US')
  await page.getByRole('checkbox', { name: /at least 18 years old/ }).check()
  await page.getByRole('checkbox', { name: /I agree to the/ }).check()
  const pending = page.waitForResponse((res) => res.url().includes('/api/v1/auth/signup') && res.request().method() === 'POST')
  await page.getByRole('button', { name: 'Create account' }).click()
  const res = await pending
  const raw = await res.text()
  test.skip(res.status() === 429, `Signup is rate limited for this address (signup_ip, 5 an hour): ${raw}`)
  expect(res.ok(), raw).toBeTruthy()
  const body = JSON.parse(raw) as { accessToken?: string }
  if (!body.accessToken) throw new Error('signup did not return an access token')
  await page.waitForURL((url) => !url.pathname.startsWith('/signup'))
  return { page, token: body.accessToken }
}

// The document must not be wider than the phone viewport.
async function expectNoSidewaysScroll(page: Page) {
  const width = page.viewportSize()?.width ?? 0
  const scroll = await page.evaluate(() => document.documentElement.scrollWidth)
  expect(scroll).toBeLessThanOrEqual(width)
}

test('a new buyer sees the buyer checklist and it ticks off from server state', async ({ browser, baseURL }) => {
  const { page, token } = await signUp(browser, baseURL, 'buyer')
  try {
    await page.goto('/')
    const panel = page.getByTestId('onboarding')
    await expect(panel.getByRole('heading', { name: 'Get started as a buyer' })).toBeVisible()
    // make dev confirms the address at signup, so that step is already done.
    await expect(panel).toContainText('1 of 4 steps done')
    await expect(panel.getByRole('link', { name: 'Verify identity' })).toHaveAttribute('href', '/profile#profile-identity')
    await expect(panel.getByRole('link', { name: 'Search the marketplace' })).toHaveAttribute('href', '/#listings')

    const saved = await api(page, token, 'POST', '/api/v1/me/saved-searches', {
      name: 'E2E onboarding',
      query: { category: ['developer_tools'] },
      alertFrequency: 'daily',
    })
    requireOk(saved, 'save search')
    await page.reload()
    await expect(panel).toContainText('2 of 4 steps done')
    await expect(panel.getByRole('link', { name: 'Search the marketplace' })).toHaveCount(0)

    await page.setViewportSize({ width: 390, height: 844 })
    await page.reload()
    await expect(panel).toBeVisible()
    // Only the panel: the marketplace sort bar below it still overflows (B-27).
    const box = await panel.boundingBox()
    expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(390)

    await panel.getByRole('button', { name: 'Dismiss' }).click()
    await expect(panel).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
    await expect(panel).toHaveCount(0)
  } finally {
    await page.context().close()
  }
})

test('a new seller sees create, checklist, publish and fees for each setting, then the panel goes away once live', async ({ browser, baseURL }) => {
  const { page, token } = await signUp(browser, baseURL, 'seller')
  let productId = ''
  try {
    const settings = record((await api(page, '', 'GET', '/api/v1/settings')).body, 'settings')
    test.skip(settings.listingReviewMode !== 'off', 'listing_review_mode must be off so the basic plan goes live.')
    test.skip(settings.publishRequiresKyc === true, 'publish_requires_kyc must be off: the test account cannot pass Stripe Identity.')
    const feeBps = Number(settings.successFeeBps)
    const feeText = new Intl.NumberFormat('en-US', { style: 'percent', maximumFractionDigits: 2 }).format(feeBps / 10_000)

    const panel = page.getByTestId('onboarding')

    // Review mode, KYC and the escrow fee payer, answered in this browser only:
    // the shared platform settings are never changed.
    await page.route('**/api/v1/settings', async (route) => {
      const res = await route.fetch()
      const body = (await res.json()) as Record<string, unknown>
      await route.fulfill({ response: res, json: { ...body, listingReviewMode: 'first_listing', publishRequiresKyc: true, escrowFeePayer: 'split' } })
    })
    await page.goto('/studio')
    await expect(panel).toContainText('1 of 5 steps done')
    await expect(panel).toContainText('Your first listing is checked by Product Exit staff before it goes live.')
    await expect(panel).toContainText('Product Exit needs a verified identity before a listing can go live.')
    await expect(panel).toContainText('you and the buyer split it')
    await expect(panel.getByRole('link', { name: 'Verify identity' })).toHaveAttribute('href', '/profile#profile-identity')
    await page.unroute('**/api/v1/settings')

    // The real settings (a full reload refetches them).
    await page.goto('/studio')
    await expect(panel.getByRole('heading', { name: 'Selling on Product Exit' })).toBeVisible()
    await expect(panel).toContainText('1 of 4 steps done')
    await expect(panel).toContainText(`${feeText} success fee`)
    await expect(panel).toContainText('It goes live as soon as you publish.')
    await expect(panel.getByRole('link', { name: 'New listing' })).toHaveAttribute('href', '/studio/listings/new')

    const draftName = `E2E Onboarding ${Date.now().toString(36)}`
    const created = await api(page, token, 'POST', '/api/v1/studio/products', {
      name: draftName,
      tagline: 'Onboarding end-to-end test',
      description: 'Created by the onboarding end-to-end test. Safe to delete.',
      category: 'developer_tools',
      billingModel: 'subscription',
      stage: 'pre_revenue',
    })
    requireOk(created, 'create product')
    productId = str(productOf(created.body).id, 'product id')
    await page.reload()
    // The checklist count is the server's readiness, not anything the browser marks.
    await expect(panel).toContainText('2 of 4 steps done')
    await expect(panel).toContainText(new RegExp(`\\d+ of \\d+ required steps done on ${draftName}`))
    await expect(panel.getByRole('link', { name: 'Open checklist' })).toHaveAttribute('href', `/studio/listings/${productId}`)
    deleteProduct(productId)
    productId = ''

    await page.setViewportSize({ width: 390, height: 844 })
    const listing = await publishBasicListing(page, token, { name: `E2E Onboarding live ${Date.now().toString(36)}`, askingPriceCents: 1_500_000, signedName: 'E2E seller' })
    productId = listing.productId
    await page.goto('/studio')
    await expect(page.getByRole('row', { name: new RegExp(listing.name) })).toBeVisible()
    await expect(panel).toHaveCount(0)
    await expectNoSidewaysScroll(page)
  } finally {
    if (productId) deleteProduct(productId)
    await page.context().close()
  }
})
