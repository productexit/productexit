import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { currencySymbol } from '../../lib/format'
import { auctionListing, deal, dealId, endedAuctionProduct, listingDetail, listingId, productId, receivedOffers, studioCards, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { emptyFilters } from '../marketplace/filters'
import { loiRule } from '../studio/loi-rule'
import { defaultSearchName } from '../watch/search-query'

/** A product's listing, priced in another currency. */
function pricedIn(product: ReturnType<typeof studioProduct>, currency: string, overrides: Record<string, unknown> = {}) {
  return { ...product, listing: { ...product.listing, currency, ...overrides } }
}

describe('amounts in the listing’s currency', () => {
  it('has a symbol that tells the dollars apart', () => {
    expect(['USD', 'EUR', 'GBP', 'AUD', 'CAD'].map(currencySymbol)).toEqual(['$', '€', '£', 'A$', 'CA$'])
  })

  it('names a saved search’s price range in the currency it was typed in', () => {
    const filters = { ...emptyFilters, minPrice: 10_000, maxPrice: 50_000 }
    expect(defaultSearchName(filters)).toBe('$10k–$50k')
    expect(defaultSearchName({ ...filters, currency: 'EUR' })).toBe('€10k–€50k')
  })

  it('states the letter-of-intent limit', () => {
    expect(loiRule(5_000_000, 'USD')).toBe('Offers of $50,000 or more always open a letter of intent.')
    expect(loiRule(6_944_444, 'CAD')).toContain('CA$69,444.44')
    expect(loiRule(0, 'EUR')).toBe('Every offer in EUR opens a letter of intent at the moment.')
  })

  it('marks the offer and bid fields', async () => {
    server.use(signedIn, http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: listingDetail(null, { currency: 'EUR' }) })))
    const page = renderApp(`/listings/${listingId}`)
    await userEvent.setup().click(await screen.findByRole('button', { name: /make an offer/i }))
    expect(screen.getByLabelText('Your offer').parentElement).toHaveTextContent('€')
    page.unmount()

    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: { ...auctionListing(), currency: 'CAD' } })))
    renderApp(`/listings/${listingId}`)
    expect((await screen.findByLabelText('Your bid')).parentElement).toHaveTextContent('CA$')
  })

  it('shows Studio rows in their own currency', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products', () => HttpResponse.json({ products: studioCards.map((c) => (c.currency ? { ...c, currency: 'EUR' } : c)) })),
    )
    renderApp('/studio')
    expect(await screen.findByText('€150,000 asking')).toBeInTheDocument()
  })

  it('shows an ended auction in its currency and opens a letter of intent at the converted limit', async () => {
    const bodies: unknown[] = []
    // EUR 47,000 is under the USD figure (50,000) but over the limit in euros.
    const product = pricedIn(endedAuctionProduct(), 'EUR', { currentBidCents: 4_700_000, reservePriceCents: 6_000_000 })
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })),
      http.post('*/api/v1/studio/products/:id/listing/accept-high-bid', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ dealId }, { status: 201 })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/Bidding ended at €47,000/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Accept €47,000' }))
    expect(screen.queryByLabelText('Type your full name to sign')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Open letter of intent' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
  })

  it('asks for a signature when the converted price is under the limit', async () => {
    // CAD 60,000 is over 50,000 as a number, and worth about $43,000.
    const offer = { ...receivedOffers[0], currency: 'CAD', amountCents: 6_000_000, useLoi: false }
    server.use(signedIn, http.get('*/api/v1/studio/offers', () => HttpResponse.json({ offers: [offer] })))
    renderApp('/studio/offers')
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Accept' }))
    expect(await screen.findByLabelText('Type your full name to sign')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Open letter of intent' })).not.toBeInTheDocument()
  })

  it('shows the proof-of-funds tier the server requires', async () => {
    const product = pricedIn(studioProduct(), 'EUR', { askingPriceCents: 4_700_000, requireProofOfFunds: true, proofTier: '50k_250k' })
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product })))
    renderApp(`/studio/listings/${productId}`)
    const label = await screen.findByText(/Proof of funds at \$50k–\$250k or above/)
    expect(label).toHaveTextContent('Covers the €47,000 asking price')
    expect(label).toHaveTextContent('converted at the current exchange rate')
  })

  it('labels the letter of intent’s price and says how other payment terms are agreed', async () => {
    const loi = {
      amountCents: 6_000_000, paymentStructure: 'cash_at_close', assets: '', ddDays: 30, exclusivityDays: 30,
      targetClose: '', supportDays: 0, conditions: '', governingLaw: '', buyerSignedAt: null, sellerSignedAt: null,
      buyerSignedName: '', sellerSignedName: '', text: 'LETTER OF INTENT', textVersion: 2, documentHash: 'letter-v1',
    }
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'loi', usesLoi: true, loi, currency: 'AUD' }) })),
    )
    renderApp(`/deals/${dealId}`)
    const form = (await screen.findByRole('heading', { name: 'Edit the draft' })).closest('form')!
    expect(within(form).getByLabelText('Price (AUD)')).toHaveValue('60000')
    expect(form).not.toHaveTextContent('not available yet')
    expect(form).toHaveTextContent(/Once a seller note is agreed, the price can’t change/)
  })
})
