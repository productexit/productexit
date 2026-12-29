import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { listedProduct, listingId } from '../test/mocks/fixtures'
import { signedIn } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

describe('weekly digest signup', () => {
  it('asks the visitor to confirm by email', async () => {
    let sent: unknown
    server.use(
      http.post('*/api/v1/newsletter', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ status: 'accepted' }, { status: 202 })
      }),
    )
    renderApp('/newsletter?source=footer')
    await userEvent.type(await screen.findByLabelText('Email address'), 'reader@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Subscribe' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Check your inbox')
    expect(sent).toEqual({ email: 'reader@example.com', source: 'footer' })
  })

  it('confirms the emailed link, and explains a bad one', async () => {
    server.use(
      http.post('*/api/v1/newsletter/confirm', () =>
        HttpResponse.json({ error: { code: 'NEWSLETTER_TOKEN_INVALID', message: 'Expired.' } }, { status: 400 }),
      ),
    )
    renderApp('/newsletter/confirm?token=old')
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or has expired')
    expect(screen.getByRole('link', { name: 'Sign up again' })).toHaveAttribute('href', '/newsletter')
  })
})

describe('matched buyers', () => {
  const summary = {
    listingId,
    matched: 7,
    invitable: 4,
    invited: 0,
    remaining: 20,
    declined: 0,
    declineReasons: [],
    earlyAccess: false,
  }

  it('lets the seller invite them and shows why some said no', async () => {
    let count: unknown
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listedProduct() })),
      http.get('*/api/v1/studio/products/:id/matches', () => HttpResponse.json(summary)),
      http.post('*/api/v1/studio/products/:id/invitations', async ({ request }) => {
        count = await request.json()
        return HttpResponse.json({
          ...summary,
          invitable: 0,
          invited: 4,
          remaining: 16,
          declined: 1,
          declineReasons: [{ reason: 'price', count: 1 }],
        })
      }),
    )
    renderApp(`/studio/listings/${listedProduct().id}`)
    expect(await screen.findByText('7 buyers match your listing')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Invite 4 buyers' }))
    expect(await screen.findByText('The price doesn’t work')).toBeInTheDocument()
    expect(count).toEqual({ count: 4 })
  })
})

describe('waitlist mode', () => {
  it('replaces the marketplace with the waitlist panel and accepts a signup', async () => {
    let sent: unknown
    server.use(
      http.get('*/api/v1/settings', () =>
        HttpResponse.json({
          successFeeBps: 500, auctionDurationsDays: [3], loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 }, earlyAccessHours: 48,
          freeSavedSearchLimit: 3, freeWatchlistLimit: 25, supportedCurrencies: ['USD'], fxRatesAsOf: '', waitlistMode: true, turnstileSiteKey: '', escrowFeePayer: 'buyer',
        }),
      ),
      http.post('*/api/v1/waitlist', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json({ status: 'accepted' }, { status: 202 })
      }),
    )
    renderApp('/')
    // The homepage, with its own email field, shows until the settings arrive.
    await screen.findByLabelText('I want to')
    await userEvent.type(screen.getByLabelText('Email address'), 'early@example.com')
    await userEvent.selectOptions(screen.getByLabelText('I want to'), 'seller')
    await userEvent.click(screen.getByRole('button', { name: 'Join the waitlist' }))
    expect(await screen.findByRole('status')).toHaveTextContent('you are on the list')
    expect(sent).toEqual({ email: 'early@example.com', role: 'seller', source: 'waitlist_panel' })
  })
})
