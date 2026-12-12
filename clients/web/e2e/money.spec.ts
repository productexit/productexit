import type { Page } from '@playwright/test'
import { api, productOf, record, requireOk } from './fixtures/api'
import { expect, test, type AuthedPage } from './fixtures/auth'
import { deleteProduct } from './fixtures/db'
import { publishBasicListing } from './fixtures/listing'

// Money flows are the `money` Playwright project (`npm run test:e2e:money`).
// They are not part of `npm run test:e2e`, which CI runs for the CSP smoke test.
// Setup is the API; the assertions below are what a buyer and seller see.
// See e2e/README.md for the stack, the domain-row helper, and the escrow stub.

const offerAskingCents = 2_500_000 // $25,000, under the $50,000 letter-of-intent threshold
const offerDollars = '20000'
const counterDollars = '22000'

test('signup, create a listing and publish the basic plan @money', async ({ page }) => {
  const settings = await api(page, '', 'GET', '/api/v1/settings')
  requireOk(settings, 'settings')
  const siteKey = record(settings.body, 'settings').turnstileSiteKey
  test.skip(
    typeof siteKey === 'string' && siteKey !== '',
    'Turnstile is enabled, so signup cannot be completed. Unset TURNSTILE_SECRET_KEY in development.',
  )

  const stamp = Date.now().toString(36)
  const email = `e2e-${stamp}@productexit.invalid`
  const name = `E2E Signup ${stamp}`
  let productId = ''
  let passed = false
  try {
    await page.goto('/signup')
    await page.getByLabel('Display name').fill('E2E Seller')
    await page.getByLabel('Email').fill(email)
    await page.getByLabel('Password').fill('productexit-e2e-pw')
    await page.getByLabel('Country of residence').selectOption('US')
    await page.getByRole('checkbox', { name: /at least 18 years old/ }).check()
    await page.getByRole('checkbox', { name: /I agree to the/ }).check()
    const pending = page.waitForResponse(
      (res) => res.url().includes('/api/v1/auth/signup') && res.request().method() === 'POST',
    )
    await expect(page.getByRole('button', { name: 'Create account' })).toBeEnabled()
    await page.getByRole('button', { name: 'Create account' }).click()
    const res = await pending
    const raw = await res.text()
    expect(res.ok(), raw).toBeTruthy()
    const body = JSON.parse(raw) as { accessToken?: string; user?: { emailVerified?: boolean } }
    // make dev sets SKIP_EMAIL_VERIFICATION, so signup is already verified.
    // The raw verify-email token is only in the message, not the database.
    expect(
      body.user?.emailVerified,
      'Signup was not verified. Money tests need SKIP_EMAIL_VERIFICATION=true (the make dev default). The emailed link cannot be completed from Playwright.',
    ).toBe(true)
    if (!body.accessToken) throw new Error('signup did not return an access token')
    await page.waitForURL((url) => !url.pathname.startsWith('/signup'))

    const listing = await publishBasicListing(page, body.accessToken, {
      name,
      askingPriceCents: 1_500_000,
      signedName: 'E2E Seller',
    })
    productId = listing.productId

    await page.goto('/studio')
    const row = page.getByRole('row', { name: new RegExp(name) })
    await expect(row).toBeVisible()
    await expect(row).toContainText('Live')
    passed = true
  } finally {
    await cleanup(productId, passed)
  }
})

