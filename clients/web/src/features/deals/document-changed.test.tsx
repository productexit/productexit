import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId, listingDetail, listingId } from '../../test/mocks/fixtures'
import { signedIn, testConsent } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const message = 'This document changed since you opened it. Review it again before you sign.'
const refused = () => HttpResponse.json({ error: { code: 'DOCUMENT_CHANGED', message } }, { status: 409 })
const open = { agreementsSignedAt: null, fundedAt: null, escrowHeldCents: 0 }

const note = (version: string, principalCents: number) => ({
  principalCents, rateBps: 0, termMonths: 12, frequency: 'monthly', status: 'proposed', upfrontCents: 1_000_000, deferredFeeCents: 0,
  acceptedName: '', acceptedAt: '', buyerSignedName: '', buyerSignedAt: '', documentText: `Promissory note ${version}`, documentHash: version,
})
const structure = (sellerNote: unknown) => ({
  saleType: 'asset', disclosure: null, sellerNote, installments: [], earnout: null, measurements: [], transitionPlan: null, supportSessions: [],
})

const agreement = (version: string) => ({
  kind: 'asset_purchase', body: `Asset purchase ${version}`, buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '',
  documentHash: version, blanks: [],
})

const consentBox = { name: /agree to sign electronically/ }

describe('a document that changed before it was signed', () => {
  it('shows the seller the new note, clears the consent and keeps them on the form', async () => {
    const sent: { documentHash: string }[] = []
    let current = note('v1', 100_000)
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ ...open, status: 'awaiting_funding', viewerRole: 'seller' }) })),
      http.get('*/api/v1/deals/:id/structure', () => HttpResponse.json(structure(current))),
      http.post('*/api/v1/deals/:id/seller-note/accept', async ({ request }) => {
        const body = (await request.json()) as { documentHash: string }
        sent.push(body)
        return body.documentHash === current.documentHash ? new HttpResponse(null, { status: 204 }) : refused()
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const form = within((await screen.findByRole('button', { name: 'Accept the note' })).closest('form')!)
    expect(form.getByRole('region', { name: 'Seller note text' })).toHaveTextContent('Promissory note v1')
    await user.type(form.getByLabelText('Type your full name to accept'), 'Priya Nair')
    await user.click(await form.findByRole('checkbox', consentBox))

    current = note('v2', 4_400_000) // the buyer proposes again
    await user.click(form.getByRole('button', { name: 'Accept the note' }))

    const notice = await form.findByText(message)
    expect(notice).toHaveAttribute('role', 'alert')
    expect(notice).toHaveFocus()
    expect(screen.getAllByText(message)).toHaveLength(1)
    await waitFor(() => expect(form.getByRole('region', { name: 'Seller note text' })).toHaveTextContent('Promissory note v2'))
    expect(form.getByRole('checkbox', consentBox)).not.toBeChecked()
    expect(form.getByLabelText('Type your full name to accept')).toHaveValue('Priya Nair')

    await user.click(form.getByRole('checkbox', consentBox))
    expect(screen.queryByText(message)).not.toBeInTheDocument()
    await user.click(form.getByRole('button', { name: 'Accept the note' }))
    await waitFor(() => expect(sent.map((s) => s.documentHash)).toEqual(['v1', 'v2']))
    expect(sent[1]).toEqual({ signedName: 'Priya Nair', electronicRecordsConsent: true, consentVersion: testConsent.version, documentHash: 'v2' })
  })

  it('does not carry a consent over to text that a refresh swapped in', async () => {
    let version = 'v1'
    const room = () => deal({ ...open, status: 'awaiting_signatures', agreements: [agreement(version)] })
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: room() })),
      http.post('*/api/v1/deals/:id/messages', () => HttpResponse.json({ deal: room() })),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const form = within(await screen.findByRole('form', { name: 'Sign Asset purchase agreement' }))
    await user.type(form.getByLabelText('Type your full name to sign'), 'Marcus Rivera')
    await user.click(await form.findByRole('checkbox', consentBox))
    expect(form.getByRole('button', { name: 'Sign agreement' })).toBeEnabled()

    version = 'v2' // any refresh of the room brings the new text
    const box = screen.getByRole('textbox', { name: /message/i })
    await user.type(box, 'Hello{Enter}')
    expect(await screen.findByText('Asset purchase v2')).toBeInTheDocument()
    expect(form.getByRole('status')).toHaveTextContent(message)
    expect(form.getByRole('checkbox', consentBox)).not.toBeChecked()
    expect(form.getByRole('button', { name: 'Sign agreement' })).toBeDisabled()
    // Nobody asked to sign, so the reader keeps their place.
    expect(box).toHaveFocus()
  })

  it('has an NDA read and agreed to again', async () => {
    const gated = listingDetail({ isSeller: false, productId: null, pendingOffer: null, dealId: null }, {
      nda: { kind: 'builtin', hidden: ['identity'], unlocked: false, status: 'none' },
    })
    let version = 'v1'
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: gated })),
      http.get('*/api/v1/listings/:id/nda', () =>
        HttpResponse.json({ agreement: { kind: 'builtin', text: `NDA ${version}`, documentName: '', sellerName: 'Priya N.', documentHash: version } })),
      http.post('*/api/v1/listings/:id/nda/sign', refused),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Review and sign the NDA' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Non-disclosure agreement' }))
    await dialog.findByText('NDA v1')
    await user.type(dialog.getByLabelText('Type your full name to sign'), 'Alex Rivera')
    await user.click(await dialog.findByRole('checkbox', consentBox))
    await user.click(dialog.getByLabelText(/I’ve read this NDA/))
    version = 'v2'
    await user.click(dialog.getByRole('button', { name: 'Sign NDA' }))

    expect(await dialog.findByText('NDA v2')).toBeInTheDocument()
    expect(dialog.getByText(message)).toHaveFocus()
    expect(dialog.getAllByText(message)).toHaveLength(1)
    expect(dialog.getByRole('checkbox', consentBox)).not.toBeChecked()
    expect(dialog.getByLabelText(/I’ve read this NDA/)).not.toBeChecked()
  })
})

