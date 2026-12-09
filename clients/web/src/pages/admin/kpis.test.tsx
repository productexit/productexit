import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const adminSession = { ...testSession, user: { ...testUser, platformRole: 'admin' as const } }

describe('admin KPIs', () => {
  it('shows money per currency', async () => {
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json(adminSession)),
      http.get('*/api/v1/admin/queues', () =>
        HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 })),
      http.get('*/api/v1/admin/kpis', () =>
        HttpResponse.json({
          window: '30d',
          since: '2026-11-01T00:00:00Z',
          generatedAt: '2026-12-01T00:00:00Z',
          users: { signups: 12, total: 100, verified: 80 },
          listingsByStatus: [{ status: 'published', count: 7 }],
          dealsByStatus: [{ status: 'completed', count: 3 }],
          gmv: [{ currency: 'USD', count: 2, amountCents: 5_000_000 }, { currency: 'EUR', count: 1, amountCents: 100_000 }],
          escrowSecured: [],
          billingRevenue: [{ currency: 'USD', count: 4, amountCents: 40_000 }],
          successFees: [{ currency: 'USD', count: 2, amountCents: 250_000 }],
          outbox: { failed: 1, pending: 2, oldestPendingSeconds: 30 },
          queues: { pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0 },
        })),
    )
    renderApp('/admin/kpis')
    expect(await screen.findByRole('heading', { name: 'KPIs' })).toBeInTheDocument()
    expect(await screen.findByText('$50,000.00')).toBeInTheDocument()
    expect(screen.getByText('80%')).toBeInTheDocument()
    expect(screen.getByText('EUR')).toBeInTheDocument()
  })
})
