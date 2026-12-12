import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId } from '../../test/mocks/fixtures'
import { signedIn, testConsent } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const unsigned = { body: '', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '', documentHash: 'hash-1', blanks: [] }
const at = '2026-11-20T00:00:00Z'

/** A share sale with a seller note, as the server sends it (migration 048). */
function shareDeal(overrides: Record<string, unknown> = {}) {
  const item = (n: number, kind: string, title: string) => ({
    id: `50000000-0000-4000-8000-00000000000${n}`, kind, code: `SH${n}`, title, detail: '', sentAt: null, sellerNote: '', confirmedAt: null,
  })
  return deal({
    saleType: 'share',
    upfrontCents: 4_000_000,
    items: [
      item(1, 'share_transfer', 'Share transfer instrument'),
      item(2, 'register_update', 'Share register updated'),
      item(3, 'director_resignations', 'Director resignations'),
    ],
    agreements: ['share_purchase', 'transition_services', 'non_compete_support'].map((kind) => ({ kind, ...unsigned })),
    activity: [
      { id: 'e-9', type: 'event', kind: 'agreement_signed', actorName: 'Priya N.', body: '', data: { agreement: 'share_purchase', role: 'seller' }, createdAt: at },
    ],
    ...overrides,
  })
}

const structure = {
  saleType: 'share',
  disclosure: { jurisdiction: 'Delaware', confirmedAt: at },
  sellerNote: {
    principalCents: 2_000_000, rateBps: 800, termMonths: 12, frequency: 'quarterly', status: 'accepted', upfrontCents: 4_000_000,
    deferredFeeCents: 100_000, acceptedName: 'Priya Nair', acceptedAt: at, buyerSignedName: '', buyerSignedAt: '',
    documentText: 'Promissory note (seller financing)', documentHash: 'note-1',
  },
  installments: [{
    id: '60000000-0000-4000-8000-000000000001', seq: 1, dueOn: '2027-02-20', principalCents: 500_000, interestCents: 40_000,
    amountCents: 540_000, buyerConfirmedAt: null, sellerConfirmedAt: null, paidAt: null,
  }],
  earnout: { kind: 'mrr_target', percentBps: null, targetMrrCents: 900_000, amountCents: 500_000, months: 12, intervalMonths: 6, status: 'accepted', acceptedAt: at,
    acceptedName: 'Priya Nair', documentText: 'Earnout', documentHash: 'earnout-1' },
  measurements: [{
    id: '70000000-0000-4000-8000-000000000001', seq: 1, measureOn: '2027-05-20', status: 'due', mrrCents: null, trailingRevenueCents: null,
    achieved: null, paymentCents: null, buyerConfirmedAt: null, sellerConfirmedAt: null, paidAt: null,
  }],
  transitionPlan: { hoursPerWeek: 2.5, durationWeeks: 4, channels: ['email', 'video'], tasks: ['Walk through billing'], hoursAgreed: 10, hoursUsed: 0, hoursLogged: 1.5 },
  supportSessions: [{ id: '80000000-0000-4000-8000-000000000001', hours: 1.5, sessionOn: '2026-11-25', notes: 'Kickoff', buyerConfirmedAt: null }],
}

const room = (d: ReturnType<typeof deal>, s: unknown = structure) => [
  signedIn,
  http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: d })),
  http.get('*/api/v1/deals/:id/structure', () => HttpResponse.json(s as Record<string, unknown>)),
]

