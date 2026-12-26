import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn, testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const buyerId = '6f1c1d3e-0000-4000-8000-000000000002'

const buyer = {
  id: buyerId,
  email: 'buyer@example.com',
  displayName: 'Buyer',
  platformRole: 'user' as const,
  kycStatus: 'unverified' as const,
  suspendedAt: null as string | null,
  suspensionReason: '',
  createdAt: '2026-02-01T00:00:00Z',
}
const admin = { ...buyer, id: testUser.id, email: testUser.email, displayName: 'Test Seller', platformRole: 'admin' as const }

const adminSession = { ...testSession, user: { ...testUser, platformRole: 'admin' as const } }
const asAdmin = http.post('*/api/v1/auth/refresh', () => HttpResponse.json(adminSession))

const detail = (u: typeof buyer) => ({
  ...u,
  firstName: '',
  lastName: '',
  backgroundCheckStatus: 'none',
  identityVerifiedAt: null,
  lastSignInAt: null,
  listingCount: 2,
  offersMade: 1,
  dealsAsBuyer: 0,
  dealsAsSeller: 0,
  activity: [],
  emailSuppressedAt: null as string | null,
  emailSuppressedReason: null as 'hard_bounce' | 'complaint' | null,
  referralRewardBps: null as number | null,
  referralDefaultBps: 2000,
  successFeeWaived: false,
  successFeeBps: 150,
})

