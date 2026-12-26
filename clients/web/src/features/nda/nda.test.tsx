import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { buyerSummary, listingDetail, listingId, productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const buyerViewer = { isSeller: false, productId: null, pendingOffer: null, dealId: null }

/** The listing as a visitor sees it before their NDA is approved: the server already removed the hidden parts. */
function gatedListing(status: 'none' | 'pending' | 'declined', viewer: unknown = buyerViewer) {
  return listingDetail(viewer, {
    name: 'Confidential listing',
    description: '',
    saleReason: '',
    nda: { kind: 'builtin', hidden: ['identity', 'description'], unlocked: false, status },
  })
}

const signature = {
  id: '80000000-0000-4000-8000-000000000001',
  productId,
  productName: 'ShipLog',
  listingId,
  kind: 'builtin' as const,
  documentName: '',
  agreementText: 'NON-DISCLOSURE AGREEMENT\n\n  Name: Alex Rivera',
  signedName: 'Alex Rivera',
  status: 'pending' as const,
  signedAt: '2026-11-23T10:00:00Z',
  decidedAt: null,
  signer: {
    id: '00000000-0000-4000-8000-0000000000b1',
    displayName: 'Alex R.',
    headline: 'Indie acquirer',
    about: 'I buy and run small SaaS.',
    expertise: ['Growth'],
    avatarUrl: '',
    memberSince: '2025-01-01T00:00:00Z',
    identityVerified: true,
    backgroundClear: false,
    productsBought: 2,
  },
  buyer: buyerSummary('Alex R.', {
    id: '00000000-0000-4000-8000-0000000000b1',
    identityVerified: true,
    backgroundClear: false,
  }),
}

describe('NDA-gated listing', () => {
  it('tells anonymous visitors what is hidden and sends them to log in to sign', async () => {
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: gatedListing('none', null) })))
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByRole('heading', { level: 1, name: 'Confidential listing' })).toBeInTheDocument()
    const hidden = screen.getByRole('list', { name: 'Hidden until the NDA is approved' })
    expect(within(hidden).getByText('Product name, logo and links')).toBeInTheDocument()
    expect(within(hidden).getByText('Description and reason for selling')).toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole('button', { name: 'Sign in to sign the NDA' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('lets a buyer read and sign the NDA', async () => {
    let signedName = ''
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: gatedListing('none') })),
      http.get('*/api/v1/listings/:id/nda', () =>
        HttpResponse.json({ agreement: { kind: 'builtin', text: 'NON-DISCLOSURE AGREEMENT terms', documentName: '', sellerName: 'Priya N.', documentHash: 'nda-1' } }),
      ),
      http.post('*/api/v1/listings/:id/nda/sign', async ({ request }) => {
        signedName = ((await request.json()) as { signedName: string }).signedName
        return HttpResponse.json({ listing: gatedListing('pending') }, { status: 201 })
      }),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Review and sign the NDA' }))
    const dialog = await screen.findByRole('dialog', { name: 'Non-disclosure agreement' })
    expect(await within(dialog).findByText('NON-DISCLOSURE AGREEMENT terms')).toBeInTheDocument()

    const sign = within(dialog).getByRole('button', { name: 'Sign NDA' })
    await user.type(within(dialog).getByLabelText('Type your full name to sign'), 'Alex Rivera')
    expect(sign).toBeDisabled()
    await user.click(within(dialog).getByLabelText(/I’ve read this NDA/))
    expect(sign).toBeDisabled()
    await user.click(await within(dialog).findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(sign)

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(signedName).toBe('Alex Rivera')
    expect(await screen.findByText(/Priya N\. is reviewing your request/)).toBeInTheDocument()
  })

  it('names no seller and links to no profile while the NDA hides them', async () => {
    const base = gatedListing('pending')
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({
          listing: {
            ...base,
            nda: { kind: 'builtin', hidden: ['seller'], unlocked: false, status: 'pending' },
            seller: {
              ...base.seller, id: listingId, displayName: 'Confidential seller', nameHidden: true, headline: '', avatarUrl: '',
              ratingAverage: null, ratingCount: 0,
            },
          },
        }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByText('Confidential seller')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Confidential seller/ })).not.toBeInTheDocument()
    expect(screen.queryByText(/No reviews/)).not.toBeInTheDocument()
    expect(screen.getByText('Seller’s name and profile')).toBeInTheDocument()
    expect(screen.getByText(/The seller is reviewing your request/)).toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole('button', { name: /Message the seller/ }))
    expect(await screen.findByText(/Your message goes to the seller\./)).toBeInTheDocument()
  })

  it('tells an approved buyer the details are confidential', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({
          listing: listingDetail(buyerViewer, { nda: { kind: 'builtin', hidden: ['identity'], unlocked: true, status: 'approved' } }),
        }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByRole('heading', { level: 1, name: 'ShipLog' })).toBeInTheDocument()
    expect(screen.getByText(/covered by the NDA you signed/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Review and sign the NDA' })).not.toBeInTheDocument()
  })
})

