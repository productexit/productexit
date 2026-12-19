import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { testSession } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const settings = {
  successFeeBps: 500,
  auctionDurationsDays: [7],
  loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 },
  earlyAccessHours: 48,
  freeSavedSearchLimit: 3,
  freeWatchlistLimit: 25,
  supportedCurrencies: ['USD'],
  fxRatesAsOf: '2026-11-24',
  waitlistMode: false,
  turnstileSiteKey: '0xpublic',
  escrowFeePayer: 'buyer' as const,
}

describe('Turnstile', () => {
  afterEach(() => {
    delete window.turnstile
  })

  it('sends the widget token with signup', async () => {
    let rendered: { action: string; sitekey: string } | undefined
    window.turnstile = {
      render(_el, options) {
        rendered = { action: options.action, sitekey: options.sitekey }
        options.callback('tok-signup')
        return 'widget'
      },
      remove() {},
    }
    let body: unknown
    server.use(
      http.get('*/api/v1/settings', () => HttpResponse.json(settings)),
      http.post('*/api/v1/auth/signup', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json(testSession, { status: 201 })
      }),
    )
    renderApp('/signup')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Display name'), 'Ada')
    await user.type(screen.getByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-horse-battery')
    await user.selectOptions(screen.getByLabelText('Country of residence'), 'US')
    await user.click(screen.getByRole('checkbox', { name: /18 years old/ }))
    await user.click(screen.getByRole('checkbox', { name: /I agree to the/ }))
    await screen.findByTestId('turnstile')
    await waitFor(() => expect(screen.getByRole('button', { name: 'Create account' })).toBeEnabled())
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    await waitFor(() => expect(body).toMatchObject({ turnstileToken: 'tok-signup', email: 'ada@example.com' }))
    expect(rendered).toEqual({ action: 'signup', sitekey: '0xpublic' })
  })

  it('renders without calling turnstile.ready, which throws for async scripts', async () => {
    let rendered = false
    window.turnstile = {
      ready() {
        throw new Error('[Cloudflare Turnstile] Remove async/defer from the Turnstile api.js script tag before using turnstile.ready()..')
      },
      render(_el, options) {
        rendered = true
        options.callback('tok-login')
        return 'widget'
      },
      remove() {},
    }
    server.use(http.get('*/api/v1/settings', () => HttpResponse.json(settings)))
    renderApp('/login')
    await screen.findByTestId('turnstile')
    await waitFor(() => expect(rendered).toBe(true))
    expect(screen.queryByText(/bot check could not load/)).not.toBeInTheDocument()
  })

  it('stays off when the site key is empty', async () => {
    renderApp('/login')
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(screen.queryByTestId('turnstile')).not.toBeInTheDocument()
  })
})
