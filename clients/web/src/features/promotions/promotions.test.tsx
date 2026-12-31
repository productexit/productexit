import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { boostReport, listedProduct, productId, readiness, studioProduct } from '../../test/mocks/fixtures'
import { signedIn, testListings, testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const id = '6f1c1d3e-0000-4000-8000-0000000000bb'

describe('promotions', () => {
  it('shows a labelled featured strip above the marketplace', async () => {
    server.use(
      http.get('*/api/v1/listings/featured', () =>
        HttpResponse.json({ listings: [{ ...testListings[0], plan: 'premium', featured: true }] }),
      ),
    )
    renderApp('/')
    const strip = await screen.findByRole('region', { name: 'Featured' })
    expect(within(strip).getByTitle('Paid placement')).toHaveTextContent('Featured')
    expect(within(strip).getByText('Premium')).toBeInTheDocument()
  })

  it('lets an admin see revenue and finish a review call', async () => {
    const notes: unknown[] = []
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/billing/report', () =>
        HttpResponse.json({
          products: [{ productKey: 'listing_plan_premium', productName: 'Premium listing', currency: 'usd', payments: 2, grossCents: 59800, refundedCents: 29900, netCents: 29900, last30DaysCents: 29900, activeGrants: 0 }],
          refundsDue: [],
          tasks: [{ id, kind: 'review_call', boostId: null, detail: '', listingId: id, listingName: 'Shiplog', sellerId: testUser.id, sellerName: 'Sam', sellerEmail: 'sam@example.com', status: 'open', note: '', createdAt: '2026-03-01T00:00:00Z', completedAt: null }],
          boosts: boostReport,
        }),
      ),
      http.post('*/api/v1/admin/billing/tasks/:task/complete', async ({ request }) => {
        notes.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/admin/billing')
    expect(await screen.findByRole('rowheader', { name: 'Premium listing' })).toBeInTheDocument()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Note for Shiplog'), 'Called')
    await user.click(screen.getByRole('button', { name: 'Mark done' }))
    await waitFor(() => expect(notes).toEqual([{ note: 'Called' }]))
  })

  it('sends an unpaid plan to Checkout instead of publishing', async () => {
    const checkouts: unknown[] = []
    let published = false
    const option = { currency: 'usd', available: true, homepageDays: 0, reviewCall: false }
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () =>
        HttpResponse.json({
          product: studioProduct({
            readiness: readiness(['connect_repo', 'code_scan', 'verify_revenue', 'verify_domain', 'runbook', 'accounts', 'listing_copy', 'asking_price', 'handover_terms']),
          }),
        }),
      ),
      http.get('*/api/v1/studio/products/:id/promotion', () =>
        HttpResponse.json({
          plan: 'basic',
          plans: [
            { ...option, plan: 'basic', name: 'Basic', productKey: '', amountCents: 0, paid: true, feeBps: 500 },
            { ...option, plan: 'premium', name: 'Premium', productKey: 'listing_plan_premium', amountCents: 29_900, paid: false, feeBps: 350, homepageDays: 7, reviewCall: true },
          ],
          boosts: [],
          featuredFrom: null,
          featuredUntil: null,
          homepageUntil: null,
          adminFeature: null,
        }),
      ),
      http.post('*/api/v1/studio/products/:id/listing/publish', () => {
        published = true
        return HttpResponse.json({ product: studioProduct() })
      }),
      http.post('*/api/v1/billing/checkout', async ({ request }) => {
        checkouts.push(await request.json())
        return HttpResponse.json({ url: 'about:blank#checkout', sessionId: 'cs_1' })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('radio', { name: /Premium/ }))
    expect(screen.getByText('Featured on the homepage for 7 days')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Pay $299 and list' }))
    await waitFor(() =>
      expect(checkouts).toEqual([
        { productKey: 'listing_plan_premium', context: { productId, returnPath: `/studio/listings/${productId}` } },
      ]),
    )
    expect(published).toBe(false)
  })
  const noPromotion = { plan: 'basic', plans: [], featuredFrom: null, featuredUntil: null, homepageUntil: null, adminFeature: null }

  it('lets the seller of a live listing pay to feature it', async () => {
    const checkouts: unknown[] = []
    const listed = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () =>
        HttpResponse.json({ ...noPromotion, boosts: [{ productKey: 'featured_7d', name: 'Featured for 7 days', days: 7, amountCents: 3900, currency: 'usd' }] }),
      ),
      http.post('*/api/v1/billing/checkout', async ({ request }) => {
        checkouts.push(await request.json())
        return HttpResponse.json({ url: 'about:blank#checkout', sessionId: 'cs_1' })
      }),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /Feature for 7 days/ }))
    await waitFor(() =>
      expect(checkouts).toEqual([{ productKey: 'featured_7d', context: { productId: listed.id, returnPath: `/studio/listings/${listed.id}` } }]),
    )
  })

  it('tells the seller Product Exit features the listing', async () => {
    const listed = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [], adminFeature: { endsAt: null, publicAt: null } })),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Feature this listing' })
    expect(within(card).getByText(/Featured by Product Exit while this listing is live\. No success fee applies to deals opened meanwhile\./)).toBeInTheDocument()
  })

  it('shows when a dated promotion ends', async () => {
    const listed = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () =>
        HttpResponse.json({ ...noPromotion, boosts: [], adminFeature: { endsAt: '2027-01-15T00:00:00Z', publicAt: null } }),
      ),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Feature this listing' })
    expect(within(card).getByText(/Featured by Product Exit until Jan 14, 2027\./)).toBeInTheDocument()
  })

  it('says when a promotion starts while the listing is still in early access', async () => {
    const listed = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () =>
        HttpResponse.json({ ...noPromotion, boosts: [], adminFeature: { endsAt: null, publicAt: '2027-01-02T12:00:00Z' } }),
      ),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Feature this listing' })
    expect(within(card).getByText(/Featured by Product Exit from Jan 2, 2027 while this listing is live\./)).toBeInTheDocument()
  })

  it('says featuring is not on sale instead of hiding the card', async () => {
    const listed = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [] })),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Feature this listing' })
    expect(within(card).getByText(/aren't on sale at the moment/)).toBeInTheDocument()
    expect(within(card).queryByRole('link', { name: /billing catalog/ })).not.toBeInTheDocument()
  })

  it('lets the seller of a live listing keep it off our social pages', async () => {
    const patches: unknown[] = []
    const base = listedProduct()
    let listed = { ...base, listing: { ...base.listing, socialPosting: { networks: ['facebook_page' as const, 'x' as const], plans: [] } } }
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [] })),
      http.put('*/api/v1/studio/products/:id/listing', async ({ request }) => {
        patches.push(await request.json())
        listed = { ...listed, listing: { ...listed.listing, socialAutopostOptOut: true } }
        return HttpResponse.json({ product: listed })
      }),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Social posts' })
    const box = within(card).getByRole('checkbox', { name: /Don't post this listing/ })
    expect(box).not.toBeChecked()
    expect(within(card).getByText(/takes down posts already made/)).toBeInTheDocument()
    expect(within(card).getByText(/on our Facebook Page and X account/)).toBeInTheDocument()
    await userEvent.setup().click(box)
    await waitFor(() => expect(patches).toEqual([{ socialAutopostOptOut: true }]))
    await waitFor(() => expect(within(card).getByRole('checkbox', { name: /Don't post this listing/ })).toBeChecked())
  })

  it('offers no social opt-out while nothing will be posted', async () => {
    const listed = listedProduct()
    expect(listed.listing.socialPosting).toBeNull()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [] })),
    )
    renderApp(`/studio/listings/${listed.id}`)
    await screen.findByRole('region', { name: 'Feature this listing' })
    expect(screen.queryByRole('region', { name: 'Social posts' })).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox', { name: /Don't post this listing/ })).not.toBeInTheDocument()
  })

  it('names only the networks Product Exit posts to', async () => {
    const base = listedProduct()
    const listed = { ...base, listing: { ...base.listing, socialPosting: { networks: ['facebook_page' as const], plans: [] } } }
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [] })),
    )
    renderApp(`/studio/listings/${listed.id}`)
    const card = await screen.findByRole('region', { name: 'Social posts' })
    expect(within(card).getByText(/listings on our Facebook Page, using only/)).toBeInTheDocument()
    expect(within(card).queryByText(/X account/)).not.toBeInTheDocument()
  })

  it('opens at the feature card from the weekly report', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listedProduct() })),
      http.get('*/api/v1/studio/products/:id/promotion', () => HttpResponse.json({ ...noPromotion, boosts: [] })),
    )
    renderApp(`/studio/listings/${productId}#feature`)
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Feature this listing' })).toHaveFocus())
  })
})
