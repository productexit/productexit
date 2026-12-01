import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { listingDetail, listingId, noTrack, productId, studioProduct } from '../../test/mocks/fixtures'
import { signedIn, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const emptyProfile = {
  saved: false,
  buyerType: '',
  companyName: '',
  about: '',
  budgetMinCents: null,
  budgetMaxCents: null,
  currency: 'USD',
  categories: [],
  businessModels: [],
  minMrrCents: null,
  maxMrrCents: null,
  acquisitionsCount: null,
  linkedinUrl: '',
  websiteUrl: '',
  updatedAt: null,
  completeness: 20,
  offerCount: 0,
  openToInvitations: true,
  proof: { status: 'none', tier: '', rejectionReason: '', expiresAt: null, pending: false },
}

describe('buyer requirements', () => {
  it('tells buyers what a listing requires before they offer', async () => {
    server.use(
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({
          listing: listingDetail(null, {
            buyerRequirements: { requireIdentity: true, requireProofOfFunds: true, proofTier: '50k_250k' },
          }),
        }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByRole('link', { name: 'Verified identity' })).toHaveAttribute('href', '/profile#profile-identity')
    expect(screen.getByRole('link', { name: /Proof of funds \(\$50k–\$250k or above\)/ })).toHaveAttribute(
      'href',
      '/account/buyer-profile#proof-of-funds',
    )
  })

  it('links each missing requirement when an offer is refused', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/listings/:id/offers', () =>
        HttpResponse.json(
          {
            error: {
              code: 'BUYER_REQUIREMENTS_NOT_MET',
              message: 'Verify your identity and proof of funds first.',
              missing: ['identity', 'proof_of_funds'],
            },
          },
          { status: 403 },
        ),
      ),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    await user.click(screen.getByRole('checkbox', { name: /figures are provided by the seller/ }))
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Verify your identity and proof of funds first.')
    expect(within(alert).getByRole('link', { name: 'Verify your identity' })).toHaveAttribute('href', '/profile#profile-identity')
    expect(within(alert).getByRole('link', { name: 'Add proof of funds' })).toHaveAttribute('href', '/account/buyer-profile#proof-of-funds')
  })

  it('links to identity verification when a large offer needs it', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/listings/:id/offers', () =>
        HttpResponse.json(
          { error: { code: 'IDENTITY_REQUIRED', message: 'Verify your identity to bid or make an offer of $10,000 or more.' } },
          { status: 403 },
        ),
      ),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    await user.click(screen.getByRole('checkbox', { name: /figures are provided by the seller/ }))
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Verify your identity to bid or make an offer')
    expect(within(alert).getByRole('link', { name: 'Verify your identity' })).toHaveAttribute('href', '/profile#profile-identity')
  })

  it('nudges a buyer to finish their profile before the first offer', async () => {
    server.use(signedIn, http.get('*/api/v1/me/buyer-profile', () => HttpResponse.json({ profile: emptyProfile })))
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    expect(await screen.findByText(/20% complete/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Finish it' })).toHaveAttribute('href', '/account/buyer-profile')
  })
})

describe('buyer profile', () => {
  it('saves the profile and shows it on the public page', async () => {
    const saved = {
      ...emptyProfile,
      saved: true,
      buyerType: 'fund',
      companyName: 'Northwind',
      about: 'We buy developer tools.',
      budgetMinCents: 5_000_000,
      budgetMaxCents: 25_000_000,
      categories: ['developer_tools'],
      businessModels: ['subscription'],
      completeness: 70,
      updatedAt: '2026-11-24T00:00:00Z',
    }
    const puts: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/buyer-profile', () => HttpResponse.json({ profile: emptyProfile })),
      http.put('*/api/v1/me/buyer-profile', async ({ request }) => {
        puts.push(await request.json())
        return HttpResponse.json({ profile: saved })
      }),
      http.get('*/api/v1/profiles/:id', () =>
        HttpResponse.json({
          profile: {
            id: testUser.id,
            displayName: 'Test Seller',
            firstName: '',
            lastName: '',
            headline: '',
            about: '',
            expertise: [],
            avatarUrl: '',
            backgroundClear: false,
            identityVerified: false,
            memberSince: '2026-01-01T00:00:00Z',
            track: noTrack,
            reviews: [],
            buyer: {
              buyerType: 'fund',
              companyName: 'Northwind',
              about: 'We buy developer tools.',
              budgetMinCents: 5_000_000,
              budgetMaxCents: 25_000_000,
              currency: 'USD',
              categories: ['developer_tools'],
              businessModels: ['subscription'],
              minMrrCents: null,
              maxMrrCents: null,
              acquisitionsCount: null,
              linkedinUrl: 'https://www.linkedin.com/company/northwind',
              websiteUrl: '',
              proofOfFunds: true,
              proofTier: '50k_250k',
            },
          },
        }),
      ),
    )
    renderApp('/account/buyer-profile')
    const user = userEvent.setup()
    await user.selectOptions(await screen.findByLabelText('Buyer type'), 'fund')
    await user.type(screen.getByLabelText('Company, fund, or search fund'), 'Northwind')
    await user.type(screen.getByLabelText('About you as a buyer'), 'We buy developer tools.')
    await user.type(screen.getByLabelText('Minimum budget (USD)'), '50000')
    await user.type(screen.getByLabelText('Maximum budget (USD)'), '250000')
    await user.click(screen.getByRole('checkbox', { name: 'Developer tools' }))
    await user.click(screen.getByRole('checkbox', { name: 'Subscription' }))
    await user.click(screen.getByRole('button', { name: 'Save buyer profile' }))
    await waitFor(() => expect(puts[0]).toMatchObject({
      buyerType: 'fund',
      companyName: 'Northwind',
      about: 'We buy developer tools.',
      budgetMinCents: 5_000_000,
      budgetMaxCents: 25_000_000,
      currency: 'USD',
      categories: ['developer_tools'],
      businessModels: ['subscription'],
    }))

    cleanup()
    renderApp(`/u/${testUser.id}`)
    expect(await screen.findByRole('heading', { name: 'Buyer' })).toBeInTheDocument()
    expect(screen.getByText(/Northwind/)).toBeInTheDocument()
    expect(screen.getByText('We buy developer tools.')).toBeInTheDocument()
    expect(screen.getByText('Proof of funds $50k–$250k')).toBeInTheDocument()
  })
})

describe('seller buyer requirements', () => {
  it('saves the identity requirement on a draft', async () => {
    const puts: unknown[] = []
    server.use(
      signedIn,
      http.put('*/api/v1/studio/products/:id/listing', async ({ request }) => {
        puts.push(await request.json())
        return HttpResponse.json({ product: studioProduct() })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('checkbox', { name: 'Verified identity' }))
    await waitFor(() => expect(puts[0]).toEqual({ requireVerifiedIdentity: true }))
  })
})
