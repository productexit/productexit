import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal as dealFixture } from '../../test/mocks/fixtures'
import { signedIn, testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const asRole = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))

const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 1, openFlags: 2, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }),
)

const listingId = '20000000-0000-4000-8000-0000000000aa'
const row = {
  id: listingId,
  productId: '10000000-0000-4000-8000-0000000000aa',
  name: 'Invoicely',
  sellerId: '6f1c1d3e-0000-4000-8000-000000000009',
  sellerName: 'Sam Seller',
  status: 'pending_review',
  listingType: 'fixed_price',
  askingPriceCents: 2_500_000,
  currency: 'USD',
  publishedAt: null,
  submittedAt: '2026-11-20T00:00:00Z',
  createdAt: '2026-11-19T00:00:00Z',
  offerCount: 0,
  openFlags: 1,
  verifications: ['revenue'],
}
const detail = (canAct: boolean, status = 'pending_review') => ({
  ...row,
  status,
  tagline: 'Billing for freelancers',
  description: 'Sends invoices.',
  category: 'finance',
  websiteUrl: '',
  saleReason: 'Moving on.',
  mrrCents: 120_000,
  removedAt: null,
  removalReason: '',
  reviewNote: '',
  sellerCreatedAt: '2026-11-15T00:00:00Z',
  canAct,
  publicAt: null,
  promotion: null,
  flags: [
    {
      id: '30000000-0000-4000-8000-000000000001', listingId, source: 'system', reason: 'new_seller', detail: 'Account is new.',
      status: 'open', reporterName: '', createdAt: '2026-11-20T00:00:00Z', resolvedAt: null, resolutionNote: '',
    },
    {
      id: '30000000-0000-4000-8000-000000000002', listingId, source: 'system', reason: 'possible_shill', detail: 'Shared signup IP with the seller.',
      status: 'open', reporterName: '', createdAt: '2026-11-20T01:00:00Z', resolvedAt: null, resolutionNote: '',
    },
  ],
  offers: [],
  deals: [],
  signatures: [],
  history: [{ action: 'listing.submitted_for_review', actorName: 'Sam Seller', data: {}, createdAt: '2026-11-20T00:00:00Z' }],
})

