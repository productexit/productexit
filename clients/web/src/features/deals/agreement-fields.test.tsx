import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { deal, dealId, productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const buyerBlank = { text: '[BUYER LEGAL NAME AND ADDRESS]', class: 'party', fieldKey: 'buyer_legal_name_address' }
const counselBlank = { text: '[LIMITS ON LIABILITY AND ANY INDEMNITY: to be agreed by the parties]', class: 'counsel' }

function field(overrides: Record<string, unknown> = {}) {
  return {
    key: 'buyer_legal_name_address', label: "Buyer's legal name and address", filler: 'buyer', multiline: true, value: '',
    enteredByRole: null, enteredByName: null, updatedAt: null, agreements: ['asset_purchase'], locked: false,
    ...overrides,
  }
}

function signingDeal(overrides: Record<string, unknown> = {}) {
  return deal({
    status: 'awaiting_signatures', agreementsSignedAt: null, fundedAt: null, escrowHeldCents: 0,
    agreements: [{
      kind: 'asset_purchase', body: 'ASSET PURCHASE AGREEMENT [BUYER LEGAL NAME AND ADDRESS]', buyerSignedAt: null, sellerSignedAt: null,
      buyerSignedName: '', sellerSignedName: '', documentHash: 'hash-1', blanks: [buyerBlank, counselBlank],
    }],
    agreementFields: [field()],
    ...overrides,
  })
}

describe('Agreement details', () => {
  it('lets the buyer fill in their legal name and shows who entered it', async () => {
    const sent: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: signingDeal() })),
      http.put('*/api/v1/deals/:id/agreement-fields/:key', async ({ request, params }) => {
        sent.push({ key: params.key, body: await request.json() })
        return HttpResponse.json({
          deal: signingDeal({
            agreementFields: [field({
              value: 'Marcus Rivera\n1 Main St', enteredByRole: 'buyer', enteredByName: 'Marcus R.', updatedAt: '2026-11-20T00:00:00Z',
            })],
          }),
        })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Details for the agreements' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Fill in' }))
    await user.type(screen.getByRole('textbox', { name: "Buyer's legal name and address" }), 'Marcus Rivera{Enter}1 Main St')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(sent).toEqual([{ key: 'buyer_legal_name_address', body: { value: 'Marcus Rivera\n1 Main St' } }]))
    expect(await screen.findByText(/Entered by you/)).toBeInTheDocument()
  })

  it("explains blanks that block signing instead of offering a signature", async () => {
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: signingDeal({ blanksBlockSigning: true }) })))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText(/still has blanks in square brackets, so it can't be signed yet/)).toBeInTheDocument()
    expect(screen.getByText(/1 blank is for you and the other side to fill in/)).toBeInTheDocument()
    expect(screen.getByText(/1 point needs wording from a lawyer/)).toBeInTheDocument()
    expect(screen.queryByRole('form', { name: 'Sign Asset purchase agreement' })).not.toBeInTheDocument()
  })

  it("doesn't let the seller fill the buyer's details or anyone change a locked one", async () => {
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({
      deal: signingDeal({
        viewerRole: 'seller',
        agreementFields: [field(), field({
          key: 'governing_law', label: 'Governing law', filler: 'either', multiline: false, value: 'Delaware',
          enteredByRole: 'buyer', enteredByName: 'Marcus R.', locked: true,
        })],
      }),
    })))
    renderApp(`/deals/${dealId}`)
    const panel = within((await screen.findByRole('heading', { name: 'Details for the agreements' })).parentElement!)
    expect(panel.getByText(/The buyer fills this in/)).toBeInTheDocument()
    expect(panel.getByText(/Entered by Marcus R\..*locked by a signature/)).toBeInTheDocument()
    expect(panel.queryByRole('button', { name: /Fill in|Change/ })).not.toBeInTheDocument()
  })
})

describe('Custom NDA blank check', () => {
  it('lists the blanks found and confirms them', async () => {
    const nda = {
      mode: 'custom', hidden: ['identity'], documentName: 'our-nda.pdf', pendingCount: 0,
      documentCheck: 'blanks', documentBlanks: ['[RECIPIENT NAME]', 'Governing law: ____'], documentBlanksConfirmed: false,
    }
    let confirmed = false
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: studioProduct({ nda }) })),
      http.post('*/api/v1/studio/products/:id/nda/document/confirm-blanks', () => {
        confirmed = true
        return HttpResponse.json({ product: studioProduct({ nda: { ...nda, documentBlanksConfirmed: true } }) })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit nda' }))
    expect(screen.getByText('[RECIPIENT NAME]')).toBeInTheDocument()
    expect(screen.getByText('Governing law: ____')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Buyers sign it as it is' }))
    await waitFor(() => expect(confirmed).toBe(true))
    expect(await screen.findByText('You confirmed buyers should sign it as it is.')).toBeInTheDocument()
  })
})