describe('admin portal', () => {
  it('hides the portal from a user', async () => {
    server.use(signedIn)
    renderApp('/')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: /Test Seller/ }))
    expect(screen.queryByRole('menuitem', { name: 'Admin portal' })).not.toBeInTheDocument()
  })

  it('tells a signed-in user the portal is closed', async () => {
    server.use(signedIn)
    renderApp('/admin')
    expect(await screen.findByRole('heading', { name: 'Admin' })).toBeInTheDocument()
    expect(screen.getByText(/doesn't have the support or admin role/)).toBeInTheDocument()
  })

  it('searches people with filters and opens one', async () => {
    const urls: string[] = []
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users', ({ request }) => {
        urls.push(request.url)
        return HttpResponse.json({ users: [admin, buyer], total: 2 })
      }),
      http.get('*/api/v1/admin/users/:id', () => HttpResponse.json({ user: detail(buyer) })),
    )
    renderApp('/admin/users')
    const user = userEvent.setup()
    expect(await screen.findByText('buyer@example.com')).toBeInTheDocument()
    expect(screen.getByText('2 accounts')).toBeInTheDocument()

    await user.selectOptions(screen.getByLabelText('Status'), 'suspended')
    await user.type(screen.getByLabelText('Search by name, email, or account id'), 'buyer{Enter}')
    await waitFor(() => expect(urls.some((u) => u.includes('q=buyer') && u.includes('status=suspended'))).toBe(true))

    await user.click(await screen.findByRole('link', { name: 'Buyer' }))
    expect(await screen.findByRole('heading', { name: 'Buyer' })).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument() // listings
    expect(screen.getByRole('link', { name: 'Search the audit log' })).toHaveAttribute('href', `/admin/audit?entity=user&entityId=${buyerId}`)
    expect(screen.getByRole('link', { name: 'Actions by this person' })).toHaveAttribute('href', `/admin/audit?actorId=${buyerId}`)
  })

  it('sorts accounts from the column headings', async () => {
    const urls: URL[] = []
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users', ({ request }) => {
        urls.push(new URL(request.url))
        return HttpResponse.json({ users: [admin, buyer], total: 2 })
      }),
    )
    renderApp('/admin/users')
    const user = userEvent.setup()
    const header = (name: string) => screen.getByRole('columnheader', { name })
    const asked = () => [urls.at(-1)?.searchParams.get('sort'), urls.at(-1)?.searchParams.get('order')]
    expect(await screen.findByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'ascending')
    expect(asked()).toEqual([null, null])

    const joined = screen.getByRole('button', { name: 'Joined' })
    await user.click(joined)
    await waitFor(() => expect(asked()).toEqual(['joined', 'desc']))
    // The table stays while the new order loads, so the heading keeps focus.
    expect(joined).toHaveFocus()
    expect(header('Joined')).toHaveAttribute('aria-sort', 'descending')
    expect(header('Name')).not.toHaveAttribute('aria-sort')

    await user.click(joined)
    await waitFor(() => expect(asked()).toEqual(['joined', 'asc']))
    await user.click(joined)
    expect(header('Name')).toHaveAttribute('aria-sort', 'ascending')
    await user.click(screen.getByRole('button', { name: 'Name' }))
    await waitFor(() => expect(asked()).toEqual(['name', 'desc']))
  })

  it('shows whether each person verified their identity', async () => {
    const others = (['pending', 'rejected'] as const).map((kycStatus, i) => ({
      ...buyer, id: `6f1c1d3e-0000-4000-8000-00000000001${i}`, displayName: `Person ${kycStatus}`, kycStatus,
    }))
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users', () =>
        HttpResponse.json({ users: [{ ...admin, kycStatus: 'verified' }, buyer, ...others], total: 4 })),
    )
    renderApp('/admin/users')
    expect(await screen.findByRole('columnheader', { name: 'Identity' })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^Test Seller.* Verified Active$/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^Buyer.* Not verified Active$/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^Person pending.* Pending Active$/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^Person rejected.* Failed Active$/ })).toBeInTheDocument()
  })

  it('suspends with a reason and warns when the email did not go out', async () => {
    const bodies: unknown[] = []
    let current = buyer
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users/:id', () => HttpResponse.json({ user: detail(current) })),
      http.post('*/api/v1/admin/users/:id/suspend', async ({ request }) => {
        bodies.push(await request.json())
        current = { ...buyer, suspendedAt: '2026-03-01T00:00:00Z', suspensionReason: 'Spam listings' }
        return HttpResponse.json({ user: current, emailSent: false, emailError: "Email isn't set up, so no message was sent." })
      }),
    )
    renderApp(`/admin/users/${buyerId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Suspend account…' }))
    const submit = screen.getByRole('button', { name: 'Suspend and email' })
    expect(submit).toBeDisabled()
    await user.type(screen.getByLabelText(/Reason/), 'Spam listings')
    await user.click(submit)

    await waitFor(() => expect(bodies).toEqual([{ reason: 'Spam listings' }]))
    expect(await screen.findByRole('alert')).toHaveTextContent(/was not emailed/)
    expect(await screen.findByRole('button', { name: 'Reinstate account' })).toBeInTheDocument()
  })

  it('shows an email suppression and clears it', async () => {
    let current: ReturnType<typeof detail> = {
      ...detail(buyer),
      emailSuppressedAt: '2026-11-01T00:00:00Z',
      emailSuppressedReason: 'hard_bounce',
    }
    const calls: string[] = []
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users/:id', () => HttpResponse.json({ user: current })),
      http.post('*/api/v1/admin/users/:id/email-suppression/clear', () => {
        calls.push('clear')
        current = { ...current, emailSuppressedAt: null, emailSuppressedReason: null }
        return HttpResponse.json({ user: current })
      }),
    )
    renderApp(`/admin/users/${buyerId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Email suppressed' })).toBeInTheDocument()
    expect(screen.getByText(/hard bounce/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Clear suppression' }))
    await waitFor(() => expect(calls).toEqual(['clear']))
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Email suppressed' })).not.toBeInTheDocument())
  })

  it('sets a negotiated referral share and returns to the standard one', async () => {
    let current: ReturnType<typeof detail> = detail(buyer)
    const bodies: unknown[] = []
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users/:id', () => HttpResponse.json({ user: current })),
      http.put('*/api/v1/admin/users/:id/referral-reward', async ({ request }) => {
        const body = (await request.json()) as { rewardBps: number | null }
        bodies.push(body)
        current = { ...current, referralRewardBps: body.rewardBps }
        return HttpResponse.json({ user: current })
      }),
    )
    renderApp(`/admin/users/${buyerId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/Earns the standard 20%/)).toBeInTheDocument()
    const field = screen.getByLabelText(/Share of the success fee/)

    await user.type(field, '101')
    await user.click(screen.getByRole('button', { name: 'Save share' }))
    expect(await screen.findByText(/from 0 to 100/)).toBeInTheDocument()
    expect(bodies).toEqual([])

    await user.clear(field)
    await user.type(field, '32.5')
    await user.click(screen.getByRole('button', { name: 'Save share' }))
    await waitFor(() => expect(bodies).toEqual([{ rewardBps: 3250 }]))
    expect(await screen.findByText(/negotiated/)).toHaveTextContent('32.5%')

    await user.click(screen.getByRole('button', { name: 'Use the standard share' }))
    await waitFor(() => expect(bodies).toEqual([{ rewardBps: 3250 }, { rewardBps: null }]))
    expect(await screen.findByText(/Earns the standard 20%/)).toBeInTheDocument()
    await waitFor(() => expect(field).toHaveFocus())
    expect(field).toHaveValue('')
  })

  it('waives the success fee for one seller and restores it', async () => {
    let current: ReturnType<typeof detail> = detail(buyer)
    const bodies: unknown[] = []
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/users/:id', () => HttpResponse.json({ user: current })),
      http.put('*/api/v1/admin/users/:id/success-fee-waiver', async ({ request }) => {
        const body = (await request.json()) as { waived: boolean }
        bodies.push(body)
        current = { ...current, successFeeWaived: body.waived }
        return HttpResponse.json({ user: current })
      }),
    )
    renderApp(`/admin/users/${buyerId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/Pays the standard 1.5% success fee/)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Waive the success fee' }))
    await waitFor(() => expect(bodies).toEqual([{ waived: true }]))
    const restore = await screen.findByRole('button', { name: 'Charge the 1.5% fee again' })
    expect(screen.getByText(/deals on their listings carry no Product Exit fee/)).toBeInTheDocument()

    await user.click(restore)
    await waitFor(() => expect(bodies).toEqual([{ waived: true }, { waived: false }]))
    expect(await screen.findByText(/Pays the standard 1.5% success fee/)).toBeInTheDocument()
  })

  it('never shows a stored secret and saves only what was typed', async () => {
    const bodies: unknown[] = []
    const list = {
      storageKeyDedicated: false,
      groups: [
        {
          id: 'checkr',
          label: 'Checkr',
          help: 'Background checks',
          settings: [
            { key: 'CHECKR_API_KEY', label: 'API key', help: '', secret: true, source: 'database', set: true, value: '', hint: '••••9876' },
            { key: 'CHECKR_PACKAGE', label: 'Package slug', help: '', secret: false, source: 'unset', set: false, value: '', hint: '' },
          ],
        },
      ],
    }
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/integrations', () => HttpResponse.json(list)),
      http.put('*/api/v1/admin/integrations', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json(list)
      }),
    )
    renderApp('/admin/integrations')
    const user = userEvent.setup()
    const key = await screen.findByLabelText(/API key/)
    expect(key).toHaveValue('')
    expect(screen.getByText(/••••9876/)).toBeInTheDocument()
    expect(screen.getByText(/JWT_SECRET/)).toBeInTheDocument()

    const save = screen.getByRole('button', { name: 'Save Checkr' })
    expect(save).toBeDisabled()
    await user.type(screen.getByLabelText(/Package slug/), 'driver_pro')
    await user.click(save)
    await waitFor(() => expect(bodies).toEqual([{ values: { CHECKR_PACKAGE: 'driver_pro' } }]))
  })

  it('edits, previews and restores an email template', async () => {
    const puts: unknown[] = []
    const template = {
      key: 'account_suspended',
      name: 'Account suspended',
      description: 'Sent on suspension.',
      variables: [{ name: 'Reason', help: 'why' }],
      subject: 'Suspended',
      body: 'Because {{.Reason}}',
      defaultSubject: 'Suspended',
      defaultBody: 'Because {{.Reason}}',
      customized: false,
      updatedAt: null,
    }
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/email-templates', () => HttpResponse.json({ templates: [template], emailConfigured: false })),
      http.get('*/api/v1/admin/email-deliveries', () => HttpResponse.json({ deliveries: [] })),
      http.put('*/api/v1/admin/email-templates/:key', async ({ request }) => {
        puts.push(await request.json())
        return HttpResponse.json(template)
      }),
      http.post('*/api/v1/admin/email-templates/:key/preview', () =>
        HttpResponse.json({ subject: 'Hello Alex', body: 'Because spam' }),
      ),
    )
    renderApp('/admin/emails')
    const user = userEvent.setup()
    expect(await screen.findByText(/Email isn't set up yet/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Account suspended/ }))
    const subject = screen.getByLabelText('Subject')
    await user.clear(subject)
    await user.type(subject, 'On hold')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(puts).toEqual([{ subject: 'On hold', body: 'Because {{.Reason}}' }]))

    await user.click(screen.getByRole('button', { name: 'Preview' }))
    expect(await screen.findByText('Because spam')).toBeInTheDocument()
  })
  it('lists recent email deliveries and filters them by template', async () => {
    const urls: string[] = []
    const base = { attempts: 0, sendAfter: '2026-11-24T10:00:00Z', createdAt: '2026-11-24T10:00:00Z' }
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/email-templates', () =>
        HttpResponse.json({
          templates: [
            { key: 'offer_received', name: 'New offer (seller)', description: 'd', variables: [], subject: 's', body: 'b', defaultSubject: 's', defaultBody: 'b', customized: false, updatedAt: null },
          ],
          emailConfigured: true,
        }),
      ),
      http.get('*/api/v1/admin/email-deliveries', ({ request }) => {
        urls.push(new URL(request.url).search)
        return HttpResponse.json({
          deliveries: [
            { ...base, id: '6f1c1d3e-0000-4000-8000-0000000000a1', templateKey: 'offer_received', recipient: 'seller@example.com', status: 'failed', attempts: 6, lastError: 'connect to the mail server: refused', sentAt: null },
            { ...base, id: '6f1c1d3e-0000-4000-8000-0000000000a2', templateKey: 'offer_received', recipient: 'other@example.com', status: 'sent', attempts: 1, lastError: '', sentAt: '2026-11-24T10:00:05Z' },
          ],
        })
      }),
    )
    renderApp('/admin/emails')
    const user = userEvent.setup()

    expect(await screen.findByRole('heading', { name: 'Recent deliveries' })).toBeInTheDocument()
    const rows = await screen.findAllByRole('row')
    expect(rows[1]).toHaveTextContent('Failed')
    expect(rows[1]).toHaveTextContent('6 tries')
    expect(rows[1]).toHaveTextContent('connect to the mail server: refused')
    expect(rows[2]).toHaveTextContent('Sent')

    await user.selectOptions(screen.getByLabelText('Template'), 'offer_received')
    await waitFor(() => expect(urls).toContain('?template=offer_received'))
  })

  it('requeues one failed email or every failed email of a template', async () => {
    const bodies: unknown[] = []
    const base = { sendAfter: '2026-11-24T10:00:00Z', createdAt: '2026-11-24T10:00:00Z' }
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/email-templates', () =>
        HttpResponse.json({
          templates: [
            { key: 'offer_received', name: 'New offer (seller)', description: 'd', variables: [], subject: 's', body: 'b', defaultSubject: 's', defaultBody: 'b', customized: false, updatedAt: null },
          ],
          emailConfigured: true,
        }),
      ),
      http.get('*/api/v1/admin/email-deliveries', () =>
        HttpResponse.json({
          deliveries: [
            { ...base, id: '6f1c1d3e-0000-4000-8000-0000000000b1', templateKey: 'offer_received', recipient: 'seller@example.com', status: 'failed', attempts: 6, lastError: 'refused', sentAt: null },
          ],
        }),
      ),
      http.post('*/api/v1/admin/email-deliveries/requeue', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ requeued: 1 })
      }),
    )
    renderApp('/admin/emails')
    const user = userEvent.setup()

    await user.click(await screen.findByRole('button', { name: 'Requeue the New offer (seller) email' }))
    expect(await screen.findByText('1 email was requeued.')).toBeInTheDocument()
    expect(bodies[0]).toEqual({ ids: ['6f1c1d3e-0000-4000-8000-0000000000b1'] })

    await user.selectOptions(screen.getByLabelText('Template'), 'offer_received')
    await user.click(await screen.findByRole('button', { name: 'Requeue all failed New offer (seller) emails' }))
    await waitFor(() => expect(bodies[1]).toEqual({ template: 'offer_received' }))
  })

  it('searches the audit log from the address and loads the next page', async () => {
    const urls: string[] = []
    const entry = {
      id: 10,
      actorId: admin.id,
      actorName: 'Test Seller',
      action: 'user.role_changed',
      entity: 'user',
      entityId: buyerId,
      data: { from: 'user', to: 'admin', ip: '203.0.113.4' },
      createdAt: '2026-11-01T15:04:00Z',
    }
    server.use(
      asAdmin,
      http.get('*/api/v1/admin/audit', ({ request }) => {
        urls.push(request.url)
        const cursor = new URL(request.url).searchParams.get('cursor')
        if (cursor) {
          return HttpResponse.json({
            entries: [{ ...entry, id: 9, action: 'deal.escrow_funded', data: {} }],
            nextCursor: '',
          })
        }
        return HttpResponse.json({ entries: [entry], nextCursor: '10' })
      }),
    )
    renderApp(`/admin/audit?entity=user&entityId=${buyerId}`)
    const user = userEvent.setup()
    expect(await screen.findByText('user.role_changed')).toBeInTheDocument()
    expect(screen.getByText(/203\.0\.113\.4/)).toBeInTheDocument()
    expect(screen.getByLabelText('Entity id')).toHaveValue(buyerId)
    expect(screen.getByLabelText('Entity')).toHaveValue('user')
    await waitFor(() => expect(urls.some((u) => u.includes('entity=user') && u.includes(`entityId=${buyerId}`))).toBe(true))

    await user.type(screen.getByLabelText('Action'), 'deal.escrow_funded')
    await user.click(screen.getByRole('button', { name: 'Search' }))
    await waitFor(() => expect(urls.some((u) => u.includes('action=deal.escrow_funded') && !u.includes('cursor='))).toBe(true))

    await user.click(await screen.findByRole('button', { name: 'Load more' }))
    await waitFor(() => expect(urls.some((u) => u.includes('cursor=10'))).toBe(true))
    expect(await screen.findByText('deal.escrow_funded')).toBeInTheDocument()
  })
})
