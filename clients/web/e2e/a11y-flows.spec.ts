import type { Page } from '@playwright/test'
import { DESKTOP, focused, scan, scanBoth, tabTo } from './fixtures/a11y'
import { api, productOf, requireOk, str } from './fixtures/api'
import { expect, test } from './fixtures/auth'
import { deleteProduct } from './fixtures/db'
import { publishBasicListing } from './fixtures/listing'

// U-5: axe on each state of the five launch flows (signup, a listing, making an
// offer, the deal room, the Studio readiness checklist), at desktop and phone
// width, with dialogs and forms open, plus a keyboard-only pass over each flow.
// Needs `make dev` with demo data, like the money tests (fixtures/db.ts writes
// the domain row and removes what the test created).
//
// The keyboard pass presses Tab and Enter/Space only. It checks that each
// action can be reached, that focus moves somewhere sensible when content
// opens and closes, and that every stop draws a focus indicator. A screen
// reader pass is still a manual step (e2e/README.md).

test.describe.configure({ mode: 'serial' })

test('signup: axe and keyboard @a11y', async ({ page }) => {
  await page.setViewportSize(DESKTOP)
  await page.goto('/signup')
  await page.waitForLoadState('networkidle')

  // The first Tab is the skip link, and Enter moves focus into the page.
  await page.keyboard.press('Tab')
  expect((await focused(page)).name).toBe('Skip to main content')
  await page.keyboard.press('Enter')
  expect(await page.evaluate(() => document.activeElement?.id)).toBe('main-content')

  // From there the form fields come in reading order.
  const displayName = page.getByLabel('Display name')
  await tabTo(page, displayName, { max: 10 })
  const order: string[] = []
  for (let i = 0; i < 9; i++) {
    const now = await focused(page)
    order.push(now.name)
    expect.soft(now.visible, `no focus indicator on "${now.name}"`).toBe(true)
    if (now.name === 'Create account') break
    await page.keyboard.press('Tab')
  }
  expect(order.map((n) => n.replace(/\s+\(opens in a new tab\)$/, ''))).toEqual([
    'Display name',
    'Email',
    'Password',
    expect.stringMatching(/^Country of residence/),
    expect.stringMatching(/at least 18 years old/),
    expect.stringMatching(/^I agree to the Terms/),
    'Terms',
    'Privacy Policy',
    'Create account',
  ])

  // The password hint is read with the field.
  await expect(page.getByLabel('Password')).toHaveAccessibleDescription('At least 12 characters.')

  // Fill and submit with the keyboard. The server answer is stubbed, so no
  // account is created and the signup rate limit is not spent.
  await page.route('**/api/v1/auth/signup', (route) =>
    route.fulfill({
      status: 409,
      contentType: 'application/json',
      body: JSON.stringify({ error: { code: 'EMAIL_TAKEN', message: 'An account with that email already exists.' } }),
    }),
  )
  await displayName.focus()
  await page.keyboard.type('Keyboard Tester')
  await page.keyboard.press('Tab')
  await page.keyboard.type('keyboard-a11y@productexit.invalid')
  await page.keyboard.press('Tab')
  await page.keyboard.type('a-long-enough-password')
  await page.keyboard.press('Tab')
  await page.keyboard.type('United States')
  await expect(page.getByLabel('Country of residence')).toHaveValue('US')
  await page.keyboard.press('Tab')
  await page.keyboard.press('Space')
  await page.keyboard.press('Tab')
  await page.keyboard.press('Space')
  await tabTo(page, page.getByRole('button', { name: 'Create account' }), { max: 4 })
  await page.keyboard.press('Enter')

  // The error is an alert, and focus stays where it was (on the button).
  const alert = page.getByRole('alert')
  await expect(alert).toContainText('already exists')
  expect((await focused(page)).name).toBe('Create account')
  await scanBoth(page, '/signup with an error')
})

