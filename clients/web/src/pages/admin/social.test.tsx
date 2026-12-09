import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const asRole = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))
const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }))

const post = {
  id: '50000000-0000-4000-8000-000000000001',
  listingId: '20000000-0000-4000-8000-0000000000aa',
  listingName: 'Invoicely',
  listingStatus: 'published',
  network: 'x',
  status: 'failed',
  url: '',
  attempts: 6,
  lastError: 'x status 503: try later',
  nextAttemptAt: '2026-12-01T00:00:00Z',
  postedAt: null,
  deleteRequestedAt: null,
  deleteReason: '',
  deletedAt: null,
  createdAt: '2026-12-01T00:00:00Z',
  inDoubtAt: null,
}
const view = (posts: unknown[]) => ({
  settings: { enabled: true, networks: ['facebook_page', 'x'], plans: ['plus', 'premium'] },
  networks: [
    { network: 'facebook_page', enabled: true, configured: false },
    { network: 'x', enabled: true, configured: true },
  ],
  posts,
})

describe('admin social posts', () => {
  it('shows the setup and lets an admin retry a failed post', async () => {
    let retried = false
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/social', () =>
        HttpResponse.json(view([retried ? { ...post, status: 'pending', attempts: 0, lastError: '' } : post]))),
      http.post('*/api/v1/admin/social/:id/retry', () => {
        retried = true
        return new HttpResponse(null, { status: 204 })
      }),
    )
    const user = userEvent.setup()
    renderApp('/admin/social')
    expect(await screen.findByRole('heading', { name: 'Social posts' })).toBeInTheDocument()
    expect(await screen.findByText(/credentials not set/)).toBeInTheDocument()
    const row = (await screen.findByRole('link', { name: 'Invoicely' })).closest('tr')!
    expect(within(row).getByText(/try later/)).toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: 'Retry Invoicely on X' }))
    await waitFor(() => expect(within(row).getByText('Waiting to post')).toBeInTheDocument())
    expect(retried).toBe(true)
    expect(within(row).queryByRole('button', { name: /Retry/ })).not.toBeInTheDocument()
    await waitFor(() => expect(within(row).getByText('Waiting to post').closest('td')).toHaveFocus())
  })

  it('warns that an in-doubt post may be live', async () => {
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/social', () =>
        HttpResponse.json(view([{ ...post, attempts: 1, lastError: 'the post may have been published', inDoubtAt: '2026-12-01T00:05:00Z' }]))),
    )
    renderApp('/admin/social')
    const row = (await screen.findByRole('link', { name: 'Invoicely' })).closest('tr')!
    expect(within(row).getByText(/May be live\./)).toBeInTheDocument()
    expect(within(row).getByText(/Check X before you retry/)).toBeInTheDocument()
    expect(within(row).getByRole('button', { name: 'Retry Invoicely on X' })).toBeInTheDocument()
  })

  it('is read-only for support', async () => {
    server.use(
      asRole('support'),
      queues,
      http.get('*/api/v1/admin/social', () => HttpResponse.json(view([{ ...post, status: 'posted', url: 'https://x.com/i/web/status/1', lastError: '' }]))),
    )
    renderApp('/admin/social')
    expect(await screen.findByRole('link', { name: /View post for Invoicely on X/ })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Delete/ })).not.toBeInTheDocument()
  })
})