describe('terms fixed by a seller note', () => {
  const loi = {
    amountCents: 6_000_050, paymentStructure: 'cash_at_close', assets: 'The codebase', ddDays: 21, exclusivityDays: 21, targetClose: '2027-01-15',
    supportDays: 30, conditions: '', governingLaw: 'Delaware', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '',
    text: 'LETTER OF INTENT', textVersion: 2, documentHash: 'letter-1',
  }

  it('keeps the exact price of the letter while the other terms change', async () => {
    let sent: { amountCents?: number; governingLaw?: string } = {}
    const room = deal({ ...open, status: 'loi', usesLoi: true, upfrontCents: 4_000_050, loi })
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: room })),
      http.post('*/api/v1/deals/:id/loi', async ({ request }) => {
        sent = (await request.json()) as typeof sent
        return HttpResponse.json({ deal: room })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const price = await screen.findByRole('textbox', { name: /^Price/ })
    expect(price).toHaveAttribute('readonly')
    expect(price).toHaveAccessibleDescription(/walk away and start again/)
    await user.type(screen.getByLabelText('Governing law'), '!')
    await user.click(screen.getByRole('button', { name: 'Save draft' }))
    await waitFor(() => expect(sent).toMatchObject({ amountCents: 6_000_050, governingLaw: 'Delaware!' }))
  })

  it('stops offering a note once Escrow.com has the transaction', async () => {
    const escrow = {
      provider: 'escrow_com', transactionId: '1', reference: 'SLB-1', status: 'pending', buyerAgreed: false, sellerAgreed: false,
      url: 'https://www.escrow-sandbox.com/transaction/1', syncedAt: null, createdAt: '2026-11-20T00:00:00Z',
    }
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ ...open, status: 'awaiting_funding', escrow }) })),
      http.post('*/api/v1/deals/:id/escrow/refresh', () => HttpResponse.json({ deal: deal({ ...open, status: 'awaiting_funding', escrow }) })),
      http.get('*/api/v1/deals/:id/structure', () => HttpResponse.json(structure(null))),
    )
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByRole('heading', { name: 'Earnout' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Offer to pay part over time' })).not.toBeInTheDocument()
  })
})
