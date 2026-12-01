import { randomBytes } from 'node:crypto'
import type { Page } from '@playwright/test'
import { api, productOf, record, requireOk, str } from './api'
import { deleteProduct, markDomainVerified } from './db'

// Below the default letter-of-intent threshold ($50,000), so accept opens
// agreements instead of an LOI.
const loiThresholdCents = 5_000_000

export type PublishedListing = {
  productId: string
  listingId: string
  name: string
}

type PublishInput = {
  name: string
  askingPriceCents: number
  signedName: string
  // When set, the listing is an auction. The shortest duration the API accepts
  // is whatever platform_settings.auction_rules allows (3 days in the seed).
  auction?: { reservePriceCents: number; auctionDays: number }
}

// Creates a pre-revenue product and publishes it on the free basic plan.
// Domain verification is written in the dev database; see fixtures/db.ts.
export async function publishBasicListing(page: Page, token: string, input: PublishInput): Promise<PublishedListing> {
  if (input.askingPriceCents >= loiThresholdCents) {
    throw new Error(`asking price ${input.askingPriceCents} would open a letter of intent`)
  }
  const consent = await api(page, token, 'GET', '/api/v1/esign-consent')
  requireOk(consent, 'esign consent')
  const consentVersion = str(record(consent.body, 'consent').version, 'consent version')

  const created = await api(page, token, 'POST', '/api/v1/studio/products', {
    name: input.name,
    tagline: 'End-to-end listing',
    description: 'Created by the money-flow end-to-end tests. Safe to delete.',
    category: 'developer_tools',
    billingModel: 'subscription',
    stage: 'pre_revenue',
  })
  requireOk(created, 'create product')
  const productId = str(productOf(created.body).id, 'product id')
  try {
    return await finishListing(page, token, productId, input, consentVersion)
  } catch (err) {
    try {
      deleteProduct(productId)
    } catch {
      // Keep the publish error. A second failure here usually means the database
      // helper itself is what threw.
    }
    throw err
  }
}

async function finishListing(page: Page, token: string, productId: string, input: PublishInput, consentVersion: string): Promise<PublishedListing> {
  const services = await api(page, token, 'PUT', `/api/v1/studio/products/${productId}/services`, {
    services: [],
    none: true,
  })
  requireOk(services, 'accounts')

  // A unique example.com name so the partial unique index on verified domains
  // never collides with a seed or a previous run.
  markDomainVerified(productId, `e2e-${randomBytes(6).toString('hex')}.example.com`)

  const listingBody: Record<string, unknown> = {
    listingType: input.auction ? 'auction' : 'fixed_price',
    currency: 'USD',
    askingPriceCents: input.askingPriceCents,
    saleReason: 'End-to-end test. The product is not a real business.',
    supportDays: 14,
    nonCompeteMonths: 6,
    signedName: input.signedName,
    electronicRecordsConsent: true,
    consentVersion,
    useLoi: false,
  }
  if (input.auction) {
    listingBody.reservePriceCents = input.auction.reservePriceCents
    listingBody.auctionDays = input.auction.auctionDays
  }
  const listed = await api(page, token, 'PUT', `/api/v1/studio/products/${productId}/listing`, listingBody)
  requireOk(listed, 'save listing')

  const confirmed = await api(page, token, 'POST', `/api/v1/studio/products/${productId}/listing/confirm-price`)
  requireOk(confirmed, 'confirm price')

  const ready = productOf(confirmed.body)
  const checklist = ready.readiness
  if (Array.isArray(checklist)) {
    const left = checklist.filter((item) => {
      const row = record(item, 'readiness item')
      return row.done !== true && row.optional !== true
    })
    if (left.length > 0) {
      throw new Error(`readiness still open: ${JSON.stringify(left)}`)
    }
  }

  const published = await api(page, token, 'POST', `/api/v1/studio/products/${productId}/listing/publish`, { plan: 'basic' })
  requireOk(published, 'publish')
  const listing = record(productOf(published.body).listing, 'listing')
  const status = str(listing.status, 'listing status')
  if (status !== 'published') {
    throw new Error(
      `publish left the listing ${status}. Money tests need platform_settings.listing_review_mode "off" so the basic plan goes live.`,
    )
  }
  const shown = await api(page, token, 'POST', `/api/v1/studio/products/${productId}/listing/show-to-everyone`)
  requireOk(shown, 'end early access')

  return { productId, listingId: str(listing.id, 'listing id'), name: input.name }
}
