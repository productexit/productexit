import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { adminBoost, adminBoostDetail, boostId, boostMeta, boostReport, metaAdsConnection, runningBoost } from '../../test/mocks/fixtures'
import { testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const asRole = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))
const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 2, boostsNeedRefund: 1 }))
const png = http.get('*/api/v1/admin/boosts/:id/creatives/:file', () =>
  new HttpResponse(new Uint8Array([137, 80, 78, 71]), { headers: { 'Content-Type': 'image/png' } }))

const integrationList = {
  storageKeyDedicated: true,
  groups: [{
    id: 'meta_ads', label: 'Meta ads (boosts)', help: 'Boosts through the Marketing API.',
    settings: [{ key: 'META_SYSTEM_USER_TOKEN', label: 'System user token', help: '', secret: true, source: 'unset', set: false, value: '', hint: '' }],
  }],
}

beforeEach(() => {
  URL.createObjectURL = vi.fn(() => 'blob:preview')
  URL.revokeObjectURL = vi.fn()
})
afterEach(() => vi.restoreAllMocks())

describe('admin boosts', () => {
  it('lists a tab and counts the queues', async () => {
    const tabs: string[] = []
    server.use(
      asRole('support'),
      queues,
      http.get('*/api/v1/admin/boosts', ({ request }) => {
        tabs.push(new URL(request.url).searchParams.get('tab') ?? '')
        return HttpResponse.json({ boosts: [adminBoost()] })
      }),
    )
    renderApp('/admin/boosts')
    expect(await screen.findByRole('heading', { name: 'Boosts' })).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Snapcron' })).toHaveAttribute('href', `/admin/boosts/${boostId}`)
    expect(screen.getByText(/Seller approved · staff to approve/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'To review (2)' })).toHaveAttribute('aria-pressed', 'true')
    await userEvent.setup().click(screen.getByRole('button', { name: 'Needs refund (1)' }))
    await waitFor(() => expect(tabs).toEqual(['to_review', 'needs_refund']))
    const nav = screen.getByRole('navigation', { name: 'Admin' })
    expect(within(nav).getByRole('link', { name: /Boosts/ })).toHaveTextContent('2')
  })

  it('shows staff what to paste into Ads Manager and lets an admin approve', async () => {
    let approved = false
    server.use(
      asRole('admin'),
      queues,
      png,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail())),
      http.post('*/api/v1/admin/boosts/:id/approve', () => {
        approved = true
        return HttpResponse.json(adminBoostDetail({ status: 'approved', tab: 'to_launch', staffApprovedAt: '2026-12-02T00:00:00Z', staffApprover: 'Ada' }))
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    expect(await screen.findByRole('heading', { name: 'Boost for Snapcron' })).toBeInTheDocument()
    expect(screen.getByText('PE-boost-60000000')).toBeInTheDocument()
    expect(screen.getByText('$200.00 lifetime budget (USD)')).toBeInTheDocument()
    expect(screen.getByText(/utm_campaign=boost-60000000/)).toBeInTheDocument()
    expect(screen.getByText(/Left out because they are sanctioned: RU/)).toBeInTheDocument()
    await waitFor(() => expect(within(screen.getByRole('main')).getAllByRole('img')).toHaveLength(3))

    await user.click(screen.getByRole('button', { name: 'Copy Website URL' }))
    await expect(navigator.clipboard.readText()).resolves.toContain('?src=boost')
    expect(await screen.findByText('Copied')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Approve the ad' }))
    await waitFor(() => expect(screen.getByText('Approved, waiting to launch')).toHaveFocus())
    expect(approved).toBe(true)
    expect(screen.queryByRole('button', { name: 'Approve the ad' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Mark launched' })).toBeInTheDocument()
  })

  it('rejects only after a confirmation with a reason', async () => {
    const reasons: unknown[] = []
    server.use(
      asRole('admin'),
      queues,
      png,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail())),
      http.post('*/api/v1/admin/boosts/:id/reject', async ({ request }) => {
        reasons.push(await request.json())
        return HttpResponse.json(adminBoostDetail({ status: 'rejected', tab: 'needs_refund', refundCents: 29_900, refundFlaggedAt: '2026-12-02T00:00:00Z', refundReason: 'rejected' }))
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    await user.click(await screen.findByRole('button', { name: 'Reject' }))
    const dialog = screen.getByRole('dialog', { name: 'Reject this boost?' })
    expect(dialog).toHaveTextContent('full refund of $299 is flagged')
    await user.type(within(dialog).getByLabelText('Reason (sent to the seller)'), 'Earnings claim in the tagline.')
    await user.click(within(dialog).getByRole('button', { name: 'Reject the boost' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(reasons).toEqual([{ reason: 'Earnings claim in the tagline.' }])
    expect(screen.getByText('Not approved')).toHaveFocus()
    expect(screen.getByRole('heading', { name: 'Refund' })).toBeInTheDocument()
  })

  it('marks a boost launched and enters stats by row and by CSV', async () => {
    const bodies: { path: string; body: unknown }[] = []
    const launched = adminBoostDetail({ ...runningBoost(), previewUrls: {}, tab: 'running', external: { meta_campaign_id: '1202' } })
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail({ status: 'approved', tab: 'to_launch', staffApprovedAt: '2026-12-01T00:00:00Z' }))),
      http.post('*/api/v1/admin/boosts/:id/launch', async ({ request }) => {
        bodies.push({ path: 'launch', body: await request.json() })
        return HttpResponse.json(launched)
      }),
      http.post('*/api/v1/admin/boosts/:id/stats', async ({ request }) => {
        bodies.push({ path: 'stats', body: await request.json() })
        return HttpResponse.json(launched)
      }),
      http.post('*/api/v1/admin/boosts/:id/stats/csv', async ({ request }) => {
        bodies.push({ path: 'csv', body: await request.json() })
        return HttpResponse.json({ error: { code: 'VALIDATION', message: 'No rows to import.' } }, { status: 400 })
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    await user.click(await screen.findByRole('button', { name: 'Mark launched' }))
    await user.type(screen.getByLabelText('Meta campaign id'), '1202')
    await user.click(screen.getByRole('button', { name: 'Record the launch' }))
    await waitFor(() => expect(bodies).toEqual([{ path: 'launch', body: { startsAt: null, metaCampaignId: '1202' } }]))
    await waitFor(() => expect(screen.getByText('Running', { selector: 'p' })).toHaveFocus())

    await user.click(screen.getByRole('button', { name: 'Enter daily stats' }))
    const day = screen.getByLabelText('Day, row 1')
    await user.clear(day)
    await user.type(day, '2026-12-03')
    await user.type(screen.getByLabelText('Impressions, row 1'), '4,000')
    await user.type(screen.getByLabelText('Reach, row 1'), '1800')
    await user.type(screen.getByLabelText('Link clicks, row 1'), '50')
    await user.type(screen.getByLabelText('Spend in dollars, row 1'), '29.50')
    const reach = screen.getByLabelText(/Lifetime reach/)
    await user.clear(reach)
    await user.type(reach, '5300')
    await user.click(screen.getByRole('button', { name: 'Save stats' }))
    await waitFor(() => expect(bodies[1]).toEqual({
      path: 'stats',
      body: { days: [{ day: '2026-12-03', impressions: 4000, reach: 1800, clicks: 50, spendCents: 2950 }], lifetimeReach: 5300 },
    }))

    await user.click(screen.getByRole('button', { name: 'Enter daily stats' }))
    await user.click(screen.getByRole('button', { name: 'Paste CSV' }))
    await user.type(screen.getByLabelText(/CSV exported from Ads Manager/), 'Day,Impressions')
    await user.click(screen.getByRole('button', { name: 'Save stats' }))
    expect(await screen.findByText('No rows to import.')).toBeInTheDocument()
    expect(bodies[2]).toEqual({ path: 'csv', body: { csv: 'Day,Impressions', lifetimeReach: 5200 } })
  })

  it('ends a running boost early after a confirmation, and pauses with a reason', async () => {
    const bodies: { path: string; body: unknown }[] = []
    const running = adminBoostDetail({ ...runningBoost(), previewUrls: {}, tab: 'running' })
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(running)),
      http.post('*/api/v1/admin/boosts/:id/pause', async ({ request }) => {
        bodies.push({ path: 'pause', body: await request.json() })
        return HttpResponse.json({ ...running, status: 'paused', pauseReason: 'platform_rejected' })
      }),
      http.post('*/api/v1/admin/boosts/:id/end', async ({ request }) => {
        bodies.push({ path: 'end', body: await request.json() })
        return HttpResponse.json({ ...running, status: 'completed', endReason: 'staff_ended', tab: 'done' })
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    await user.click(await screen.findByRole('button', { name: 'Pause' }))
    await user.click(screen.getByLabelText(/Meta stopped the ad/))
    await user.type(screen.getByLabelText('Note'), 'Disapproved for policy.')
    await user.click(screen.getByRole('button', { name: 'Pause the boost' }))
    await waitFor(() => expect(bodies[0]).toEqual({ path: 'pause', body: { reason: 'platform_rejected', note: 'Disapproved for policy.' } }))
    expect(await screen.findByRole('button', { name: 'Resume' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'End early' }))
    const dialog = screen.getByRole('dialog', { name: 'End this boost early?' })
    expect(dialog).toHaveTextContent(/unspent media budget/)
    await user.type(within(dialog).getByLabelText('Note'), 'Seller asked.')
    await user.click(within(dialog).getByRole('button', { name: 'End the boost' }))
    await waitFor(() => expect(bodies[1]).toEqual({ path: 'end', body: { note: 'Seller asked.' } }))
    await waitFor(() => expect(screen.getByText('Completed', { selector: 'p' })).toHaveFocus())
    expect(screen.queryByRole('button', { name: 'End early' })).not.toBeInTheDocument()
  })

  it('shows a Marketing API boost with Ads Manager links, no hand steps, and force-syncs it', async () => {
    let synced = 0
    const running = adminBoostDetail({
      ...runningBoost(), previewUrls: {}, tab: 'running', fulfilment: 'meta_api', lastSyncedAt: '2026-12-08T09:30:00Z',
      external: { meta_campaign_id: '238000001' }, meta: boostMeta({ desiredStatus: 'paused', appliedStatus: 'active' }),
    })
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(running)),
      http.post('*/api/v1/admin/boosts/:id/sync', () => {
        synced++
        return HttpResponse.json({ ...running, meta: boostMeta({ desiredStatus: 'paused', appliedStatus: 'paused' }) })
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    expect(await screen.findByRole('heading', { name: 'Meta Marketing API' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /238000001/ })).toHaveAttribute('href', expect.stringContaining('selected_campaign_ids=238000001'))
    expect(screen.getByRole('link', { name: /238000004/ })).toHaveAttribute('href', expect.stringContaining('selected_ad_ids=238000004'))
    expect(screen.getByText('Paused (being applied)')).toBeInTheDocument()
    expect(screen.getByText('Meta Marketing API', { selector: 'dd' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Mark launched' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Enter daily stats' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'End early' }))
    expect(screen.getByRole('dialog', { name: 'End this boost early?' })).toHaveTextContent(/paused in Meta within a minute/)
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel' }))
    await user.click(screen.getByRole('button', { name: 'Force sync' }))
    await waitFor(() => expect(synced).toBe(1))
    await waitFor(() => expect(screen.getAllByText('Paused', { selector: 'dd' })).toHaveLength(2))
  })

  it('retries once after Meta rejects the ad, with the feedback shown', async () => {
    let retried = 0
    const rejected = adminBoostDetail({
      ...runningBoost(), previewUrls: {}, status: 'rejected', tab: 'needs_refund', fulfilment: 'meta_api', endReason: 'rejected',
      meta: boostMeta({ effectiveStatus: 'DISAPPROVED', reviewFeedback: 'Financial claims: no income claims.', canRetry: true, desiredStatus: 'stopped', appliedStatus: 'paused' }),
    })
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(rejected)),
      http.post('*/api/v1/admin/boosts/:id/retry', () => {
        retried++
        return HttpResponse.json({ ...rejected, status: 'approved', tab: 'to_launch', endReason: '', meta: boostMeta({ retries: 1, desiredStatus: '' }) })
      }),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    expect(await screen.findByText('Financial claims: no income claims.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Edit copy' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Retry with Meta' }))
    await waitFor(() => expect(retried).toBe(1))
    await waitFor(() => expect(screen.getByText('Approved, waiting to launch', { selector: 'p' })).toHaveFocus())
    expect(screen.queryByRole('button', { name: /Retry/ })).not.toBeInTheDocument()
    // The launcher owns an approved API boost: no hand launch.
    expect(screen.queryByRole('button', { name: 'Mark launched' })).not.toBeInTheDocument()
  })

  it('starts each panel in its first field and returns focus to its button on Cancel', async () => {
    server.use(
      asRole('admin'),
      queues,
      png,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail({ ...runningBoost(), previewUrls: {}, tab: 'running' }))),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    for (const [opener, field] of [['Enter daily stats', 'Day, row 1'], ['Pause', /Product Exit paused it/]] as const) {
      const button = await screen.findByRole('button', { name: opener })
      await user.click(button)
      expect(screen.getByLabelText(field)).toHaveFocus()
      await user.click(screen.getByRole('button', { name: 'Cancel' }))
      await waitFor(() => expect(screen.getByRole('button', { name: opener })).toHaveFocus())
    }
  })

  it('starts Edit copy in the headline and returns focus to it on Cancel', async () => {
    server.use(
      asRole('admin'),
      queues,
      png,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail())),
    )
    const user = userEvent.setup()
    renderApp(`/admin/boosts/${boostId}`)
    for (const [opener, field] of [['Edit copy', 'Headline'], ['Request changes', 'What the seller should change']] as const) {
      await user.click(await screen.findByRole('button', { name: opener }))
      expect(screen.getByLabelText(field)).toHaveFocus()
      await user.click(screen.getByRole('button', { name: 'Cancel' }))
      await waitFor(() => expect(screen.getByRole('button', { name: opener })).toHaveFocus())
    }
  })

  it('refreshes the Meta connection after its credentials are saved', async () => {
    let connectionReads = 0
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/integrations', () => HttpResponse.json(integrationList)),
      http.put('*/api/v1/admin/integrations', () => HttpResponse.json(integrationList)),
      http.get('*/api/v1/admin/integrations/meta-ads', () => {
        connectionReads++
        return HttpResponse.json(connectionReads === 1
          ? { ...metaAdsConnection, configured: false, ok: false, missing: ['META_SYSTEM_USER_TOKEN'] }
          : metaAdsConnection)
      }),
    )
    const user = userEvent.setup()
    renderApp('/admin/integrations')
    expect(await screen.findByText(/Not connected: boosts are run by hand/)).toBeInTheDocument()
    await user.type(screen.getByLabelText(/System user token/), 'EAAG-new')
    await user.click(screen.getByRole('button', { name: 'Save Meta ads (boosts)' }))
    expect(await screen.findByText(/Connected: approved boosts are launched/)).toBeInTheDocument()
    expect(connectionReads).toBe(2)
  })

  it('shows the Meta connection on the integrations page', async () => {
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/integrations', () => HttpResponse.json({
        storageKeyDedicated: true,
        groups: [{ id: 'meta_ads', label: 'Meta ads (boosts)', help: 'Boosts through the Marketing API.', settings: [] }],
      })),
      http.get('*/api/v1/admin/integrations/meta-ads', () => HttpResponse.json(metaAdsConnection)),
    )
    renderApp('/admin/integrations')
    expect(await screen.findByText(/Connected: approved boosts are launched/)).toBeInTheDocument()
    expect(screen.getByText(/Spending limit \$10,000, \$9,876.55 left/)).toBeInTheDocument()
  })

  it('is read-only for support', async () => {
    server.use(
      asRole('support'),
      queues,
      png,
      http.get('*/api/v1/admin/boosts/:id', () => HttpResponse.json(adminBoostDetail({ canAct: false }))),
    )
    renderApp(`/admin/boosts/${boostId}`)
    expect(await screen.findByText(/Read-only: only admins can act/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Approve the ad' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Reject' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Copy Campaign, ad set and ad name' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Priya N.' })).not.toBeInTheDocument()
  })

  it('reports the boost numbers on the billing page for the chosen period', async () => {
    const periods: string[] = []
    server.use(
      asRole('admin'),
      queues,
      http.get('*/api/v1/admin/billing/report', ({ request }) => {
        const days = new URL(request.url).searchParams.get('days') ?? ''
        periods.push(days)
        return HttpResponse.json({ products: [], refundsDue: [], tasks: [], boosts: { ...boostReport, periodDays: Number(days) } })
      }),
    )
    renderApp('/admin/billing')
    const section = await screen.findByRole('region', { name: 'Boosts' })
    expect(within(section).getByText('$495')).toBeInTheDocument()
    expect(within(section).getByText('$610')).toBeInTheDocument()
    expect(within(section).getByText('$0.68')).toBeInTheDocument()
    expect(within(section).getByText('2 yes, 1 no')).toBeInTheDocument()
    expect(within(section).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Running: 2', 'Completed: 3'])
    await userEvent.setup().selectOptions(within(section).getByLabelText(/Period/), '90')
    await waitFor(() => expect(periods).toEqual(['30', '90']))
    expect(await within(section).findByText(/last 90 days/)).toBeInTheDocument()
  })
})