describe('listing moderation', () => {
  it('lists listings for support, who see the queue but not the people menu', async () => {
    server.use(asRole('support'), queues, http.get('*/api/v1/admin/listings', () => HttpResponse.json({ listings: [row], nextCursor: '' })))
    renderApp('/admin/listings')
    expect(await screen.findByRole('link', { name: 'Invoicely' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: 'In review' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Accounts/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Audit log/ })).not.toBeInTheDocument()
    expect(await screen.findByLabelText('1 waiting')).toBeInTheDocument()
  })

  it('sorts listings from the column headings and carries the order to the next page', async () => {
    const urls: URL[] = []
    server.use(asRole('admin'), queues, http.get('*/api/v1/admin/listings', ({ request }) => {
      const url = new URL(request.url)
      urls.push(url)
      return HttpResponse.json({ listings: [row], nextCursor: url.searchParams.has('cursor') ? '' : 'page-2' })
    }))
    renderApp('/admin/listings?status=pending_review')
    const user = userEvent.setup()
    const price = await screen.findByRole('button', { name: 'Price' })
    await user.click(price)
    await waitFor(() => expect(urls.at(-1)?.search).toBe('?status=pending_review&sort=price&order=desc'))
    expect(price).toHaveFocus()
    expect(screen.getByRole('columnheader', { name: 'Price' })).toHaveAttribute('aria-sort', 'descending')

    await user.click(await screen.findByRole('button', { name: 'Load more' }))
    await waitFor(() => expect(urls.at(-1)?.search).toBe('?status=pending_review&sort=price&order=desc&cursor=page-2'))
    // The same listing came back on the second page: it is shown once.
    await waitFor(() => expect(screen.queryByRole('button', { name: /Load/ })).not.toBeInTheDocument())
    expect(screen.getAllByRole('link', { name: 'Invoicely' })).toHaveLength(1)
  })

  it('shows support a read-only detail', async () => {
    server.use(asRole('support'), queues, http.get('*/api/v1/admin/listings/:id', () => HttpResponse.json({ listing: detail(false) })))
    renderApp(`/admin/listings/${listingId}`)
    expect(await screen.findByRole('heading', { name: /Invoicely/ })).toBeInTheDocument()
    expect(screen.getByText('Possible shill')).toBeInTheDocument()
    expect(screen.getByText('Shared signup IP with the seller.')).toBeInTheDocument()
    expect(screen.getByText(/only admins can act/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Search the audit log' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Approve/ })).not.toBeInTheDocument()
  })

  it('lets an admin approve a listing in review and remove it with a reason', async () => {
    const calls: string[] = []
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/listings/:id', () => HttpResponse.json({ listing: detail(true) })),
      http.post('*/api/v1/admin/listings/:id/approve', async ({ request }) => {
        calls.push(`approve ${JSON.stringify(await request.json())}`)
        return new HttpResponse(null, { status: 204 })
      }),
      http.post('*/api/v1/admin/listings/:id/remove', async ({ request }) => {
        calls.push(JSON.stringify(await request.json()))
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/admin/listings/${listingId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('link', { name: 'Search the audit log' })).toHaveAttribute('href', `/admin/audit?entity=listing&entityId=${listingId}`)
    await user.click(await screen.findByRole('button', { name: 'Approve and publish' }))
    await waitFor(() => expect(calls).toContain('approve {"submittedAt":"2026-11-20T00:00:00Z"}'))

    await user.click(screen.getByRole('button', { name: /Remove from marketplace/ }))
    const dialog = await screen.findByRole('dialog')
    expect(screen.getByRole('button', { name: 'Remove listing' })).toBeDisabled()
    await user.type(screen.getByLabelText('Reason'), 'Fake revenue')
    await user.click(screen.getByRole('button', { name: 'Remove listing' }))
    await waitFor(() => expect(calls).toContain('{"reason":"Fake revenue","notifySeller":true,"force":false,"platformFault":false}'))
    await waitFor(() => expect(dialog).not.toBeInTheDocument())
  })
})

describe('reporting a listing', () => {
  it('sends the reason to staff', async () => {
    let body: unknown
    server.use(
      signedIn,
      http.post('*/api/v1/listings/:id/report', async ({ request }) => {
        body = await request.json()
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/listings/20000000-0000-4000-8000-000000000001')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Report this listing' }))
    await user.selectOptions(screen.getByLabelText("What's wrong?"), 'scam')
    await user.click(screen.getByRole('button', { name: 'Send report' }))
    expect(await screen.findByText(/Our team will take a look/)).toBeInTheDocument()
    expect(body).toEqual({ reason: 'scam', detail: '' })
  })
})

const disputeId = '40000000-0000-4000-8000-000000000001'
const disputeRow = {
  id: disputeId,
  dealId: '50000000-0000-4000-8000-000000000001',
  dealReference: 'SLB-2001',
  listingId,
  listingName: 'Invoicely',
  buyer: { id: '6f1c1d3e-0000-4000-8000-000000000002', displayName: 'Bea Buyer' },
  seller: { id: row.sellerId, displayName: 'Sam Seller' },
  amountCents: 2_000_000,
  currency: 'USD',
  dealStatus: 'disputed',
  statusBeforeDispute: 'awaiting_funding',
  reason: 'The seller stopped replying.',
  openedByName: 'Bea Buyer',
  status: 'open' as const,
  outcome: null,
  resolutionNote: '',
  createdAt: '2026-11-18T00:00:00Z',
  resolvedAt: null,
  escrowStatus: null,
}

describe('disputes and message reports', () => {
  it('lists open disputes and warns once one is more than 48 hours old', async () => {
    server.use(asRole('support'), queues, http.get('*/api/v1/admin/disputes', () => HttpResponse.json({ disputes: [disputeRow], nextCursor: '' })))
    renderApp('/admin/disputes')
    expect(await screen.findByRole('link', { name: 'Invoicely' })).toBeInTheDocument()
    expect(screen.getByText(/over 48h/)).toBeInTheDocument()
    expect(screen.getByText('Bea Buyer', { exact: false })).toBeInTheDocument()
  })

  it('shows the read-only deal and lets an admin resolve with a note', async () => {
    const body: unknown[] = []
    const dealRoom = dealFixture()
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/disputes/:id', () =>
        HttpResponse.json({
          dispute: {
            ...disputeRow,
            deal: { ...dealRoom, viewerRole: 'staff' },
            notes: [],
            buyerCheck: { id: disputeRow.buyer.id, displayName: 'Bea Buyer', kycStatus: 'verified', backgroundCheckStatus: 'clear' },
            sellerCheck: { id: disputeRow.seller.id, displayName: 'Sam Seller', kycStatus: 'unverified', backgroundCheckStatus: 'none' },
            canResolve: true,
            funded: false,
            documents: [],
          },
        }),
      ),
      http.post('*/api/v1/admin/disputes/:id/resolve', async ({ request }) => {
        body.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/admin/disputes/${disputeId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/Read-only view of the deal room/)).toBeInTheDocument()
    expect(screen.getByText(/Identity: verified/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Resolve dispute…' }))
    // Nothing is funded, so referring to Escrow.com is unavailable.
    expect(screen.getByRole('radio', { name: /Refer to Escrow.com/ })).toBeDisabled()
    await user.click(screen.getByRole('radio', { name: /Cancel the deal/ }))
    await user.type(screen.getByLabelText('Note (sent to both parties)'), 'Seller withdrew.')
    await user.click(screen.getByRole('button', { name: 'Resolve' }))
    await waitFor(() => expect(body).toEqual([{ outcome: 'cancel', note: 'Seller withdrew.' }]))
  })

  it('closes a dispute left open on a deal that already ended, with no outcome to pick', async () => {
    const body: unknown[] = []
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/disputes/:id', () =>
        HttpResponse.json({
          dispute: {
            ...disputeRow,
            dealStatus: 'completed',
            deal: { ...dealFixture(), viewerRole: 'staff' },
            notes: [],
            buyerCheck: { id: disputeRow.buyer.id, displayName: 'Bea Buyer', kycStatus: 'verified', backgroundCheckStatus: 'clear' },
            sellerCheck: { id: disputeRow.seller.id, displayName: 'Sam Seller', kycStatus: 'unverified', backgroundCheckStatus: 'none' },
            canResolve: true,
            funded: true,
            documents: [],
          },
        }),
      ),
      http.post('*/api/v1/admin/disputes/:id/resolve', async ({ request }) => {
        body.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/admin/disputes/${disputeId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Resolve dispute…' }))
    expect(screen.getByText(/already ended \(completed\)/)).toBeInTheDocument()
    expect(screen.queryByRole('radio', { name: /Resume the deal/ })).not.toBeInTheDocument()
    await user.type(screen.getByLabelText('Note (sent to both parties)'), 'Settled.')
    await user.click(screen.getByRole('button', { name: 'Resolve' }))
    await waitFor(() => expect(body).toEqual([{ outcome: 'refer_to_escrow', note: 'Settled.' }]))
  })

  it('reviews a reported message and removes it', async () => {
    const messageId = '60000000-0000-4000-8000-000000000001'
    const calls: unknown[] = []
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/message-reports', () =>
        HttpResponse.json({
          reports: [
            {
              messageId, conversationId: '70000000-0000-4000-8000-000000000001', listingName: 'Invoicely',
              body: 'Pay me directly.', removed: false, sentAt: '2026-11-22T00:00:00Z', status: 'open', senderSuspended: false,
              sender: { id: row.sellerId, displayName: 'Sam Seller' },
              reports: [{ reporterName: 'Bea Buyer', reason: 'scam', details: 'Off-platform', createdAt: '2026-11-22T00:00:00Z' }],
              context: [{ id: messageId, senderName: 'Sam Seller', body: 'Pay me directly.', sentAt: '2026-11-22T00:00:00Z', reported: true }],
            },
          ],
        }),
      ),
      http.post('*/api/v1/admin/message-reports/:id/resolve', async ({ request }) => {
        calls.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/admin/reports')
    const user = userEvent.setup()
    expect(await screen.findByText(/reported it as scam: Off-platform/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Remove message' }))
    await waitFor(() => expect(calls).toEqual([{ action: 'remove_message', reason: '' }]))
  })
})
