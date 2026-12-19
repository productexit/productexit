import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn, testSession, testUser } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const id = '6f1c1d3e-0000-4000-8000-0000000000aa'
const ent = {
  id,
  userId: testUser.id,
  productKey: 'pro',
  productName: 'Pro plan',
  subjectType: 'user',
  subjectId: testUser.id,
  startsAt: '2026-03-01T00:00:00Z',
  endsAt: '2026-04-01T00:00:00Z',
  revokedAt: null,
  graceUntil: null,
  active: true,
}

describe('billing', () => {
  it('shows "Processing" until the server confirms, then the confirmation', async () => {
    let calls = 0
    server.use(
      signedIn,
      http.get('*/api/v1/billing/checkout/:session', () => {
        calls++
        return HttpResponse.json({ status: calls < 2 ? 'pending' : 'paid', productKey: 'pro' })
      }),
    )
    renderApp('/billing/return?status=success&session_id=cs_test_1&next=/studio')
    expect(await screen.findByRole('heading', { name: /Processing/ })).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: 'Payment confirmed' }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Continue' })).toHaveAttribute('href', '/studio')
  })

  it('ignores an off-site next link and a cancelled checkout grants nothing', async () => {
    server.use(signedIn)
    renderApp('/billing/return?status=cancelled&next=//evil.test')
    expect(await screen.findByRole('heading', { name: 'Checkout cancelled' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Continue' })).not.toBeInTheDocument()
  })

  it('lists purchases and opens the portal', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/billing', () =>
        HttpResponse.json({
          purchases: [{ id, productKey: 'pro', productName: 'Pro plan', subjectType: 'user', subjectId: testUser.id, status: 'paid', amountCents: 2900, currency: 'usd', createdAt: '2026-03-01T00:00:00Z', paidAt: '2026-03-01T00:00:00Z' }],
          entitlements: [{ ...ent, source: 'subscription' }],
          canManage: true,
        }),
      ),
      http.post('*/api/v1/me/billing/portal', () => HttpResponse.json({ url: 'about:blank#portal' })),
    )
    renderApp('/account/billing')
    expect(await screen.findByText('$29.00')).toBeInTheDocument()
    expect(screen.getAllByText(/Pro plan/).length).toBeGreaterThan(0)
    expect(screen.getByText(/Paid/)).toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole('button', { name: 'Manage subscription' }))
    await waitFor(() => expect(screen.getByRole('button', { name: /Manage subscription|Opening/ })).toBeInTheDocument())
  })

  it('lets an admin save a catalog entry with the amount in cents', async () => {
    const bodies: unknown[] = []
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/billing/products', () => HttpResponse.json({ products: [] })),
      http.put('*/api/v1/admin/billing/products/:key', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ key: 'featured_7d', name: 'Featured', description: '', kind: 'one_time', amountCents: 1999, currency: 'usd', interval: '', active: true, synced: true, metadata: {} })
      }),
    )
    renderApp('/admin/billing/catalog')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New product' }))
    await user.type(screen.getByLabelText('Key'), 'featured_7d')
    await user.type(screen.getByLabelText('Name'), 'Featured')
    await user.type(screen.getByLabelText('Amount'), '19.99')
    await user.click(screen.getByRole('button', { name: 'Save and sync to Stripe' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toMatchObject({ kind: 'one_time', amountCents: 1999, currency: 'usd', interval: '', active: true })
  })

  async function saveUnchanged(metadata: Record<string, unknown>, kind: 'one_time' | 'subscription', change?: (user: ReturnType<typeof userEvent.setup>) => Promise<void>) {
    const bodies: { metadata: Record<string, unknown> }[] = []
    const product = { key: 'p', name: 'P', description: '', kind, amountCents: 29900, currency: 'usd', interval: kind === 'subscription' ? 'month' : '', active: true, synced: true, metadata }
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/billing/products', () => HttpResponse.json({ products: [product] })),
      http.put('*/api/v1/admin/billing/products/:key', async ({ request }) => {
        bodies.push((await request.json()) as { metadata: Record<string, unknown> })
        return HttpResponse.json(product)
      }),
    )
    renderApp('/admin/billing/catalog')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit' }))
    await change?.(user)
    await user.click(screen.getByRole('button', { name: 'Save and sync to Stripe' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    return bodies[0]!.metadata
  }

  it('keeps what a boost package grants when an admin edits it', async () => {
    const boost = { subject: 'listing', grants: 'boost', duration_days: 7, media_budget_cents: 20000, min_reach: 8000 }
    expect(await saveUnchanged(boost, 'one_time')).toEqual(boost)
  })

  it('keeps an extra team seat a seat', async () => {
    const seat = { subject: 'user', grants: 'buyer_pro_seat', seats: 1 }
    expect(await saveUnchanged(seat, 'subscription')).toEqual(seat)
  })

  it('removes the Pro grant when the box is unticked', async () => {
    const metadata = await saveUnchanged({ subject: 'user', grants: 'buyer_pro' }, 'subscription', (user) =>
      user.click(screen.getByRole('checkbox', { name: 'Pro buyer membership plan' })))
    expect(metadata).toEqual({ subject: 'user' })
  })
})