describe('share-sale deal room', () => {
  it('opens, with the share agreement, checklist, note and earnout', async () => {
    server.use(...room(shareDeal({ status: 'awaiting_signatures', agreementsSignedAt: null, fundedAt: null, escrowHeldCents: 0 })))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByRole('heading', { name: 'Deal room: ShipLog' })).toBeInTheDocument()
    expect(screen.getAllByText('Share purchase agreement').length).toBeGreaterThan(0)
    for (const title of ['Share transfer instrument', 'Share register updated', 'Director resignations']) {
      expect(screen.getByText(title)).toBeInTheDocument()
    }
    expect(screen.getByText('Priya N. signed the Share purchase agreement.')).toBeInTheDocument()
    expect(await screen.findByText('Share sale: the company itself changes hands.')).toBeInTheDocument()
    expect(screen.getByText(/Registered in Delaware/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Payment schedule' })).toBeInTheDocument()
    expect(screen.getByText(/if MRR reaches/)).toBeInTheDocument()
    expect(screen.queryByText("We couldn't load this deal")).not.toBeInTheDocument()
  })

  it('shows the upfront amount, not the full price, on the escrow card before funding', async () => {
    const d = shareDeal({ status: 'awaiting_funding', amountCents: 6_000_000, upfrontCents: 4_000_000, fundedAt: null, escrowHeldCents: 0, escrow: null })
    server.use(...room(d))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText('Not funded yet')).toBeInTheDocument()
    expect(screen.getByText('Not funded yet').nextElementSibling).toHaveTextContent('$40,000')
  })

  it('has the seller read an earnout and consent before signing it', async () => {
    let signed: unknown
    server.use(
      ...room(shareDeal({ status: 'awaiting_signatures', viewerRole: 'seller', agreementsSignedAt: null, fundedAt: null, escrowHeldCents: 0 }), {
        ...structure,
        earnout: { ...structure.earnout, status: 'proposed', acceptedAt: null, acceptedName: '', documentText: 'Earnout\n\nDeal: PE-1' },
      }),
      http.post('*/api/v1/deals/:id/earnout/accept', async ({ request }) => {
        signed = await request.json()
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const button = await screen.findByRole('button', { name: 'Accept the earnout' })
    const form = within(button.closest('form')!)
    expect(form.getByRole('region', { name: 'Earnout text' })).toHaveTextContent('Deal: PE-1')
    await user.type(form.getByLabelText('Type your full name to accept'), 'Priya Nair')
    expect(button).toBeDisabled()
    await user.click(await form.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(button)
    await waitFor(() => expect(signed).toEqual({ signedName: 'Priya Nair', electronicRecordsConsent: true, consentVersion: testConsent.version, documentHash: 'earnout-1' }))
  })

  it('opens a deal that staff cancelled by removing the listing', async () => {
    const event = { id: 'e-10', type: 'event', kind: 'cancelled_by_staff', actorName: 'Sam S.', body: '', data: { reason: 'Stolen code' }, createdAt: at }
    server.use(...room(shareDeal({ status: 'cancelled', activity: [event] })))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText('Product Exit support removed the listing and cancelled the deal: Stolen code.')).toBeInTheDocument()
  })

  it('accepts the 201 answer when the seller logs a support session', async () => {
    let logged: unknown
    server.use(
      ...room(shareDeal({ status: 'completed', viewerRole: 'seller', completedAt: at })),
      http.get('*/api/v1/deals/:id/review', () =>
        HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'No review.' } }, { status: 404 })),
      http.post('*/api/v1/deals/:id/support-sessions', async ({ request }) => {
        logged = await request.json()
        return HttpResponse.json({ id: '80000000-0000-4000-8000-000000000002' }, { status: 201 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const button = await screen.findByRole('button', { name: 'Log the session' })
    const form = within(button.closest('form')!)
    const hours = form.getByLabelText('Hours')
    await user.type(hours, '2')
    await user.type(form.getByLabelText('Date'), '2026-11-28')
    await user.click(button)
    await waitFor(() => expect(logged).toEqual({ hours: 2, sessionOn: '2026-11-28', notes: '' }))
    // The form clears only when the mutation succeeds.
    await waitFor(() => expect(hours).toHaveValue(null))
    expect(form.queryByRole('alert')).not.toBeInTheDocument()
  })
})
