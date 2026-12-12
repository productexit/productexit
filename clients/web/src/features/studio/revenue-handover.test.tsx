import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const soldListing = {
  id: '20000000-0000-4000-8000-000000000013', status: 'sold', listingType: 'fixed_price', askingPriceCents: 900_000, saleTypesAccepted: ['asset'], currency: 'USD',
  priceConfirmedAt: null, saleReason: '', inclusions: [], supportDays: null, nonCompeteMonths: null,
  handoverSignedAt: null, handoverSignedName: '', removedAt: null, removalReason: '', reviewNote: '', submittedAt: null,
  reservePriceCents: null, auctionDays: null, endsAt: null, currentBidCents: null, bidCount: 0,
  requireVerifiedIdentity: false, requireProofOfFunds: false, proofTier: 'under_50k', useLoi: false, underLoi: false, publicAt: null, earlyAccessOptOut: false, socialAutopostOptOut: false, socialPosting: null, plan: 'basic', planFeeBps: null, feeBps: 500,
}

const stripe = {
  kind: 'stripe', externalRef: 'acct_1Seller', connectedAt: '2026-10-01T00:00:00Z', lastSyncedAt: '2026-11-24T08:00:00Z',
  syncStatus: 'idle', syncNote: '', promptDisconnect: false,
}

describe('revenue connector after a sale (F-19)', () => {
  it('asks the buyer to connect their own account while the seller’s Stripe serves the earnout', async () => {
    const product = studioProduct({
      contentEditable: false,
      listing: soldListing,
      sources: [],
      revenueHandover: {
        transferredAt: '2026-11-20T10:00:00Z', sellerFeedKinds: ['stripe'], earnoutLastMeasureOn: '2027-02-20T00:00:00Z',
        connectPrompt: true, importFrom: '2026-11-01T00:00:00Z',
      },
    })
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
    renderApp(`/studio/listings/${productId}`)
    const card = (await screen.findByRole('heading', { name: 'Revenue after the sale' })).closest('section')!
    const scope = within(card)
    expect(scope.getByText(/Connect your own Stripe, Paddle, Lemon Squeezy or Dodo Payments account/)).toBeInTheDocument()
    expect(scope.getByText(/seller’s Stripe connection still imports for the earnout/)).toBeInTheDocument()
    expect(scope.queryByRole('button', { name: 'Connect' })).not.toBeInTheDocument()
    expect(scope.getByRole('button', { name: 'Connect Paddle' })).toBeInTheDocument()
    expect(scope.getByRole('button', { name: 'Connect Lemon Squeezy' })).toBeInTheDocument()
    expect(scope.getByRole('button', { name: 'Connect Dodo Payments' })).toBeInTheDocument()
  })

  it('shows the seller which link is held for the earnout and which was retired', async () => {
    const product = studioProduct({
      contentEditable: false,
      listing: soldListing,
      sources: [
        { ...stripe, disconnectedAt: null, heldForEarnout: true, retiredAt: null },
        { ...stripe, kind: 'paddle', externalRef: 'fp', disconnectedAt: '2026-11-25T00:00:00Z', heldForEarnout: false, retiredAt: '2026-11-25T00:00:00Z' },
      ],
    })
    server.use(signedIn, http.get('*/api/v1/studio/archive/:id', () => HttpResponse.json({ product })))
    renderApp(`/studio/archive/${productId}`)
    expect(await screen.findByText(/still feeds the earnout measurements/)).toBeInTheDocument()
    expect(screen.getByText(/Disconnected automatically on/)).toBeInTheDocument()
    expect(screen.getByText(/delete the API key you gave us in Paddle/)).toBeInTheDocument()
  })
})
