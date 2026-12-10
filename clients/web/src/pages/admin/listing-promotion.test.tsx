import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const asRole = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))
const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }),
)

const listingId = '20000000-0000-4000-8000-0000000000aa'
const promo = {
  endRule: 'until_sold', endsAt: null, note: 'Launch partner', createdByName: 'Ada Admin', createdAt: '2026-12-01T00:00:00Z',
  endedAt: null, endReason: '', active: true,
}
const detail = (over: Record<string, unknown> = {}) => ({
  id: listingId,
  productId: '10000000-0000-4000-8000-0000000000aa',
  name: 'Invoicely',
  sellerId: '6f1c1d3e-0000-4000-8000-000000000009',
  sellerName: 'Sam Seller',
  status: 'published',
  listingType: 'fixed_price',
  askingPriceCents: 2_500_000,
  currency: 'USD',
  publishedAt: '2026-11-20T00:00:00Z',
  submittedAt: null,
  createdAt: '2026-11-19T00:00:00Z',
  offerCount: 0,
  openFlags: 0,
  verifications: [],
  tagline: 'Billing',
  description: '',
  category: 'finance',
  websiteUrl: '',
  saleReason: '',
  mrrCents: null,
  removedAt: null,
  removalReason: '',
  reviewNote: '',
  sellerCreatedAt: '2026-11-15T00:00:00Z',
  canAct: true,
  flags: [], offers: [], deals: [], signatures: [], history: [],
  publicAt: null,
  promotion: null,
  ...over,
})
const serve = (d: unknown) => server.use(queues, http.get('*/api/v1/admin/listings/:id', () => HttpResponse.json({ listing: d })))

describe('listing promotion section', () => {
  it('shows an active until-sold promotion', async () => {
    server.use(asRole('admin'))
    serve(detail({ promotion: promo }))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByText('Featured and success fee waived until sold')).toBeInTheDocument()
    expect(screen.getByText('Launch partner')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Replace promotion' })).toBeInTheDocument()
  })

  it('shows a dated promotion as its last day in UTC', async () => {
    server.use(asRole('admin'))
    serve(detail({ promotion: { ...promo, endRule: 'date', endsAt: '2027-01-15T00:00:00Z' } }))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByText('Featured and success fee waived until Jan 14, 2027')).toBeInTheDocument()
  })

  it('explains a relisted promotion', async () => {
    server.use(asRole('admin'))
    serve(detail({ promotion: { ...promo, active: false, endedAt: '2026-12-05T00:00:00Z', endReason: 'relisted' } }))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByText(/the listing was relisted — promote the new listing/)).toBeInTheDocument()
  })

  it('sends the days rule', async () => {
    server.use(asRole('admin'))
    serve(detail())
    let body: unknown
    server.use(http.put('*/api/v1/admin/listings/:id/promotion', async ({ request }) => {
      body = await request.json()
      return new HttpResponse(null, { status: 204 })
    }))
    renderApp(`/admin/listings/${listingId}`)
    await userEvent.click(await screen.findByRole('button', { name: 'Feature this listing' }))
    await waitFor(() => expect(body).toEqual({ endRule: 'days', days: 30, note: '', endEarlyAccess: false }))
  })

  it('ends a promotion and focuses the heading', async () => {
    server.use(asRole('admin'))
    serve(detail({ promotion: promo }))
    let deleted = false
    server.use(http.delete('*/api/v1/admin/listings/:id/promotion', () => {
      deleted = true
      return new HttpResponse(null, { status: 204 })
    }))
    renderApp(`/admin/listings/${listingId}`)
    await userEvent.click(await screen.findByRole('button', { name: 'End promotion' }))
    await waitFor(() => expect(deleted).toBe(true))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Featured promotion' })).toHaveFocus())
  })

  it('offers to end early access, ticked by default', async () => {
    server.use(asRole('admin'))
    serve(detail({ publicAt: '2099-01-01T00:00:00Z' }))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByRole('checkbox', { name: 'Also end early access now' })).toBeChecked()
    expect(screen.getByRole('button', { name: 'End early access now' })).toBeInTheDocument()
  })

  it('shows support no buttons', async () => {
    server.use(asRole('support'))
    serve(detail({ canAct: false, promotion: promo, publicAt: '2099-01-01T00:00:00Z' }))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByText('Featured and success fee waived until sold')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'End promotion' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'End early access now' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Feature this listing|Replace promotion/ })).not.toBeInTheDocument()
  })
})