test('offer, counter, accept, sign and fund @money', async ({ seller, buyer }) => {
  const stamp = Date.now().toString(36)
  const name = `E2E Offer ${stamp}`
  let productId = ''
  let passed = false
  try {
    const listing = await publishBasicListing(seller.page, seller.token, {
      name,
      askingPriceCents: offerAskingCents,
      signedName: seller.displayName,
    })
    productId = listing.productId

    await buyer.page.goto(`/listings/${listing.listingId}`)
    await expect(buyer.page.getByRole('heading', { level: 1, name })).toBeVisible()
    await buyer.page.getByRole('button', { name: 'Make an offer' }).click()
    await buyer.page.getByLabel('Your offer').fill(offerDollars)
    await buyer.page.getByRole('checkbox', { name: /figures are provided by the seller/ }).check()
    await buyer.page.getByRole('button', { name: 'Send offer' }).click()
    await expect(buyer.page.getByText(/\$20,000/)).toBeVisible()
    await expect(buyer.page.getByText(/with the seller/)).toBeVisible()

    await seller.page.goto(`/studio/listings/${listing.productId}`)
    await expect(seller.page.getByText(buyer.displayName)).toBeVisible()
    await seller.page.getByRole('button', { name: 'Counter', exact: true }).click()
    const dialog = seller.page.getByRole('dialog', { name: /Counter the offer/ })
    await dialog.getByLabel(/Your price/).fill(counterDollars)
    await dialog.getByRole('button', { name: 'Send counter-offer' }).click()
    await expect(seller.page.getByText(/You countered/)).toBeVisible()

    await buyer.page.reload()
    await buyer.page.getByRole('button', { name: 'Accept $22,000' }).click()
    await buyer.page.waitForURL(/\/deals\//)
    await expect(buyer.page.getByRole('heading', { level: 1, name: `Deal room: ${name}` })).toBeVisible()
    const dealId = buyer.page.url().split('/').pop() ?? ''
    expect(dealId).toMatch(/^[0-9a-f-]{36}$/i)

    await seller.page.goto(`/deals/${dealId}`)
    await expect(seller.page.getByText(/· Awaiting signatures/)).toBeVisible()
    await signAll(seller.page, seller.displayName)
    await buyer.page.reload()
    await signAll(buyer.page, buyer.displayName)
    await expect(buyer.page.getByText(/· Awaiting funding/)).toBeVisible()

    const deal = await loadDeal(buyer, dealId)
    expect(deal.status).toBe('awaiting_funding')

    const stubURL = process.env.E2E_ESCROW_STUB_URL
    if (!stubURL) {
      // Do not open a real Escrow.com transaction. With no credentials the
      // room says funding is unavailable; with credentials it shows the button.
      if (deal.escrowAvailable === true) {
        await expect(buyer.page.getByRole('button', { name: 'Fund escrow with Escrow.com' })).toBeVisible()
      } else {
        await expect(buyer.page.getByText(/funding isn.t available yet/)).toBeVisible()
      }
      test.info().annotations.push({
        type: 'note',
        description: 'Escrow fund, handover and completion skipped. Set E2E_ESCROW_STUB_URL and point the API at e2e/stubs/escrow-com.mjs. See e2e/README.md.',
      })
      passed = true
      return
    }

    const health = await fetch(new URL('/health', stubURL))
    expect(health.ok, 'E2E_ESCROW_STUB_URL is set but the stub did not answer /health').toBeTruthy()
    expect(
      deal.escrowAvailable,
      'The API has no Escrow.com client. Set ESCROW_API_EMAIL, ESCROW_API_KEY and ESCROW_API_BASE to the stub and restart it. A value saved in the admin portal overrides the environment.',
    ).toBe(true)

    await buyer.page.getByRole('button', { name: 'Fund escrow with Escrow.com' }).click()
    const txLine = buyer.page.getByText(/transaction \d+/)
    await expect(txLine).toBeVisible({ timeout: 30_000 })
    // The room re-reads the new transaction once. Wait for that to finish
    // before the stub marks it funded, so a late read cannot overwrite it.
    await expect(buyer.page.getByRole('button', { name: 'Check status' })).toBeEnabled()
    const txId = (await txLine.textContent())?.match(/transaction (\d+)/)?.[1]
    if (!txId) throw new Error('escrow started without a transaction id')

    await stubPost(`/e2e/transactions/${txId}/fund`)
    await buyer.page.getByRole('button', { name: 'Check status' }).click()
    await expect(buyer.page.getByText(/· Handover in progress/)).toBeVisible({ timeout: 20_000 })

    await seller.page.reload()
    await expect(seller.page.getByRole('button', { name: 'Mark as sent', disabled: false }).first()).toBeVisible()
    await clickUntilGone(seller.page, 'Mark as sent')
    await buyer.page.reload()
    await expect(buyer.page.getByRole('button', { name: 'Confirm received', disabled: false }).first()).toBeVisible()
    await clickUntilGone(buyer.page, 'Confirm received')
    await expect(buyer.page.getByText(/· Inspection/)).toBeVisible({ timeout: 20_000 })

    await stubPost(`/e2e/transactions/${txId}/release`)
    await buyer.page.reload()
    await expect(buyer.page.getByText(/· Completed/)).toBeVisible({ timeout: 20_000 })
    expect((await loadDeal(buyer, dealId)).status).toBe('completed')

    // The sale moved the product to the buyer. The seller keeps a read-only copy in the archive.
    const studio = await api(seller.page, seller.token, 'GET', `/api/v1/studio/products/${productId}`)
    expect(studio.status).toBe(404)
    const archive = await api(seller.page, seller.token, 'GET', `/api/v1/studio/archive/${productId}`)
    requireOk(archive, 'archive after close')
    expect(record(productOf(archive.body).listing, 'listing').status).toBe('sold')
    passed = true
  } finally {
    await cleanup(productId, passed)
  }
})

// The Studio API accepts auctionDays from platform_settings.auction_rules
// (3, 5, 7, 10, 14, 30 in the seed) and sets ends_at from that. There is no
// request field for a near-term end, so this does not wait for the closer.
// The reserve stays above the bid, so a later close would not open a deal.
test('place a bid on a fresh auction @money', async ({ seller, buyer }) => {
  const stamp = Date.now().toString(36)
  const name = `E2E Auction ${stamp}`
  let productId = ''
  let passed = false
  try {
    const listing = await publishBasicListing(seller.page, seller.token, {
      name,
      askingPriceCents: 100_000,
      signedName: seller.displayName,
      auction: { reservePriceCents: 500_000, auctionDays: 3 },
    })
    productId = listing.productId

    await buyer.page.goto(`/listings/${listing.listingId}`)
    await expect(buyer.page.getByRole('heading', { level: 1, name })).toBeVisible()
    await expect(buyer.page.getByText('Reserve not met')).toBeVisible()
    await expect(buyer.page.getByText('This auction has ended.')).toHaveCount(0)
    await buyer.page.getByRole('checkbox', { name: /figures are provided by the seller/ }).check()
    await buyer.page.getByRole('button', { name: 'Place bid' }).click()
    await expect(buyer.page.getByText("You're the highest bidder.")).toBeVisible()
    await expect(buyer.page.getByText('1 bid')).toBeVisible()
    await expect(buyer.page.getByText('Reserve not met')).toBeVisible()
    passed = true
  } finally {
    await cleanup(productId, passed)
  }
})

async function signAll(page: Page, signedName: string) {
  await expect(page.getByRole('heading', { name: 'Agreements', exact: true })).toBeVisible()
  for (let i = 0; i < 8; i++) {
    const buttons = page.getByRole('button', { name: 'Sign agreement' })
    if ((await buttons.count()) === 0) return
    const before = await buttons.count()
    const form = page.getByRole('form', { name: /^Sign / }).first()
    await expect(form.getByRole('checkbox')).toBeVisible()
    await form.getByRole('checkbox').check()
    await form.getByLabel('Type your full name to sign').fill(signedName)
    await form.getByRole('button', { name: 'Sign agreement' }).click()
    await expect(buttons).toHaveCount(before - 1, { timeout: 20_000 })
  }
  throw new Error('agreements were still unsigned')
}

async function clickUntilGone(page: Page, name: string) {
  for (let i = 0; i < 12; i++) {
    const buttons = page.getByRole('button', { name, disabled: false })
    if ((await buttons.count()) === 0) return
    const before = await buttons.count()
    await buttons.first().click()
    await expect(buttons).toHaveCount(before - 1, { timeout: 20_000 })
  }
  throw new Error(`still seeing ${name}`)
}

async function loadDeal(who: AuthedPage, dealId: string): Promise<Record<string, unknown>> {
  const res = await api(who.page, who.token, 'GET', `/api/v1/deals/${dealId}`)
  requireOk(res, 'deal')
  return record(record(res.body, 'deal response').deal, 'deal')
}

async function stubPost(pathname: string) {
  const base = process.env.E2E_ESCROW_STUB_URL
  if (!base) throw new Error('E2E_ESCROW_STUB_URL is not set')
  const user = process.env.ESCROW_API_EMAIL ?? 'api@productexit.test'
  const key = process.env.ESCROW_API_KEY ?? 'test-key'
  const res = await fetch(new URL(pathname, base), {
    method: 'POST',
    headers: { Authorization: `Basic ${Buffer.from(`${user}:${key}`).toString('base64')}` },
  })
  if (!res.ok) throw new Error(`escrow stub ${pathname} failed (${res.status}): ${await res.text()}`)
}

async function cleanup(productId: string, passed: boolean) {
  if (!productId) return
  try {
    deleteProduct(productId)
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err)
    if (passed) throw new Error(`cleanup failed for ${productId}: ${message}`)
    console.error(`cleanup also failed for ${productId}: ${message}`)
  }
}