test('offer, deal room and Studio checklist: axe and keyboard @a11y', async ({ seller, buyer }) => {
  test.setTimeout(240_000)
  const stamp = Date.now().toString(36)
  const name = `A11y Offer ${stamp}`
  let productId = ''
  let draftId = ''
  try {
    // --- A listing and making an offer (buyer) ---
    const listing = await publishBasicListing(seller.page, seller.token, {
      name,
      askingPriceCents: 2_500_000,
      signedName: seller.displayName,
    })
    productId = listing.productId
    const b = buyer.page
    await b.setViewportSize(DESKTOP)
    await b.goto(`/listings/${listing.listingId}`)
    await expect(b.getByRole('heading', { level: 1, name })).toBeVisible()
    await scanBoth(b, 'listing page (buyer)')

    const offerButton = b.getByRole('button', { name: 'Make an offer' })
    await fromTop(b)
    await tabTo(b, offerButton)
    await b.keyboard.press('Enter')
    // Opening the form moves focus to the amount field.
    const form = b.getByRole('form', { name: 'Make an offer' })
    await expect(form.getByLabel('Your offer')).toBeFocused()
    await scanBoth(b, 'listing page, offer form open')

    // Cancel returns focus to the button that opened the form.
    await tabTo(b, form.getByRole('button', { name: 'Cancel' }), { max: 12 })
    await b.keyboard.press('Enter')
    await expect(offerButton).toBeFocused()

    // Make the offer with the keyboard only.
    await b.keyboard.press('Enter')
    await expect(form.getByLabel('Your offer')).toBeFocused()
    await b.keyboard.press('ControlOrMeta+a')
    await b.keyboard.type('20000')
    await tabTo(b, form.getByRole('checkbox', { name: /figures are provided by the seller/ }), { max: 4 })
    await b.keyboard.press('Space')
    await tabTo(b, form.getByRole('button', { name: 'Send offer' }), { max: 6 })
    await b.keyboard.press('Enter')
    await expect(b.getByText(/with the\s+seller/)).toBeVisible()
    // The form is gone, so focus must not be left on the body.
    expect((await focused(b)).tag).not.toBe('body')
    await scan(b, 'listing page, offer sent')

    // --- Seller: counter dialog, then accept with the keyboard ---
    const s = seller.page
    await s.setViewportSize(DESKTOP)
    await s.goto(`/studio/listings/${productId}`)
    await expect(s.getByText(buyer.displayName)).toBeVisible()
    await scanBoth(s, 'Studio listing with an offer')

    const counter = s.getByRole('button', { name: 'Counter', exact: true })
    await fromTop(s)
    await tabTo(s, counter, { max: 200 })
    await s.keyboard.press('Enter')
    const dialog = s.getByRole('dialog', { name: /Counter the offer/ })
    await expect(dialog).toBeVisible()
    expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true)
    await scan(s, 'counter-offer dialog')
    // Tab and Shift+Tab stay inside the dialog.
    for (let i = 0; i < 20; i++) {
      await s.keyboard.press('Tab')
      expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true)
    }
    for (let i = 0; i < 5; i++) {
      await s.keyboard.press('Shift+Tab')
      expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true)
    }
    // Escape closes it and focus returns to Counter.
    await s.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(counter).toBeFocused()

    // Accept opens the handover contract and the signature fields in place.
    const accept = s.getByRole('button', { name: 'Accept', exact: true })
    await tabTo(s, accept, { max: 4, back: true })
    await s.keyboard.press('Enter')
    // Focus moves into the contract the seller is about to sign.
    const contract = s.getByRole('region', { name: 'Handover contract' })
    await expect(contract).toBeFocused()
    await scanBoth(s, 'accepting an offer (signature fields)')
    // Cancel puts focus back on Accept instead of dropping it on the page.
    await tabTo(s, s.getByRole('button', { name: 'Cancel', exact: true }), { max: 4, back: true })
    await s.keyboard.press('Enter')
    await expect(accept).toBeFocused()
    await s.keyboard.press('Enter')
    await expect(contract).toBeFocused()
    await tabTo(s, s.getByRole('checkbox').first(), { max: 4 })
    await s.keyboard.press('Space')
    await s.keyboard.press('Tab')
    await expect(s.getByLabel('Type your full name to sign')).toBeFocused()
    await s.keyboard.type(seller.displayName)
    await tabTo(s, s.getByRole('button', { name: 'Accept and open deal' }), { max: 8, back: true })
    await s.keyboard.press('Enter')
    await s.waitForURL(/\/deals\//)
    const dealId = s.url().split('/').pop() ?? ''

    // --- Deal room: sign every agreement with the keyboard (buyer) ---
    await b.goto(`/deals/${dealId}`)
    await expect(b.getByRole('heading', { level: 1, name: `Deal room: ${name}` })).toBeVisible()
    await scanBoth(b, 'deal room, awaiting signatures')
    // The agreement texts scroll, so each one is focusable and named.
    const texts = b.getByRole('region', { name: / text$/ })
    expect(await texts.count()).toBeGreaterThan(0)
    await fromTop(b)
    await tabTo(b, texts.first(), { max: 200 })
    await signAllWithKeyboard(b, buyer.displayName)
    await scan(b, 'deal room, buyer signed')

    // --- Studio readiness checklist on a fresh draft (seller) ---
    const created = await api(s, seller.token, 'POST', '/api/v1/studio/products', {
      name: `A11y Draft ${stamp}`,
      tagline: 'Accessibility checklist test',
      description: 'Created by the accessibility end-to-end test. Safe to delete.',
      category: 'developer_tools',
      billingModel: 'subscription',
      stage: 'pre_revenue',
    })
    requireOk(created, 'create draft')
    draftId = str(productOf(created.body).id, 'draft id')
    await s.goto(`/studio/listings/${draftId}`)
    await expect(s.getByRole('heading', { name: new RegExp(`Ready to list A11y Draft ${stamp}`) })).toBeVisible()
    await scanBoth(s, 'Studio readiness checklist')

    const progress = s.getByRole('progressbar', { name: 'Listing readiness' })
    await expect(progress).toHaveAttribute('aria-valuenow', /\d+/)
    // Each step's button is described by its step, so "Start" is not ambiguous.
    const start = s.getByRole('button', { name: 'Start' }).first()
    await expect(start).toHaveAccessibleDescription(/\(to do\)/)
    await expect(start).toHaveAttribute('aria-expanded', 'false')
    await fromTop(s)
    await tabTo(s, start, { max: 200 })
    await s.keyboard.press('Enter')
    await expect(start).toHaveAttribute('aria-expanded', 'true')
    await scanBoth(s, 'Studio checklist, a step open')
    // Every step's action is reachable with Tab.
    const actions = s.getByRole('listitem').getByRole('button', { name: /^(Start|Add|Sign|Verify|Edit|Confirm|Connect Stripe)$/ })
    const count = await actions.count()
    expect(count).toBeGreaterThan(1)
    await start.focus()
    await s.keyboard.press('Enter')
    await expect(start).toHaveAttribute('aria-expanded', 'false')
    for (let i = 0; i < count; i++) {
      const item = actions.nth(i)
      if (await item.isDisabled()) continue
      await fromTop(s)
      await tabTo(s, item, { max: 250 })
    }
  } finally {
    if (draftId) deleteProduct(draftId)
    if (productId) deleteProduct(productId)
  }
})

