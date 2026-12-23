import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { channelReview, productId } from '../../test/mocks/fixtures'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const asAdmin = http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } }))
const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }))

const review = (overrides: Record<string, unknown> = {}) => ({
  ...channelReview(), productId, productName: 'Quiet Money', channelUrl: 'https://www.youtube.com/@quietmoney', currency: 'USD',
  sellerId: testUser.id, sellerName: 'Priya N.', sellerEmail: 'priya@productexit.invalid', otherProducts: 0, ...overrides,
})

/** The queue, which empties once a decision is made. */
function open(first: unknown) {
  const decisions: unknown[] = []
  const statuses: (string | null)[] = []
  server.use(
    asAdmin,
    queues,
    http.get('*/api/v1/admin/channel-reviews', ({ request }) => {
      const status = new URL(request.url).searchParams.get('status')
      statuses.push(status)
      return HttpResponse.json({ reviews: decisions.length > 0 || status !== 'pending' ? [] : [first] })
    }),
    http.post('*/api/v1/admin/channel-reviews/:id/decision', async ({ request }) => {
      decisions.push(await request.json())
      return HttpResponse.json({ review: first })
    }),
  )
  renderApp('/admin/channel-reviews')
  return { user: userEvent.setup(), decisions, statuses }
}

afterEach(() => vi.restoreAllMocks())

describe('admin channel revenue reviews', () => {
  it('approves a review and moves focus off the row that left', async () => {
    const { user, decisions, statuses } = open(review())
    expect(await screen.findByText('$1,420')).toBeInTheDocument()
    expect(screen.getByText('Aug 1, 2026 to Oct 31, 2026')).toBeInTheDocument()
    expect(screen.queryByText(/same channel/)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Channel revenue reviews/ })).toHaveAttribute('href', '/admin/channel-reviews')

    await user.click(screen.getByRole('button', { name: 'Approve Quiet Money' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Quiet Money: approved.')
    expect(decisions).toEqual([{ decision: 'approve' }])
    expect(screen.getByRole('heading', { level: 2, name: 'Channel revenue reviews' })).toHaveFocus()
    expect(await screen.findByText('Nothing in this queue.')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Declined' }))
    await waitFor(() => expect(statuses.at(-1)).toBe('declined'))
  })

  it('needs a reason to decline and warns about a channel claimed twice', async () => {
    const { user, decisions } = open(review({ otherProducts: 2 }))
    expect(await screen.findByText(/2 other products claim this same channel/)).toBeInTheDocument()
    const decline = screen.getByRole('button', { name: 'Decline Quiet Money' })
    expect(decline).toBeDisabled()
    await user.type(screen.getByLabelText(/Reason for declining/), ' Wrong channel ')
    await user.click(decline)
    await waitFor(() => expect(decisions).toEqual([{ decision: 'decline', reason: 'Wrong channel' }]))
  })

  it('downloads an export with the access token', async () => {
    const headers: (string | null)[] = []
    server.use(
      http.get('*/api/v1/admin/channel-reviews/:id/files/:fileId', ({ request }) => {
        headers.push(request.headers.get('authorization'))
        return new HttpResponse('a,b')
      }),
    )
    URL.createObjectURL = vi.fn(() => 'blob:export')
    URL.revokeObjectURL = vi.fn()
    const names: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      names.push(this.download)
    })
    const { user } = open(review())
    await user.click(await screen.findByRole('button', { name: 'Download adsense.csv' }))
    await waitFor(() => expect(names).toEqual(['adsense.csv']))
    expect(headers[0]).toMatch(/^Bearer /)
  })
})

describe('channel listings setting', () => {
  it('turns channel listings on', async () => {
    const bodies: unknown[] = []
    server.use(
      asAdmin,
      queues,
      http.get('*/api/v1/admin/settings/identity-threshold', () => HttpResponse.json({ amountCents: 0, currency: 'USD', label: 'Off' })),
      http.get('*/api/v1/admin/settings/channel-listings', () => HttpResponse.json({ enabled: false })),
      http.put('*/api/v1/admin/settings/channel-listings', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ enabled: true })
      }),
    )
    renderApp('/admin/settings')
    const card = within(await screen.findByRole('region', { name: 'YouTube channel listings' }))
    await userEvent.setup().click(await card.findByRole('button', { name: 'Turn on channel listings' }))
    await waitFor(() => expect(card.getByRole('status')).toHaveTextContent('Current: On'))
    expect(card.getByRole('button', { name: 'Turn off channel listings' })).toHaveFocus()
    expect(bodies).toEqual([{ enabled: true }])
  })
})
