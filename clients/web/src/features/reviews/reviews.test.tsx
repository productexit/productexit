import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId, noTrack } from '../../test/mocks/fixtures'
import { signedIn, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { responseTimeLabel } from './format'

const sellerId = '00000000-0000-4000-8000-00000000d3e0'
const review = (overrides: Record<string, unknown> = {}) => ({
  id: '40000000-0000-4000-8000-000000000001', dealId, reviewerId: testUser.id, reviewerName: 'Marcus R.', reviewerAvatarUrl: '',
  reviewerRole: 'buyer', revieweeId: sellerId, rating: 5, accuracy: 4, communication: 5, handover: 5, body: 'Smooth sale.',
  createdAt: '2026-11-20T00:00:00Z', publishedAt: '2026-11-21T00:00:00Z', reply: null, hidden: false, listingName: 'ShipLog',
  ...overrides,
})
const state = (overrides: Record<string, unknown> = {}) => ({
  canReview: true, windowEndsAt: '2027-01-19T00:00:00Z', revieweeId: sellerId, revieweeName: 'Priya N.', revieweeRole: 'seller',
  mine: null, theirs: null, publishesAt: null, ...overrides,
})
const completed = http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'completed', completedAt: '2026-11-20T00:00:00Z' }) }))

describe('reviews', () => {
  it('asks for seller scores and sends the review', async () => {
    const posted: unknown[] = []
    const sent = state({ canReview: false, mine: review({ publishedAt: null }), publishesAt: '2026-12-04T00:00:00Z' })
    server.use(
      signedIn, completed,
      http.get('*/api/v1/deals/:id/review', () => HttpResponse.json({ review: posted.length ? sent : state() })),
      http.post('*/api/v1/deals/:id/review', async ({ request }) => {
        posted.push(await request.json())
        return HttpResponse.json({ review: sent }, { status: 201 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const send = await screen.findByRole('button', { name: 'Send review' })
    expect(send).toBeDisabled()
    for (const label of ['Overall', 'Was the listing accurate?', 'Communication', 'Handover']) {
      await user.click(screen.getByRole('radio', { name: `${label}: 5 of 5` }))
    }
    await user.type(screen.getByLabelText('Your review (optional)'), 'Great.')
    await user.click(send)
    await waitFor(() => expect(posted).toEqual([{ rating: 5, accuracy: 5, communication: 5, handover: 5, body: 'Great.' }]))
    expect(await screen.findByText(/Reviews stay hidden until both of you have written one/)).toBeInTheDocument()
  })

  it('asks a seller only for overall and communication', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ viewerRole: 'seller', status: 'completed', completedAt: '2026-11-20T00:00:00Z' }) })),
      http.get('*/api/v1/deals/:id/review', () => HttpResponse.json({ review: state({ revieweeRole: 'buyer', revieweeName: 'Marcus R.' }) })),
    )
    renderApp(`/deals/${dealId}`)
    await screen.findByRole('button', { name: 'Send review' })
    expect(screen.queryByRole('radio', { name: /Was the listing accurate/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('radio', { name: /Handover/ })).not.toBeInTheDocument()
  })

  it('lets the reviewee reply to a published review', async () => {
    const replies: unknown[] = []
    server.use(
      signedIn, completed,
      http.get('*/api/v1/deals/:id/review', () =>
        HttpResponse.json({ review: state({ canReview: false, mine: review({ reviewerRole: 'seller' }), theirs: review({ reviewerName: 'Priya N.', reviewerRole: 'seller' }) }) }),
      ),
      http.post('*/api/v1/reviews/:id/reply', async ({ request }) => {
        replies.push(await request.json())
        return HttpResponse.json({ review: review({ reply: { body: 'Thank you!', createdAt: '2026-11-22T00:00:00Z' } }) })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Reply publicly' }))
    await user.type(screen.getByLabelText(/Your public reply/), 'Thank you!')
    await user.click(screen.getByRole('button', { name: 'Post reply' }))
    await waitFor(() => expect(replies).toEqual([{ body: 'Thank you!' }]))
  })

  it('shows the track record and reviews on a public profile', async () => {
    server.use(
      http.get('*/api/v1/profiles/:id', () =>
        HttpResponse.json({
          profile: {
            id: sellerId, displayName: 'Priya N.', firstName: 'Priya', lastName: 'N.', headline: '', about: '', expertise: [], avatarUrl: '',
            backgroundClear: false, identityVerified: true, memberSince: '2025-03-01T00:00:00Z', buyer: null,
            track: {
              ...noTrack, dealsAsSeller: 2, dealsAsBuyer: 1, volumeBand: '$100k–$500k', ratingAverage: 4.5, ratingCount: 2, medianResponseSeconds: 5400,
              recentDeals: [{ listingName: 'a SaaS business in Finance', role: 'seller', completedAt: '2026-11-20T00:00:00Z' }],
            },
            reviews: [review({ listingName: 'a SaaS business in Finance' })],
          },
        }),
      ),
    )
    renderApp(`/u/${sellerId}`)
    const section = await screen.findByRole('region', { name: 'Track record on Product Exit' })
    expect(within(section).getByText('$100k–$500k total')).toBeInTheDocument()
    expect(within(section).getByText('(2 reviews)')).toBeInTheDocument()
    expect(within(section).getByText(/about 2 hours \(median, 90 days\)/)).toBeInTheDocument()
    expect(within(section).getByText(/Sold a SaaS business in Finance/)).toBeInTheDocument()
    expect(within(section).getByText('Smooth sale.')).toBeInTheDocument()
    expect(within(section).queryByRole('button', { name: 'Reply publicly' })).not.toBeInTheDocument()
  })

  it('formats a response time', () => {
    expect(responseTimeLabel(600)).toBe('under an hour')
    expect(responseTimeLabel(3 * 3600)).toBe('about 3 hours')
    expect(responseTimeLabel(2 * 86400)).toBe('about 2 days')
  })
})
