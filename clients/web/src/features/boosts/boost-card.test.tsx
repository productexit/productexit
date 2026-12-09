import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { boost, listedProduct, runningBoost, studioBoost } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { boostStatusSchema, type BoostStatus } from './schemas'

const listed = listedProduct()
const path = `/studio/listings/${listed.id}`
const png = http.get('*/api/v1/studio/products/:id/boost/creatives/:file', () =>
  new HttpResponse(new Uint8Array([137, 80, 78, 71]), { headers: { 'Content-Type': 'image/png' } }))

function setup(card: ReturnType<typeof studioBoost>, ...extra: Parameters<typeof server.use>) {
  server.use(
    signedIn,
    png,
    http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listed })),
    http.get('*/api/v1/studio/products/:id/boost', () => HttpResponse.json(card)),
    ...extra,
  )
  renderApp(path)
  return screen.findByRole('region', { name: 'Boost on Facebook and Instagram' })
}

beforeEach(() => {
  // jsdom has no object URLs; the previews only need a string.
  URL.createObjectURL = vi.fn(() => 'blob:preview')
  URL.revokeObjectURL = vi.fn()
})
afterEach(() => vi.restoreAllMocks())

describe('Studio boost card', () => {
  it('sells the packages honestly and sends the purchase to Checkout', async () => {
    const checkouts: unknown[] = []
    const card = await setup(
      studioBoost(),
      http.post('*/api/v1/billing/checkout', async ({ request }) => {
        checkouts.push(await request.json())
        return HttpResponse.json({ url: 'about:blank#checkout', sessionId: 'cs_1' })
      }),
    )
    expect(within(card).getByRole('heading', { name: 'Not boosted' })).toBeInTheDocument()
    expect(within(card).getByText('$299')).toBeInTheDocument()
    expect(within(card).getByText(/reaches at least 8,000 people/)).toBeInTheDocument()
    expect(within(card).getByText(/buyers, offers or a sale/)).toBeInTheDocument()
    await userEvent.setup().click(within(card).getByRole('button', { name: 'Boost for 7 days, $299' }))
    await waitFor(() =>
      expect(checkouts).toEqual([{ productKey: 'boost_starter', context: { productId: listed.id, returnPath: path } }]))
  })

  it('explains why a listing cannot be boosted and keeps the buttons inert', async () => {
    let posted = false
    const card = await setup(
      studioBoost({
        eligibility: { eligible: false, reason: 'not_public', detail: 'early_access', message: '' },
      }),
      http.post('*/api/v1/billing/checkout', () => {
        posted = true
        return HttpResponse.json({ url: 'about:blank', sessionId: 'cs_1' })
      }),
    )
    expect(within(card).getByText(/after early access ends/)).toBeInTheDocument()
    const buy = within(card).getByRole('button', { name: /Boost for 14 days/ })
    expect(buy).toHaveAttribute('aria-disabled', 'true')
    expect(buy).toHaveAccessibleDescription(/after early access ends/)
    await userEvent.setup().click(buy)
    expect(posted).toBe(false)
  })

  it('prefers the server message for eligibility', async () => {
    const card = await setup(studioBoost({
      packages: [],
      eligibility: { eligible: false, reason: 'not_public', detail: 'under_offer', message: "The listing is under offer, so it can't be boosted now." },
    }))
    expect(within(card).getByText(/under offer, so it can't be boosted now/)).toBeInTheDocument()
  })

  it('shows the three previews and moves focus to the status after Approve', async () => {
    let approved: unknown = null
    const card = await setup(
      studioBoost({ current: boost() }),
      http.post('*/api/v1/studio/products/:id/boost/approve', async ({ request }) => {
        approved = await request.json()
        return HttpResponse.json(studioBoost({ current: boost({ sellerApprovedAt: '2026-12-02T00:00:00Z', canApprove: false }) }))
      }),
    )
    expect(within(card).getByRole('heading', { name: 'Boost: Waiting for approval' })).toBeInTheDocument()
    await waitFor(() => expect(within(card).getAllByRole('img')).toHaveLength(3))
    expect(within(card).getAllByText('Sponsored · Featured on Product Exit')).toHaveLength(3)
    expect(within(card).getAllByText('Snapcron').length).toBeGreaterThan(0)
    const user = userEvent.setup()
    await user.click(within(card).getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(within(card).queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument())
    // The approval names the creative version the seller saw.
    expect(approved).toEqual({ creativeVersion: boost().creative.version })
    await waitFor(() => expect(within(card).getByRole('heading', { name: 'Boost: Waiting for approval' })).toHaveFocus())
    expect(within(card).getByRole('status')).toHaveTextContent('You approved the ad.')
    expect(within(card).getByText(/Product Exit is reviewing it/)).toBeInTheDocument()
  })

  it('counts characters while editing and shows the server refusal', async () => {
    const sent: unknown[] = []
    const card = await setup(
      studioBoost({ current: boost() }),
      http.put('*/api/v1/studio/products/:id/boost/copy', async ({ request }) => {
        sent.push(await request.json())
        return HttpResponse.json(
          { error: { code: 'VALIDATION', message: "The headline can't contain a link or web address. The ad already links to your listing." } },
          { status: 400 },
        )
      }),
    )
    const user = userEvent.setup()
    await user.click(within(card).getByRole('button', { name: 'Edit text' }))
    const headline = within(card).getByLabelText('Headline')
    expect(headline).toHaveAccessibleDescription('8 of 40 characters')
    await user.clear(headline)
    await user.type(headline, 'x'.repeat(42))
    expect(headline).toHaveAccessibleDescription('42 of 40 characters, 2 too many')
    expect(within(card).getByRole('button', { name: 'Save text' })).toBeDisabled()
    await user.clear(headline)
    await user.type(headline, 'snapcron.io')
    await user.click(within(card).getByRole('button', { name: 'Save text' }))
    expect(await within(card).findByRole('alert')).toHaveTextContent(/can't contain a link/)
    expect(sent).toEqual([{ headline: 'snapcron.io', primaryText: boost().creative.copy.primaryText }])
  })

  it('starts editing in the first field and returns focus to Edit text on cancel', async () => {
    const card = await setup(studioBoost({ current: boost() }))
    const user = userEvent.setup()
    await user.click(within(card).getByRole('button', { name: 'Edit text' }))
    expect(within(card).getByLabelText('Headline')).toHaveFocus()
    await user.click(within(card).getByRole('button', { name: 'Cancel' }))
    expect(within(card).queryByLabelText('Headline')).not.toBeInTheDocument()
    await waitFor(() => expect(within(card).getByRole('button', { name: 'Edit text' })).toHaveFocus())
  })

  it('reloads the card when Checkout says the listing can no longer be boosted', async () => {
    let boosted = false
    server.use(
      http.post('*/api/v1/billing/checkout', () => {
        boosted = true
        return HttpResponse.json(
          { error: { code: 'BOOST_NOT_AVAILABLE', message: 'This listing already has a boost.', reason: 'already_boosted' } },
          { status: 409 },
        )
      }),
    )
    const card = await setup(studioBoost())
    // Later reads of the card (only a refetch) see the listing boosted.
    server.use(
      http.get('*/api/v1/studio/products/:id/boost', () =>
        HttpResponse.json(boosted
          ? studioBoost({ eligibility: { eligible: false, reason: 'already_boosted', detail: 'already_boosted', message: '' } })
          : studioBoost())),
    )
    await userEvent.setup().click(within(card).getByRole('button', { name: 'Boost for 7 days, $299' }))
    expect(await within(card).findByText(/already has a boost. One boost runs at a time/)).toBeInTheDocument()
    expect(within(card).getByRole('button', { name: /Boost for 7 days/ })).toHaveAttribute('aria-disabled', 'true')
  })

  it('saves edited text and moves focus to the status', async () => {
    const card = await setup(
      studioBoost({ current: boost({ status: 'changes_requested', canApprove: false, reviewNote: 'Drop the exclamation marks.' }) }),
      http.put('*/api/v1/studio/products/:id/boost/copy', () => HttpResponse.json(studioBoost({ current: boost() }))),
    )
    expect(within(card).getByText('Drop the exclamation marks.')).toBeInTheDocument()
    const user = userEvent.setup()
    await user.click(within(card).getByRole('button', { name: 'Edit text' }))
    await user.type(within(card).getByLabelText('Primary text'), ' Calm.')
    await user.click(within(card).getByRole('button', { name: 'Save text' }))
    await waitFor(() => expect(within(card).getByRole('heading', { name: 'Boost: Waiting for approval' })).toHaveFocus())
    expect(within(card).queryByLabelText('Headline')).not.toBeInTheDocument()
  })

  it('confirms a cancellation with the full refund, then shows it in the history', async () => {
    let cancelled = false
    const ended = boost({
      status: 'cancelled', canEdit: false, canApprove: false, canCancel: false, endReason: 'seller_cancelled',
      endedAt: '2026-12-02T00:00:00Z', refundCents: 29_900, refundReason: 'seller_cancelled', refundFlaggedAt: '2026-12-02T00:00:00Z',
    })
    const card = await setup(
      studioBoost({ current: boost() }),
      http.post('*/api/v1/studio/products/:id/boost/cancel', () => {
        cancelled = true
        return HttpResponse.json(studioBoost({ history: [ended], eligibility: { eligible: true, reason: '', detail: '', message: '' } }))
      }),
    )
    const user = userEvent.setup()
    await user.click(within(card).getByRole('button', { name: 'Cancel boost' }))
    const dialog = screen.getByRole('dialog', { name: 'Cancel this boost?' })
    expect(dialog).toHaveTextContent('full refund of $299')
    await user.click(within(dialog).getByRole('button', { name: 'Keep the boost' }))
    expect(cancelled).toBe(false)
    await user.click(within(card).getByRole('button', { name: 'Cancel boost' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel boost' }))
    await waitFor(() => expect(within(card).getByRole('heading', { name: 'Not boosted' })).toHaveFocus())
    expect(cancelled).toBe(true)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(within(card).getByRole('status')).toHaveTextContent('Boost cancelled. A full refund of $299 is on its way.')
    expect(within(card).getByText(/You cancelled it before it started/)).toBeInTheDocument()
    expect(within(card).getByText(/A refund of \$299 is being issued/)).toBeInTheDocument()
  })

  it('shows the results of a running boost, labelled as during the boost', async () => {
    const card = await setup(studioBoost({ current: runningBoost() }))
    expect(within(card).getByRole('heading', { name: 'Boost: Running' })).toBeInTheDocument()
    expect(within(card).getByText('5,200')).toBeInTheDocument()
    expect(within(card).getByText('Aiming for at least 8,000')).toBeInTheDocument()
    expect(within(card).getByText('of $200 media budget')).toBeInTheDocument()
    expect(within(card).getByText('$85')).toBeInTheDocument()
    expect(within(card).getByRole('table', { name: /Clicks, impressions, reach and spend by day/ })).toBeInTheDocument()
    expect(within(card).getByRole('heading', { name: 'During your boost' })).toBeInTheDocument()
    expect(within(card).getByText(/Not all of it came from the ad/)).toBeInTheDocument()
    expect(within(card).queryByText(/caused by/)).not.toBeInTheDocument()
    expect(within(card).queryByRole('button', { name: 'Cancel boost' })).not.toBeInTheDocument()
  })

  it('says why a boost is paused in plain words', async () => {
    const card = await setup(studioBoost({ current: runningBoost({ status: 'paused', pauseReason: 'under_offer' }) }))
    expect(within(card).getByText(/Paused while the listing is under offer/)).toBeInTheDocument()
  })

  it('asks for approval again when the NDA mask changed', async () => {
    const card = await setup(studioBoost({
      current: runningBoost({ status: 'paused', pauseReason: 'mask_changed', canApprove: true, canEdit: true, sellerApprovedAt: null, staffApprovedAt: null }),
    }))
    expect(within(card).getByText(/NDA now hides something the ad showed/)).toBeInTheDocument()
    expect(within(card).getByRole('button', { name: 'Approve' })).toBeInTheDocument()
  })

  it('shows a partial reach refund on a completed boost', async () => {
    const card = await setup(studioBoost({
      history: [runningBoost({
        status: 'completed', endReason: 'completed', endedAt: '2026-12-09T00:00:00Z', daysLeft: null,
        refundCents: 7_000, refundFlaggedAt: '2026-12-11T00:00:00Z', refundIssuedAt: '2026-12-12T00:00:00Z', refundIssuedCents: 7_000,
      })],
    }))
    await userEvent.setup().click(within(card).getByText(/Boost, 7 days/, { selector: 'summary *' }))
    expect(within(card).getByText(/Reached 5,200 of the 8,000 people promised/)).toBeInTheDocument()
    expect(within(card).getByText(/Refunded \$70 on/)).toBeInTheDocument()
  })

  const active: BoostStatus[] = ['pending_approval', 'changes_requested', 'approved', 'scheduled', 'running', 'paused']
  it.each(boostStatusSchema.options)('renders a %s boost', async (status) => {
    const b = runningBoost({ status, pauseReason: status === 'paused' ? 'staff' : '', endReason: active.includes(status) ? '' : 'staff_ended' })
    const card = await setup(active.includes(status) ? studioBoost({ current: b }) : studioBoost({ history: [b] }))
    if (active.includes(status)) {
      expect(within(card).getByRole('heading', { level: 3, name: /^Boost: / })).toBeInTheDocument()
    } else {
      expect(within(card).getByRole('heading', { name: 'Not boosted' })).toBeInTheDocument()
      expect(within(card).getByRole('heading', { name: 'Past boosts' })).toBeInTheDocument()
    }
  })
})