describe('Studio NDAs', () => {
  it('turns on the built-in NDA and chooses what it hides', async () => {
    let body: unknown = null
    server.use(
      signedIn,
      http.put('*/api/v1/studio/products/:id/nda', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ product: studioProduct({ nda: { mode: 'builtin', hidden: ['identity', 'financials', 'tech'], documentName: '', pendingCount: 0, documentCheck: '', documentBlanks: [], documentBlanksConfirmed: false } }) })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit nda' }))
    await user.click(screen.getByLabelText(/Require an NDA/))
    await user.click(screen.getByRole('checkbox', { name: /Tech stack and infrastructure/ }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(body).toEqual({ mode: 'builtin', hidden: ['identity', 'financials', 'tech'] }))
  })

  it('leaves the seller’s name showing unless they choose to hide it', async () => {
    let body: unknown = null
    server.use(
      signedIn,
      http.put('*/api/v1/studio/products/:id/nda', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json({ product: studioProduct({ nda: { mode: 'builtin', hidden: ['identity', 'seller', 'financials'], documentName: '', pendingCount: 0, documentCheck: '', documentBlanks: [], documentBlanksConfirmed: false } }) })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit nda' }))
    await user.click(screen.getByLabelText(/Require an NDA/))
    const hideName = screen.getByRole('checkbox', { name: /Seller’s name and profile/ })
    expect(hideName).not.toBeChecked()
    await user.click(hideName)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(body).toEqual({ mode: 'builtin', hidden: ['identity', 'seller', 'financials'] }))
  })

  it('needs a PDF before saving a custom NDA', async () => {
    server.use(signedIn)
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit nda' }))
    await user.click(screen.getByLabelText(/Require an NDA/))
    await user.click(screen.getByRole('radio', { name: /Your own NDA/ }))
    expect(screen.getByText('Upload your NDA before saving.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
  })

  it('reviews a signer and approves them', async () => {
    let approved = ''
    let current: typeof signature | (Omit<typeof signature, 'status'> & { status: 'approved' }) = signature
    server.use(
      signedIn,
      http.get('*/api/v1/studio/ndas', () => HttpResponse.json({ ndas: [current] })),
      http.post('*/api/v1/studio/ndas/:id/approve', ({ params }) => {
        approved = String(params.id)
        current = { ...signature, status: 'approved' }
        return HttpResponse.json({ nda: current })
      }),
    )
    renderApp('/studio/ndas')
    const user = userEvent.setup()
    expect(await screen.findByRole('link', { name: /Alex R\./ })).toHaveAttribute('href', `/u/${signature.signer.id}`)
    expect(screen.getByText('I buy and run small SaaS.')).toBeInTheDocument()
    expect(screen.getByText('✓ Identity verified')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /NDAs/ })).toHaveTextContent('1')

    await user.click(screen.getByRole('button', { name: 'View NDA' }))
    const dialog = await screen.findByRole('dialog', { name: 'NDA signed by Alex Rivera' })
    expect(within(dialog).getByText(/Name: Alex Rivera/)).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: 'Close' }))

    await user.click(screen.getByRole('button', { name: 'Approve and share details' }))
    await waitFor(() => expect(approved).toBe(signature.id))
    await user.click(await screen.findByRole('button', { name: /All/ }))
    expect(await screen.findByRole('button', { name: 'Revoke access' })).toBeInTheDocument()
  })
})
