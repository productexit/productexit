import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const as = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))

const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 3, openFlags: 0, openDisputes: 1, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }),
)

describe('admin home', () => {
  it('shows what is waiting and every section, grouped', async () => {
    server.use(as('admin'), queues)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: 'Home' })).toBeInTheDocument()
    const review = await screen.findByRole('link', { name: /Listings to review/ })
    expect(review).toHaveAttribute('href', '/admin/listings?status=pending_review')
    expect(review).toHaveTextContent('3')
    expect(screen.getByRole('link', { name: /Open disputes/ })).toHaveTextContent('1')

    const nav = screen.getByRole('navigation', { name: 'Admin' })
    for (const group of ['Overview', 'Moderation', 'People', 'Billing', 'Content', 'Platform']) {
      expect(within(nav).getByRole('group', { name: group })).toBeInTheDocument()
    }
    expect(within(nav).getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav).getByRole('link', { name: 'Catalog and entitlements' })).toHaveAttribute('href', '/admin/billing/catalog')
  })

  it('sends an account search to the accounts page', async () => {
    let query = ''
    server.use(
      as('admin'),
      queues,
      http.get('*/api/v1/admin/users', ({ request }) => {
        query = new URL(request.url).searchParams.get('q') ?? ''
        return HttpResponse.json({ users: [], total: 0 })
      }),
    )
    renderApp('/admin')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Find an account'), 'priya{Enter}')
    expect(await screen.findByRole('heading', { name: 'Accounts' })).toBeInTheDocument()
    await waitFor(() => expect(query).toBe('priya'))
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent('People')
  })

  it('shows support only the sections they can open', async () => {
    server.use(as('support'), queues)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: 'Home' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Find an account')).not.toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'Admin' })
    expect(within(nav).queryByRole('group', { name: 'Platform' })).not.toBeInTheDocument()
    expect(within(nav).getByRole('link', { name: /Listings/ })).toBeInTheDocument()
  })
})
