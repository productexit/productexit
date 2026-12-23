import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId, endedAuctionProduct, listedProduct, studioListingRows } from '../test/mocks/fixtures'
import { signedIn } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const listingPage = '/studio/listings/10000000-0000-4000-8000-000000000002'
const showProduct = (product: () => unknown) => http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: product() }))

describe('withdrawing a live listing', () => {
  it('asks first, then turns the listing back into a draft', async () => {
    const live = listedProduct()
    let current: unknown = live
    let calls = 0
    server.use(
      signedIn,
      showProduct(() => current),
      http.post('*/api/v1/studio/products/:id/listing/withdraw', () => {
        calls += 1
        current = { ...live, column: 'post_revenue', offers: [], listing: { ...live.listing, status: 'draft' } }
        return HttpResponse.json({ product: current })
      }),
    )
    renderApp(listingPage)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Withdraw listing' }))
    expect(screen.getByText(/declines 1 open offer/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Keep it live' }))
    expect(calls).toBe(0)
    expect(screen.getByRole('button', { name: 'Withdraw listing' })).toHaveFocus()
    await user.click(screen.getByRole('button', { name: 'Withdraw listing' }))
    await user.click(screen.getByRole('button', { name: 'Yes, withdraw it' }))
    expect(await screen.findByRole('radio', { name: 'Auction' })).toBeInTheDocument()
    expect(calls).toBe(1)
    await waitFor(() => expect(screen.getByRole('tabpanel')).toHaveFocus())
  })

  it('is not offered once an auction has bids', async () => {
    const ended = endedAuctionProduct()
    server.use(signedIn, showProduct(() => ({ ...ended, listing: { ...ended.listing, status: 'published', endsAt: '2099-01-01T00:00:00Z' } })))
    renderApp(listingPage)
    expect(await screen.findByRole('link', { name: 'View listing' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Withdraw listing' })).not.toBeInTheDocument()
  })
})

it("lets the seller answer the high bidder's counter after the auction ended", async () => {
  server.use(signedIn, showProduct(() => ({ ...endedAuctionProduct(), offers: listedProduct().offers })))
  renderApp(listingPage)
  expect(await screen.findByRole('heading', { name: 'Offers' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Accept' })).toBeEnabled()
})

it("won't save a service cost it can't read", async () => {
  let saves = 0
  server.use(
    signedIn,
    showProduct(listedProduct),
    http.put('*/api/v1/studio/products/:id/services', () => {
      saves += 1
      return HttpResponse.json({ product: listedProduct() })
    }),
  )
  renderApp(listingPage)
  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: 'Edit tech & infrastructure' }))
  const cost = await screen.findByLabelText('Service 1 monthly cost in USD')
  await user.clear(cost)
  await user.type(cost, '1,2')
  await user.type(screen.getByLabelText('Service 1 name'), 'x')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(screen.getByText('Service 1: Enter an amount like 2,500 or 2,500.50.')).toHaveAttribute('role', 'alert')
  expect(cost).toHaveFocus()
  expect(saves).toBe(0)
})

it('links a sold listing to its deal room, not to a Studio page the seller lost', async () => {
  const sold = { ...studioListingRows[0], status: 'sold', dealId }
  const earlier = { ...studioListingRows[0], id: '20000000-0000-4000-8000-0000000000aa', status: 'withdrawn' }
  server.use(signedIn, http.get('*/api/v1/studio/listings', () => HttpResponse.json({ listings: [sold, earlier] })))
  renderApp('/studio')
  const past = await screen.findByRole('region', { name: 'Past listings' })
  expect(within(past).getByRole('link', { name: 'Formwell' })).toHaveAttribute('href', `/deals/${dealId}`)
  expect(within(past).getAllByText('Formwell')).toHaveLength(2)
})

describe('signing in without the authenticator', () => {
  const challenge = (mfaResetPending: boolean) =>
    http.post('*/api/v1/auth/login', () =>
      HttpResponse.json({ mfaRequired: true, mfaToken: 'challenge-token', mfaExpiresAt: '2026-12-24T12:05:00Z', mfaResetPending }),
    )
  async function signIn() {
    renderApp('/login')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'a-long-password')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    await screen.findByRole('heading', { name: 'Two-factor check' })
    return user
  }

  it('says nothing about a reset nobody asked for', async () => {
    server.use(challenge(false))
    await signIn()
    expect(screen.queryByRole('button', { name: 'Verify your identity instead' })).not.toBeInTheDocument()
  })

  it('finishes a reset support asked for', async () => {
    let body: unknown
    server.use(
      challenge(true),
      http.post('*/api/v1/auth/login/mfa/reset-identity', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ url: '', done: true })
      }),
    )
    const user = await signIn()
    await user.click(screen.getByRole('button', { name: 'Verify your identity instead' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Two-factor is off now. Log in again')
    expect(body).toEqual({ mfaToken: 'challenge-token' })
  })

  it('says when Stripe is still checking', async () => {
    server.use(challenge(true), http.post('*/api/v1/auth/login/mfa/reset-identity', () => HttpResponse.json({ url: '', done: false })))
    const user = await signIn()
    await user.click(screen.getByRole('button', { name: 'Verify your identity instead' }))
    expect(await screen.findByText(/Stripe is still checking your ID/)).toBeInTheDocument()
  })
})

it('keeps the destination when a visitor creates an account instead of logging in', async () => {
  renderApp('/deals/abc?tab=files')
  expect(await screen.findByRole('link', { name: 'Create an account' })).toHaveAttribute('href', '/signup?next=%2Fdeals%2Fabc%3Ftab%3Dfiles')
})

describe('cancelling an assisted review', () => {
  const review = (status: string) => ({
    id: '70000000-0000-4000-8000-000000000001', dealId, status, hasDeliverable: false,
    sellerConsentedAt: null, assigneeName: '', createdAt: '2026-12-01T00:00:00Z', deliveredAt: null,
  })
  it.each([
    ['requested', /You can use your purchase again/],
    ['in_progress', /uses up your purchase/],
  ])('says what happens to the purchase when it is %s', async (status, message) => {
    let cancelled = 0
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'due_diligence' }) })),
      http.get('*/api/v1/deals/:id/dd-review', () => HttpResponse.json({ review: review(status) })),
      http.post('*/api/v1/service-requests/:id/cancel', () => {
        cancelled += 1
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Cancel the review' }))
    expect(cancelled).toBe(0)
    expect(screen.getByText(message)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Yes, cancel it' }))
    await waitFor(() => expect(cancelled).toBe(1))
  })
})
