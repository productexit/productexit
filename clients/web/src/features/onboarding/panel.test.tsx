import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn, testSession } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const settings = {
  successFeeBps: 150,
  auctionDurationsDays: [3, 7],
  loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 },
  earlyAccessHours: 48,
  freeSavedSearchLimit: 3,
  freeWatchlistLimit: 25,
  supportedCurrencies: ['USD'],
  fxRatesAsOf: '',
  waitlistMode: false,
  turnstileSiteKey: '',
  escrowFeePayer: 'seller',
  publishRequiresKyc: true,
  listingReviewMode: 'all',
}

describe('seller onboarding panel', () => {
  it('reflects KYC, review mode, an unconfirmed email and the server fee', async () => {
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testSession.user, emailVerified: false } })),
      http.get('*/api/v1/settings', () => HttpResponse.json(settings)),
      http.get('*/api/v1/studio/products', () => HttpResponse.json({ products: [] })),
    )
    renderApp('/studio')
    const panel = await screen.findByTestId('onboarding')
    expect(within(panel).getByRole('heading', { name: 'Selling on Product Exit' })).toBeInTheDocument()
    expect(within(panel).getByText('0 of 5 steps done')).toBeInTheDocument()
    expect(within(panel).getByRole('button', { name: 'Resend the link' })).toBeInTheDocument()
    expect(within(panel).getByText(/needs a verified identity before a listing can go live/)).toBeInTheDocument()
    expect(within(panel).getByRole('link', { name: 'Verify identity' })).toHaveAttribute('href', '/profile#profile-identity')
    expect(within(panel).getByText(/Every listing is checked by Product Exit staff/)).toBeInTheDocument()
    expect(within(panel).getByText(/1.5% success fee/)).toBeInTheDocument()
    expect(within(panel).getByText(/Escrow.com charges its own fee, and you pay it/)).toBeInTheDocument()
  })

  it('hides itself once every step is done', async () => {
    server.use(signedIn)
    renderApp('/studio')
    // The default fixtures hold a published listing and a confirmed email.
    expect(await screen.findByRole('heading', { level: 1, name: 'Listings' })).toBeInTheDocument()
    await screen.findByText('Formwell')
    expect(screen.queryByTestId('onboarding')).not.toBeInTheDocument()
  })
})