async function signAllWithKeyboard(page: Page, signedName: string) {
  for (let i = 0; i < 8; i++) {
    const forms = page.getByRole('form', { name: /^Sign / })
    if ((await forms.count()) === 0) return
    const before = await forms.count()
    const form = forms.first()
    const consent = form.getByRole('checkbox')
    await expect(consent).toBeVisible()
    await fromTop(page)
    await tabTo(page, consent, { max: 250 })
    await page.keyboard.press('Space')
    await page.keyboard.press('Tab')
    await expect(form.getByLabel('Type your full name to sign')).toBeFocused()
    await page.keyboard.type(signedName)
    await page.keyboard.press('Tab')
    await expect(form.getByRole('button', { name: 'Sign agreement' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(forms).toHaveCount(before - 1, { timeout: 20_000 })
    // After signing, focus must not fall back to the top of the page.
    const after = await focused(page)
    expect.soft(after.tag, 'focus fell to <body> after signing').not.toBe('body')
  }
  throw new Error('agreements were still unsigned')
}

// Starts the next Tab from the top of the document, as after a page load.
async function fromTop(page: Page) {
  await page.evaluate(() => {
    // Focus a throwaway element at the start of <body>, then remove it: the
    // sequential focus starting point stays at the top of the document.
    const anchor = document.createElement('span')
    anchor.tabIndex = -1
    document.body.prepend(anchor)
    anchor.focus()
    anchor.remove()
    window.scrollTo(0, 0)
  })
}
