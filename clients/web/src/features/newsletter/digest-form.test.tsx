import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { signedIn, testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const settings = {
  successFeeBps: 500, auctionDurationsDays: [7], loiThresholdCents: 5_000_000,
  loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 },
  earlyAccessHours: 48, freeSavedSearchLimit: 3, freeWatchlistLimit: 25, supportedCurrencies: ['USD'], fxRatesAsOf: '',
  waitlistMode: false, turnstileSiteKey: '0xpublic', escrowFeePayer: 'buyer',
}

const guide = (tags: string[]) =>
  http.get('*/api/v1/guides/:slug', () =>
    HttpResponse.json({ guide: { slug: 'a', title: 'A guide', description: 'Short.', date: '2026-12-01', author: 'Product Exit', tags, body: 'Text.' } }),
  )

describe('digest signup on a page', () => {
  afterEach(() => {
    delete window.turnstile
  })

  it('loads the bot check on first use, names the page, and moves focus to the result', async () => {
    let checks = 0
    window.turnstile = {
      render(_el, options) {
        checks += 1
        options.callback(`tok-${checks}`)
        return 'widget'
      },
      remove() {},
    }
    const sent: unknown[] = []
    server.use(
      guide(['escrow']),
      http.get('*/api/v1/settings', () => HttpResponse.json(settings)),
      http.post('*/api/v1/newsletter', async ({ request }) => {
        sent.push(await request.json())
        return sent.length === 1
          ? HttpResponse.json({ error: { code: 'RATE_LIMITED', message: 'Try again soon.' } }, { status: 400 })
          : HttpResponse.json({ status: 'accepted' }, { status: 202 })
      }),
    )
    renderApp('/guides/a')
    const user = userEvent.setup()
    const form = await screen.findByRole('form', { name: 'Weekly digest' })
    expect(checks).toBe(0)
    await user.type(within(form).getByLabelText('Email address'), 'reader@example.com')
    await waitFor(() => expect(within(form).getByRole('button', { name: 'Subscribe' })).toBeEnabled())
    await user.click(within(form).getByRole('button', { name: 'Subscribe' }))
    expect(await within(form).findByRole('alert')).toHaveTextContent('Try again soon.')
    // The token is single-use, so the retry carries a new one.
    await waitFor(() => expect(within(form).getByRole('button', { name: 'Subscribe' })).toBeEnabled())
    await user.click(within(form).getByRole('button', { name: 'Subscribe' }))
    const done = await screen.findByText(/Check your inbox/)
    await waitFor(() => expect(done).toHaveFocus())
    expect(sent).toEqual([
      { email: 'reader@example.com', source: 'guide', turnstileToken: 'tok-1' },
      { email: 'reader@example.com', source: 'guide', turnstileToken: 'tok-2' },
    ])
  })

  it('is left out of help articles', async () => {
    server.use(guide(['help']))
    renderApp('/guides/a')
    expect(await screen.findByRole('heading', { level: 1, name: 'A guide' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('link', { name: 'Sign in' })).toBeInTheDocument())
    expect(screen.queryByRole('form', { name: 'Weekly digest' })).not.toBeInTheDocument()
  })

  it('is left out for someone signed in, who has the setting', async () => {
    server.use(signedIn, guide(['escrow']))
    renderApp('/guides/a')
    expect(await screen.findByRole('heading', { level: 1, name: 'A guide' })).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument())
    expect(screen.queryByRole('form', { name: 'Weekly digest' })).not.toBeInTheDocument()
  })

  it('stays on the homepage for someone signed in', async () => {
    server.use(signedIn)
    renderApp('/')
    // Already there on the first render, so nothing below it moves.
    expect(screen.getByRole('form', { name: 'Weekly digest' })).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument())
    expect(screen.getByRole('form', { name: 'Weekly digest' })).toBeInTheDocument()
  })

  it.each([['/'], ['/listings'], ['/sold'], ['/guides']])('is on %s', async (path) => {
    server.use(http.get('*/api/v1/guides', () => HttpResponse.json({ guides: [] })))
    renderApp(path)
    expect(await screen.findByRole('form', { name: 'Weekly digest' })).toBeInTheDocument()
  })
})

describe('admin digest page', () => {
  it('shows reach and signups by page, and an unknown source as stored', async () => {
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/weekly-emails', () => HttpResponse.json({ emails: [], sends: [] })),
      http.get('*/api/v1/admin/newsletter', () =>
        HttpResponse.json({
          nextIssueRecipients: 42,
          lastIssue: { week: '2026-12-28', recipients: 40 },
          sources: [
            { source: 'listing', active: 9, waiting: 2, unsubscribed: 1 },
            { source: 'partner_x', active: 1, waiting: 0, unsubscribed: 0 },
          ],
        }),
      ),
    )
    renderApp('/admin/newsletter')
    expect(await screen.findByText('Got the issue of Dec 28, 2026')).toBeInTheDocument()
    expect(screen.getByText('42')).toBeInTheDocument()
    expect(within(screen.getByRole('row', { name: /Listing pages/ })).getByText('9')).toBeInTheDocument()
    expect(screen.getByRole('rowheader', { name: 'partner_x' })).toBeInTheDocument()
  })
})
