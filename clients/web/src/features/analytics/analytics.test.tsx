import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { visitQuery } from './traffic'

const productId = '10000000-0000-4000-8000-000000000002'

const day = (i: number) => `2026-11-${String(10 + i).padStart(2, '0')}`

const analytics = (overrides: Record<string, unknown> = {}) => ({
  listingId: '20000000-0000-4000-8000-000000000002',
  listingStatus: 'published',
  range: 30,
  series: Array.from({ length: 7 }, (_, i) => ({ day: day(i), views: i * 3, agentViews: i, uniqueVisitors: i * 2 })),
  sources: [
    { source: 'search', views: 30, share: 0.6 },
    { source: 'ai_agent', views: 12, share: 0.24 },
    { source: 'email_alert', views: 8, share: 0.16 },
  ],
  funnel: {
    views: 50, agentViews: 12, uniqueVisitors: 38, watchers: 9, watchersNew: 3, ndaRequests: 4, ndaApproved: 3, ndaDeclined: 1,
    conversations: 2, dataRoomVisitors: 2, offers: 1, bids: 0, buyers: 1, currency: 'USD',
    highestOfferCents: 9_000_000, medianOfferCents: 9_000_000, highestBidCents: null,
  },
  steps: [
    { key: 'visitors', label: 'Unique visitors', count: 38, rateOfVisitors: 1 },
    { key: 'watchers', label: 'New watchers', count: 3, rateOfVisitors: 0.079 },
    { key: 'nda', label: 'NDA requests', count: 4, rateOfVisitors: 0.105 },
    { key: 'data_room', label: 'Data room visitors', count: 2, rateOfVisitors: 0.052 },
    { key: 'conversations', label: 'Conversations started', count: 2, rateOfVisitors: 0.052 },
    { key: 'buyers', label: 'Made an offer or bid', count: 1, rateOfVisitors: 0.026 },
  ],
  benchmark: null,
  tips: [{ key: 'no_video', title: 'Add a demo video', detail: 'A walkthrough helps.', href: `/studio/listings/${productId}` }],
  ...overrides,
})

describe('visit tracking', () => {
  it('describes the first fetch of a listing once, then marks refetches', () => {
    expect(visitQuery('aaaa1111', '/somewhere-else')).toBe('?ref=internal')
    expect(visitQuery('aaaa1111')).toBe('?view=0')
    expect(visitQuery('bbbb2222', '/somewhere-else')).toBe('?ref=internal')
  })
})

describe('analytics tab', () => {
  it('shows the funnel, sources and tips for the chosen range', async () => {
    const ranges: string[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id/analytics', ({ request }) => {
        ranges.push(new URL(request.url).searchParams.get('range') ?? '')
        return HttpResponse.json(analytics())
      }),
    )
    renderApp(`/studio/listings/${productId}?tab=analytics`)
    expect(await screen.findByText('Search engines')).toBeInTheDocument()
    expect(screen.getByText('Email alerts')).toBeInTheDocument()
    expect(screen.getByText('AI agents', { selector: 'li span' })).toBeInTheDocument()
    expect(screen.getByText('38 by people · 12 by AI agents')).toBeInTheDocument()
    expect(screen.getByText('Add a demo video')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Fix this' })).toHaveAttribute('href', `/studio/listings/${productId}`)
    expect(screen.getByText('Highest offer')).toBeInTheDocument()
    expect(screen.queryByText('How you compare')).not.toBeInTheDocument()
    expect(ranges).toEqual(['30'])
  })

  it('explains an unlisted product', async () => {
    server.use(signedIn, http.get('*/api/v1/studio/products/:id/analytics', () => HttpResponse.json(analytics({ listingId: null, listingStatus: null }))))
    renderApp(`/studio/listings/${productId}?tab=analytics`)
    expect(await screen.findByText(/appear once this product has a listing/i)).toBeInTheDocument()
  })
})
