import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { auctionListing, deal, dealId, endedAuctionProduct, listedProduct, listingDetail, listingId, pendingEscrow, productId, readiness, studioProduct, thread } from '../test/mocks/fixtures'
import { signedIn, testConsent } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

/** Capture the JSON body of the next request to path. */
function captureBody(method: 'post' | 'put', path: string, respond: () => Response) {
  const bodies: unknown[] = []
  server.use(
    http[method](path, async ({ request }) => {
      bodies.push(await request.json().catch(() => null))
      return respond()
    }),
  )
  return bodies
}

describe('listing page', () => {
  it('shows verified metrics, the MRR chart and the tech stack to anonymous visitors', async () => {
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByRole('heading', { level: 1, name: 'ShipLog' })).toBeInTheDocument()
    expect(screen.getByText('$64,000')).toBeInTheDocument()
    expect(screen.getByText('≈ 2.5× annualized revenue')).toBeInTheDocument()
    expect(screen.getByText('3.1%')).toBeInTheDocument() // churn
    expect(screen.getByText('104%')).toBeInTheDocument() // NRR
    expect(screen.getByText('$59')).toBeInTheDocument() // monthly costs
    expect(screen.getAllByText(/Verified by Stripe/).length).toBeGreaterThan(0)
    expect(screen.getByRole('heading', { name: 'Metrics' })).toBeInTheDocument() // derived SaaS metrics
    // The chart has an accessible table.
    const table = screen.getByRole('table', { name: 'Monthly recurring revenue by month' })
    expect(within(table).getAllByRole('row')).toHaveLength(13)
    expect(screen.getByText('Seller identity verified')).toBeInTheDocument()
    expect(screen.getByText('% of volume')).toBeInTheDocument()
    expect(screen.getByText(/1,940 commits · 71% test coverage · code scan passed/)).toBeInTheDocument()
  })

  it('sends anonymous buyers to log in before making an offer', async () => {
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('lets a signed-in buyer make an offer in cents', async () => {
    server.use(signedIn)
    const bodies = captureBody('post', '*/api/v1/listings/:id/offers', () =>
      HttpResponse.json({ offer: { id: '40000000-0000-4000-8000-000000000009', amountCents: 5_500_000, createdAt: '2026-11-23T00:00:00Z' } }, { status: 201 }),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    const amount = screen.getByLabelText('Your offer')
    await user.clear(amount)
    await user.type(amount, '55,000')
    await user.type(screen.getByLabelText('Note to the seller (optional)'), 'Can close this month.')
    // The form can't be sent until the buyer acknowledges the seller-provided figures.
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    expect(bodies).toHaveLength(0)
    await user.click(screen.getByRole('checkbox', { name: /figures are provided by the seller/ }))
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    await waitFor(() => expect(bodies[0]).toEqual({ amountCents: 5_500_000, message: 'Can close this month.', currency: 'USD' }))
  })

  it('keeps the cents of an offer and refuses an amount it cannot read', async () => {
    server.use(signedIn)
    const bodies = captureBody('post', '*/api/v1/listings/:id/offers', () =>
      HttpResponse.json({ offer: { id: '40000000-0000-4000-8000-000000000009', amountCents: 250_050, createdAt: '2026-11-23T00:00:00Z' } }, { status: 201 }),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    await user.click(screen.getByRole('checkbox', { name: /figures are provided by the seller/ }))
    const amount = screen.getByLabelText('Your offer')
    await user.clear(amount)
    await user.type(amount, '2500,50')
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter an amount like 2,500 or 2,500.50.')
    expect(bodies).toHaveLength(0)
    await user.clear(amount)
    await user.type(amount, '2500.50')
    await user.click(screen.getByRole('button', { name: 'Send offer' }))
    await waitFor(() => expect(bodies[0]).toMatchObject({ amountCents: 250_050 }))
  })

  it('returns to a private share link with its key after signing in', async () => {
    const shares: (string | null)[] = []
    server.use(
      http.get('*/api/v1/listings/:id', ({ request }) => {
        shares.push(new URL(request.url).searchParams.get('share'))
        return HttpResponse.json({ listing: listingDetail() })
      }),
    )
    renderApp(`/listings/${listingId}?share=secret-key`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Make an offer' }))
    await user.type(await screen.findByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-password')
    shares.length = 0
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('button', { name: 'Make an offer' })).toBeInTheDocument()
    await waitFor(() => expect(shares.length).toBeGreaterThan(0))
    expect(new Set(shares)).toEqual(new Set(['secret-key']))
  })

  it('shows the viewer their pending offer', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () =>
        HttpResponse.json({
          listing: listingDetail({ isSeller: false, productId: null, dealId: null, pendingOffer: { id: '40000000-0000-4000-8000-000000000009', amountCents: 5_500_000, createdAt: '2026-11-23T00:00:00Z', proposedBy: 'buyer', awaiting: 'seller', message: '', expiresAt: '2099-01-01T00:00:00Z', inspectionDays: null, supportDays: null, termsNote: '', round: 1 } }),
        }),
      ),
    )
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByText(/is with the seller/)).toHaveTextContent('Your offer of $55,000 is with the seller.')
    expect(screen.getByRole('button', { name: 'Withdraw offer' })).toBeInTheDocument()
  })

  it('shows a not-found page', async () => {
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Listing not found.' } }, { status: 404 })))
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByRole('heading', { name: 'Listing not found' })).toBeInTheDocument()
  })
})

describe('studio', () => {
  it('lists products in a table and opens one on its own page', async () => {
    server.use(signedIn)
    renderApp('/studio')
    const user = userEvent.setup()
    const table = await screen.findByRole('table', { name: 'Your listings' })
    expect(within(table).getByText('2 offers')).toBeInTheDocument()
    expect(within(table).getByText('$310 MRR · 38 customers')).toBeInTheDocument()
    expect(within(table).queryByRole('heading', { name: 'Ready to list Snapcron?' })).not.toBeInTheDocument()

    await user.click(within(table).getByRole('link', { name: 'Snapcron' }))
    expect(await screen.findByRole('heading', { name: 'Ready to list Snapcron?' })).toBeInTheDocument()
    expect(screen.getByText('3 / 6 done')).toBeInTheDocument()
    expect(screen.getByText('3 items left')).toBeInTheDocument()
    expect(screen.queryByText('Connect source repository')).not.toBeInTheDocument()
    expect(screen.queryByText('Run code scan')).not.toBeInTheDocument()
    expect(screen.queryByText('Add README and runbook')).not.toBeInTheDocument()
    expect(screen.queryByText('Show traction')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Start' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'List for sale' })).toBeDisabled()
    expect(screen.getByText('$9,000')).toBeInTheDocument()
    const nav = screen.getByRole('navigation', { name: 'Studio' })
    expect(within(nav).getByRole('link', { name: 'Listings' })).toHaveAttribute('aria-current', 'page')
  })

  it('hides traction on a pre-revenue checklist and shows the row actions as buttons', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({
        product: studioProduct({
          stage: 'pre_revenue',
          column: 'pre_revenue',
          readiness: readiness([]),
        }),
      })),
    )
    renderApp(`/studio/listings/${productId}`)
    expect(await screen.findByRole('heading', { name: 'Ready to list Snapcron?' })).toBeInTheDocument()
    expect(screen.queryByText('Show traction')).not.toBeInTheDocument()
    expect(screen.queryByText('Connect source repository')).not.toBeInTheDocument()
    expect(screen.queryByText('Run code scan')).not.toBeInTheDocument()
    expect(screen.queryByText('Add README and runbook')).not.toBeInTheDocument()
    expect(screen.getByText('Verify domain ownership')).toBeInTheDocument()
    const verify = screen.getByRole('button', { name: 'Verify' })
    expect(verify.className).toContain('rounded-lg')
    expect(screen.getByText('0 / 5 done')).toBeInTheDocument()
  })

  it('sends the old product query to the listing page', async () => {
    server.use(signedIn)
    renderApp(`/studio?product=${productId}`)
    expect(await screen.findByRole('heading', { name: 'Ready to list Snapcron?' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'All listings' })).toHaveAttribute('href', '/studio')
  })

  it('lets a product with no domain skip verification and shows the badge', async () => {
    const base = studioProduct({ readiness: readiness([]), sources: [], domainChallenge: null })
    const flagged = {
      ...base,
      noDomainKind: 'browser_extension' as const,
      readiness: base.readiness.map((r) => (r.key === 'verify_domain' ? { ...r, optional: true } : r)),
    }
    const put = captureBody('put', '*/api/v1/studio/products/:id/no-domain', () => HttpResponse.json({ product: flagged }))
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: base })))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()

    await user.click(await screen.findByLabelText('This product has no domain to verify'))
    await waitFor(() => expect(put).toEqual([{ kind: 'browser_extension' }]))
    expect(await screen.findByText('Unverified domain')).toBeInTheDocument()
  })

  it('verifies a domain with a DNS TXT record', async () => {
    const unverified = studioProduct({
      readiness: readiness([]),
      sources: [],
      domainChallenge: null,
      websiteUrl: 'https://www.snapcron.dev',
    })
    const challenge = {
      domain: 'snapcron.dev',
      recordHost: '_productexit.snapcron.dev',
      recordType: 'TXT' as const,
      recordValue: 'productexit-verify=abc123',
      metaTag: '<meta name="productexit-verify" content="abc123">',
      expiresAt: '2026-11-30T15:00:00Z',
    }
    const started = captureBody('post', '*/api/v1/studio/products/:id/domain', () =>
      HttpResponse.json({ product: { ...unverified, domainChallenge: challenge } }),
    )
    const checked = captureBody('post', '*/api/v1/studio/products/:id/domain/check', () =>
      HttpResponse.json({
        product: studioProduct({
          readiness: readiness(['verify_domain']),
          sources: [{ kind: 'domain', externalRef: 'snapcron.dev', connectedAt: '2026-11-23T00:00:00Z', lastSyncedAt: '2026-11-23T00:00:00Z' }],
          domainChallenge: null,
        }),
      }),
    )
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: unverified })))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()

    await user.click(await screen.findByRole('button', { name: 'Verify' }))
    expect(screen.getByLabelText('Domain')).toHaveValue('snapcron.dev')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() => expect(started).toEqual([{ domain: 'snapcron.dev' }]))
    expect(screen.getByLabelText('Host')).toHaveValue('_productexit.snapcron.dev')
    expect(screen.getByLabelText('Value')).toHaveValue('productexit-verify=abc123')
    await user.click(screen.getByRole('button', { name: 'Edit connected sources' }))
    expect(screen.getByText('Pending')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Check DNS' }))
    await waitFor(() => expect(checked).toEqual([{ method: 'dns' }]))
    const result = screen.getByRole('status')
    expect(result).toHaveTextContent('DNS lookup finished')
    expect(result).toHaveTextContent('_productexit.snapcron.dev')
    expect(result).toHaveTextContent('snapcron.dev is verified')
    expect(screen.getByRole('link', { name: 'View' })).toHaveAttribute('href', 'https://snapcron.dev')
    expect(screen.queryByRole('button', { name: 'Check DNS' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })

  it('verifies a domain with a meta tag, dropping the DNS result when switching', async () => {
    const pending = studioProduct({
      readiness: readiness([]),
      sources: [],
      domainChallenge: {
        domain: 'snapcron.dev',
        recordHost: '_productexit.snapcron.dev',
        recordType: 'TXT',
        recordValue: 'productexit-verify=abc123',
        metaTag: '<meta name="productexit-verify" content="abc123">',
        expiresAt: '2026-11-30T15:00:00Z',
      },
    })
    const methods: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: pending })),
      http.post('*/api/v1/studio/products/:id/domain/check', async ({ request }) => {
        const body = (await request.json()) as { method: string }
        methods.push(body.method)
        if (body.method === 'dns') {
          return HttpResponse.json({ error: { code: 'VALIDATION_FAILED', message: 'No TXT record yet.' } }, { status: 400 })
        }
        return HttpResponse.json({ product: studioProduct({ readiness: readiness(['verify_domain']), domainChallenge: null }) })
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()

    await user.click(await screen.findByRole('button', { name: 'Check DNS' }))
    expect(await screen.findByText(/No TXT record yet/)).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: /Meta tag/ }))
    expect(screen.queryByText(/No TXT record yet/)).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Host')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Tag')).toHaveValue('<meta name="productexit-verify" content="abc123">')
    await user.click(screen.getByRole('button', { name: 'Check site' }))
    expect(await screen.findByText(/snapcron.dev is verified/)).toBeInTheDocument()
    expect(screen.getByText('Site check finished')).toBeInTheDocument()
    expect(methods).toEqual(['dns', 'meta'])
  })

  it('marks the account inventory as having no third-party accounts', async () => {
    server.use(signedIn)
    const saved = captureBody('put', '*/api/v1/studio/products/:id/services', () =>
      HttpResponse.json({
        product: studioProduct({
          noThirdPartyAccounts: true,
          readiness: readiness(['accounts']),
        }),
      }),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit' }))
    await user.click(screen.getByRole('button', { name: 'No third-party accounts' }))
    await waitFor(() => expect(saved).toEqual([{ services: [], none: true }]))
    expect(screen.queryByText('Every account a buyer needs transferred, with what it costs each month.')).not.toBeInTheDocument()
  })

  it('confirms the price and edits handover terms', async () => {
    server.use(signedIn)
    const confirmed = captureBody('post', '*/api/v1/studio/products/:id/listing/confirm-price', () =>
      HttpResponse.json({ product: studioProduct() }),
    )
    const terms = captureBody('put', '*/api/v1/studio/products/:id/listing', () => HttpResponse.json({ product: studioProduct() }))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Confirm' }))
    await waitFor(() => expect(confirmed).toHaveLength(1))

    await user.click(screen.getByRole('button', { name: 'Sign' }))
    await user.selectOptions(screen.getByLabelText('Post-sale support'), '60')
    expect(screen.getByText(/For 12 months after the sale is completed/)).toBeInTheDocument()
    await user.type(screen.getByLabelText('Type your full name to sign'), 'Priya N.')
    // A name alone isn't enough: the electronic records consent comes first.
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
    await user.click(await screen.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(terms[0]).toEqual({ supportDays: 60, nonCompeteMonths: 12, signedName: 'Priya N.', electronicRecordsConsent: true, consentVersion: testConsent.version }))
  })

  it('edits stats on a live listing', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listedProduct() })),
    )
    const saved = captureBody('put', '*/api/v1/studio/products/:id/stats', () => HttpResponse.json({ product: listedProduct() }))
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Edit your listing' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Edit stats' }))
    const mrr = screen.getByLabelText('Monthly recurring revenue')
    await user.clear(mrr)
    await user.type(mrr, '8,900')
    await user.type(screen.getByLabelText('Trailing 12-month revenue'), '$69,466.19')
    await user.type(screen.getByLabelText('Monthly churn'), '5.4')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(saved[0]).toMatchObject({
      mrrCents: 890_000, trailingRevenueCents: 6_946_619, churnBps: 540, payingCustomers: 38, nrrBps: null, startedOn: '2025-01-15', traction: [],
    })
  })

  it('locks the price and requirements in review and lets the seller withdraw', async () => {
    const base = listedProduct()
    const withStatus = (status: string, column: string) => ({ ...base, column, listing: { ...base.listing, status } })
    let current = withStatus('pending_review', 'listed')
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: current })),
      http.post('*/api/v1/studio/products/:id/listing/withdraw-review', () => {
        current = withStatus('draft', 'post_revenue')
        return HttpResponse.json({ product: current })
      }),
    )
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Formwell is in review' })).toBeInTheDocument()
    expect(screen.queryByText('The listing is frozen while a deal is in progress.')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Edit stats' })).toBeEnabled()
    expect(screen.queryByRole('radio', { name: 'Auction' })).not.toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Verified identity' })).toBeDisabled()
    expect(screen.getByRole('checkbox', { name: /Use a letter of intent/ })).toBeEnabled()

    await user.click(screen.getByRole('button', { name: 'Withdraw from review' }))
    expect(await screen.findByRole('radio', { name: 'Auction' })).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Verified identity' })).toBeEnabled()
    await waitFor(() => expect(screen.getByRole('tabpanel')).toHaveFocus())
  })

  it('freezes editing while a deal is in progress', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: { ...listedProduct(), contentEditable: false } })),
    )
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    expect(await screen.findByRole('button', { name: 'Edit stats' })).toBeDisabled()
  })

  it('freezes a sold product so it cannot be edited or relisted', async () => {
    const base = listedProduct()
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({
        product: { ...base, contentEditable: false, listing: { ...base.listing, status: 'sold' } },
      })),
    )
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    expect(await screen.findByRole('heading', { name: 'Formwell is sold' })).toBeInTheDocument()
    expect(screen.getAllByText("This product was sold, so it can't be edited or relisted.").length).toBeGreaterThan(0)
    expect(screen.getByText('Sold at this price.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Relist' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Edit stats' })).toBeDisabled()
    expect(screen.getByRole('checkbox', { name: 'Verified identity' })).toBeDisabled()
    expect(screen.getByRole('checkbox', { name: 'Asset sale' })).toBeDisabled()
    expect(screen.queryByRole('button', { name: 'Save sale types' })).not.toBeInTheDocument()
  })

  it('uploads a logo', async () => {
    let contentType: string | null = null
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listedProduct() })),
      http.post('*/api/v1/studio/products/:id/logo', ({ request }) => {
        contentType = request.headers.get('content-type')
        return HttpResponse.json({ product: { ...listedProduct(), logoUrl: '/api/v1/logos/x?v=1' } })
      }),
    )
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Edit logo' }))
    await user.upload(screen.getByLabelText('Logo image'), new File(['x'], 'logo.png', { type: 'image/png' }))
    await waitFor(() => expect(contentType).toMatch(/^multipart\/form-data; boundary=/))
    expect(await screen.findByRole('button', { name: 'Replace logo' })).toBeInTheDocument()
  })

  it('accepts an offer and opens the deal room', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: listedProduct() })),
      http.post('*/api/v1/offers/:id/accept', () => HttpResponse.json({ dealId }, { status: 201 })),
    )
    renderApp('/studio/listings/10000000-0000-4000-8000-000000000002')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Accept' }))
    await user.click(await screen.findByRole('button', { name: 'Open letter of intent' }))
    expect(await screen.findByRole('heading', { name: 'Deal room: ShipLog' })).toBeInTheDocument()
  })
})

describe('studio listings', () => {
  it('merges listing stats and history into the Studio home', async () => {
    server.use(signedIn)
    renderApp('/studio')
    expect(await screen.findByRole('heading', { level: 1, name: 'Listings' })).toBeInTheDocument()
    expect(await screen.findByText('Open offers')).toBeInTheDocument()
    const past = screen.getByRole('region', { name: 'Past listings' })
    expect(within(past).getByText('Pagecraft')).toBeInTheDocument()
    expect(within(past).getByRole('link', { name: 'Deal room' })).toHaveAttribute('href', `/deals/${dealId}`)
    const nav = screen.getByRole('navigation', { name: 'Studio' })
    expect(within(nav).getByRole('link', { name: 'Listings' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav).queryByRole('link', { name: 'Products' })).not.toBeInTheDocument()
  })

  it('greys out delete with a note when a listing has offers, and deletes otherwise', async () => {
    server.use(signedIn)
    const deleted: string[] = []
    server.use(http.delete('*/api/v1/studio/products/:id', ({ params }) => {
      deleted.push(String(params.id))
      return new HttpResponse(null, { status: 204 })
    }))
    const user = userEvent.setup()
    renderApp('/studio')
    expect(await screen.findByText("This listing has offers, so it can't be deleted.")).toBeInTheDocument()
    const buttons = screen.getAllByRole('button', { name: 'Delete' })
    expect(buttons.filter((b) => (b as HTMLButtonElement).disabled)).toHaveLength(1)

    await user.click(buttons.find((b) => !(b as HTMLButtonElement).disabled)!)
    await user.click(screen.getByRole('button', { name: 'Yes, delete' }))
    await waitFor(() => expect(deleted).toHaveLength(1))
  })

  it('redirects the old listings address to the Studio home', async () => {
    server.use(signedIn)
    renderApp('/studio/listings')
    expect(await screen.findByRole('heading', { level: 1, name: 'Listings' })).toBeInTheDocument()
  })

  it('auto-fills a new listing from its website', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/studio/products/autofill', () =>
        HttpResponse.json({
          draft: {
            websiteUrl: 'https://snapcron.io', name: 'Snapcron', tagline: 'Cron monitoring for developers',
            description: 'Get alerted when a job fails.', category: 'developer_tools', billingModel: null, techStack: ['Next.js', 'Stripe'],
          },
        }),
      ),
    )
    const created = captureBody('post', '*/api/v1/studio/products', () => HttpResponse.json({ product: studioProduct() }, { status: 201 }))
    renderApp('/studio')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New Listing' }))
    await user.click(await screen.findByRole('radio', { name: 'Web app or SaaS' }))
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await user.type(await screen.findByLabelText("Your product's website"), 'snapcron.io')
    await user.click(screen.getByRole('button', { name: 'Auto-fill' }))

    expect(await screen.findByLabelText(/^Name/)).toHaveValue('Snapcron')
    expect(screen.getByText(/Filled in from/)).toHaveTextContent('snapcron.io')
    expect(screen.getByLabelText(/^Tech stack/)).toHaveValue('Next.js, Stripe')
    await user.clear(screen.getByLabelText(/^Tagline/))
    await user.type(screen.getByLabelText(/^Tagline/), 'Know when cron fails')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() =>
      expect(created[0]).toEqual({
        name: 'Snapcron', tagline: 'Know when cron fails', description: 'Get alerted when a job fails.', category: 'developer_tools', assetType: 'web_app',
        billingModel: 'subscription', stage: 'pre_revenue', techStack: ['Next.js', 'Stripe'], websiteUrl: 'https://snapcron.io',
      }),
    )
  })

  it('creates a listing by hand when the site cannot be read', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/studio/products/autofill', () =>
        HttpResponse.json({ error: { code: 'SITE_UNREADABLE', message: "We couldn't read that website." } }, { status: 422 }),
      ),
    )
    const created = captureBody('post', '*/api/v1/studio/products', () => HttpResponse.json({ product: studioProduct() }, { status: 201 }))
    renderApp('/studio')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New Listing' }))
    await user.click(await screen.findByRole('radio', { name: 'Web app or SaaS' }))
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await user.type(await screen.findByLabelText("Your product's website"), 'nowhere.invalid')
    await user.click(screen.getByRole('button', { name: 'Auto-fill' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("We couldn't read that website.")

    await user.click(screen.getByRole('button', { name: 'Enter details manually' }))
    await user.type(screen.getByLabelText('Name'), 'Hand made')
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Choose a category.')
    expect(created).toHaveLength(0)

    const category = screen.getByRole('combobox', { name: 'Category' })
    await user.type(category, 'gov')
    const options = await screen.findByRole('listbox', { name: 'Categories' })
    expect(within(options).queryByRole('option', { name: 'Education' })).not.toBeInTheDocument()
    await user.click(within(options).getByRole('option', { name: 'Government' }))
    await user.click(screen.getByRole('button', { name: 'Create listing' }))
    await waitFor(() => expect(created[0]).toMatchObject({ name: 'Hand made', category: 'government', websiteUrl: '', techStack: [] }))
  })
})

describe('studio offers', () => {
  it('shows open offers against the asking price and filters by status and product', async () => {
    server.use(signedIn)
    renderApp('/studio/offers')
    const user = userEvent.setup()
    const list = await screen.findByRole('region', { name: 'Open offers' })
    expect(within(list).getAllByRole('listitem')).toHaveLength(2)
    expect(within(list).getByText('88% of asking · asking $150,000')).toBeInTheDocument()
    expect(within(list).getByText('“Can close this month.”')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /Decided/ }))
    const decided = screen.getByRole('region', { name: 'Decided offers' })
    expect(within(decided).getByText('Ana P.')).toBeInTheDocument()
    expect(within(decided).getByRole('link', { name: 'Open deal room' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /All/ }))
    await user.selectOptions(screen.getByLabelText('Product'), 'Pagecraft')
    expect(within(screen.getByRole('region', { name: 'All offers' })).getAllByRole('listitem')).toHaveLength(1)
  })

  it('shows offers the signed-in user has made on other listings', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/offers', () => HttpResponse.json({ offers: [] })),
      http.get('*/api/v1/me/offers', () =>
        HttpResponse.json({
          offers: [
            {
              id: '40000000-0000-4000-8000-000000000099',
              listingId: '20000000-0000-4000-8000-000000000002',
              productName: 'Recapcast', assetType: 'web_app' as const,
              buyerName: 'Chase W.',
              amountCents: 24_000_000,
              currency: 'USD',
              message: 'Happy to move quickly.',
              status: 'pending',
              createdAt: '2026-11-23T22:18:51Z',
              decidedAt: null,
              dealId: null,
              ...thread('40000000-0000-4000-8000-000000000099', 24_000_000),
            },
          ],
        }),
      ),
    )
    renderApp('/studio/offers')
    const sent = await screen.findByRole('region', { name: 'Offers you\'ve made' })
    expect(within(sent).getByRole('link', { name: 'Recapcast' })).toHaveAttribute('href', '/listings/20000000-0000-4000-8000-000000000002')
    expect(within(sent).getByText('$240,000')).toBeInTheDocument()
    expect(within(sent).getByText('With the seller')).toBeInTheDocument()
    expect(within(sent).getByRole('button', { name: 'Withdraw offer' })).toBeInTheDocument()
    expect(screen.getByText('No offers on your listings yet. Buyers can make offers once a fixed-price listing is published.')).toBeInTheDocument()
  })

  it('declines an offer', async () => {
    server.use(signedIn)
    const declined = captureBody('post', '*/api/v1/offers/:id/decline', () => new HttpResponse(null, { status: 204 }))
    renderApp('/studio/offers')
    const user = userEvent.setup()
    const row = (await screen.findByText('Jordan T.')).closest('li')
    if (!row) throw new Error('offer row not found')
    await user.click(within(row).getByRole('button', { name: 'Decline' }))
    await waitFor(() => expect(declined).toHaveLength(1))
  })

  it('accepts an offer and opens the deal room', async () => {
    const accepted = captureBody('post', '*/api/v1/offers/:id/accept', () => HttpResponse.json({ dealId }, { status: 201 }))
    server.use(signedIn)
    renderApp('/studio/offers')
    const user = userEvent.setup()
    const row = (await screen.findByText('Marcus R.')).closest('li')
    if (!row) throw new Error('offer row not found')
    await user.click(within(row).getByRole('button', { name: 'Accept' }))
    expect(await within(row).findByText(/non-binding except for exclusivity and confidentiality/)).toBeInTheDocument()
    expect(within(row).getByText(/success fee: 5% of the price/i)).toBeInTheDocument()
    expect(within(row).queryByLabelText('Type your full name to sign')).not.toBeInTheDocument()
    await user.click(within(row).getByRole('button', { name: 'Open letter of intent' }))
    await waitFor(() => expect(accepted[0]).toEqual({}))
    expect(await screen.findByRole('heading', { name: 'Deal room: ShipLog' })).toBeInTheDocument()
  })

  it('counters an offer with a price, terms and expiry', async () => {
    const countered = captureBody('post', '*/api/v1/offers/:id/counter', () =>
      HttpResponse.json({
        offer: {
          id: '40000000-0000-4000-8000-0000000000aa',
          amountCents: 14_000_000,
          createdAt: '2026-11-24T00:00:00Z',
          proposedBy: 'seller',
          awaiting: 'buyer',
          message: 'Closer to asking.',
          expiresAt: '2026-12-01T00:00:00Z',
          inspectionDays: 14,
          supportDays: 30,
          termsNote: 'Includes the domain.',
          round: 2,
        },
      }),
    )
    server.use(signedIn)
    renderApp('/studio/offers')
    const user = userEvent.setup()
    const row = (await screen.findByText('Marcus R.')).closest('li')
    if (!row) throw new Error('offer row not found')
    await user.click(within(row).getByRole('button', { name: 'Counter' }))
    const dialog = await screen.findByRole('dialog', { name: /Counter the offer/ })
    const price = within(dialog).getByLabelText(/Your price/)
    await user.clear(price)
    await user.type(price, '140000')
    await user.type(within(dialog).getByLabelText(/Inspection period/), '14')
    await user.type(within(dialog).getByLabelText(/Post-sale support/), '30')
    await user.type(within(dialog).getByLabelText('Message (optional)'), 'Closer to asking.')
    await user.type(within(dialog).getByLabelText('Terms (optional)'), 'Includes the domain.')
    await user.click(within(dialog).getByRole('button', { name: 'Send counter-offer' }))
    await waitFor(() => expect(countered[0]).toEqual({
      amountCents: 14_000_000,
      inspectionDays: 14,
      supportDays: 30,
      message: 'Closer to asking.',
      termsNote: 'Includes the domain.',
      expiresInDays: 7,
    }))
  })

  it('waits on the buyer after the seller has countered', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/offers', () => HttpResponse.json({
        offers: [{
          id: '40000000-0000-4000-8000-00000000001a',
          listingId: '20000000-0000-4000-8000-000000000002',
          productId: '10000000-0000-4000-8000-000000000002',
          productName: 'Formwell', assetType: 'web_app' as const, buyerName: 'Marcus R.', amountCents: 14_500_000, currency: 'USD',
          message: 'Meet me here', status: 'pending', createdAt: '2026-11-22T00:00:00Z', decidedAt: null, dealId: null,
          askingPriceCents: 15_000_000, listingStatus: 'published', supportDays: 14, nonCompeteMonths: 12, useLoi: false, feeBps: 500, saleType: 'asset',
          buyer: {
            id: '00000000-0000-4000-8000-0000000000b1', displayName: 'Marcus R.', avatarUrl: '', buyerType: 'individual',
            budgetMinCents: null, budgetMaxCents: null, currency: 'USD', identityVerified: false, backgroundClear: false,
            proofOfFunds: false, proofTier: '', memberSince: '2025-01-01T00:00:00Z', proBuyer: false, acquisitions: 0, responseRateBps: null, ratingAverage: null, ratingCount: 0,
          },
          ...thread('40000000-0000-4000-8000-000000000010', 14_000_000, {
            proposedBy: 'seller', awaiting: 'buyer', round: 2, termsNote: 'Domain included.',
            history: [
              { id: '40000000-0000-4000-8000-000000000010', proposedBy: 'buyer', amountCents: 14_000_000, message: '', inspectionDays: null, supportDays: null, termsNote: '', status: 'countered', createdAt: '2026-11-21T00:00:00Z' },
              { id: '40000000-0000-4000-8000-00000000001a', proposedBy: 'seller', amountCents: 14_500_000, message: 'Meet me here', inspectionDays: 14, supportDays: 30, termsNote: 'Domain included.', status: 'pending', createdAt: '2026-11-22T00:00:00Z' },
            ],
          }),
        }],
      })),
    )
    renderApp('/studio/offers')
    const row = (await screen.findByText('Marcus R.')).closest('li')
    if (!row) throw new Error('offer row not found')
    expect(within(row).getByText("You countered. It's the buyer's move.")).toBeInTheDocument()
    expect(within(row).getByText('Domain included.')).toBeInTheDocument()
    expect(within(row).queryByRole('button', { name: 'Accept' })).not.toBeInTheDocument()
  })
})

describe('studio settings', () => {
  it('saves notification choices and points password changes at the profile', async () => {
    server.use(signedIn)
    const saved = captureBody('put', '*/api/v1/me/settings', () =>
      HttpResponse.json({
        notifyOffers: false,
        notifyBids: true,
        notifyDeals: true,
        notifyMessages: true,
        notifyMarketing: false,
        notifyWatchlist: true,
        notifyReports: true,
        notifyDigest: false,
        timezone: 'UTC',
        displayCurrency: '',
      }),
    )
    renderApp('/studio/settings')
    const user = userEvent.setup()

    expect(await screen.findByRole('heading', { name: 'Settings' })).toBeInTheDocument()
    expect(screen.getByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page')
    expect(screen.queryByRole('link', { name: 'Payouts' })).not.toBeInTheDocument()
    expect(await within(screen.getByRole('region', { name: 'Payouts' })).findByText(/Escrow\.com/)).toBeInTheDocument()
    expect(within(screen.getByRole('region', { name: 'Payouts' })).getByText(/5%/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'profile' })).toHaveAttribute('href', '/profile')
    expect(screen.getByRole('link', { name: 'Change your password' })).toHaveAttribute('href', '/profile?tab=password')
    expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument()

    expect(screen.getByRole('checkbox', { name: 'Product updates' })).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: 'Messages' })).toBeChecked()
    expect(screen.getByText(/Always sent:/)).toBeInTheDocument()

    await user.click(screen.getByRole('checkbox', { name: 'Offers' }))
    await user.click(screen.getByRole('button', { name: 'Save notifications' }))
    await waitFor(() =>
      expect(saved[0]).toEqual({
        notifyOffers: false,
        notifyBids: true,
        notifyDeals: true,
        notifyMessages: true,
        notifyMarketing: false,
        notifyWatchlist: true,
        notifyReports: true,
        notifyDigest: false,
        timezone: 'UTC',
        displayCurrency: '',
      }),
    )
    expect(screen.getByRole('status')).toHaveTextContent('Saved.')
  })

})

describe('studio deals', () => {
  const summary = (n: number, overrides: Record<string, unknown>) => ({
    id: `30000000-0000-4000-8000-00000000000${n}`, reference: `SLB-20${n}0`, productName: 'Formwell', role: 'seller',
    status: 'handover_in_progress', amountCents: 14_000_000, currency: 'USD',
    counterpart: { id: '6f1c1d3e-0000-4000-8000-000000000009', displayName: 'Marcus R.' }, createdAt: '2026-11-20T00:00:00Z',
    ...overrides,
  })

  it('shows the seller\'s deals in the Studio with its sidebar', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/deals', () =>
        HttpResponse.json({
          deals: [
            summary(1, {}),
            summary(2, { productName: 'Pagecraft', status: 'completed', amountCents: 3_000_000 }),
            summary(3, { productName: 'Bought thing', role: 'buyer' }),
          ],
        }),
      ),
    )
    renderApp('/studio/deals')
    const active = await screen.findByRole('region', { name: 'In progress' })
    expect(within(active).getByRole('link', { name: /Formwell/ })).toHaveAttribute('href', '/deals/30000000-0000-4000-8000-000000000001')
    expect(within(active).getByText('Handover in progress')).toBeInTheDocument()
    expect(within(screen.getByRole('region', { name: 'Past' })).getByText('Pagecraft')).toBeInTheDocument()
    expect(screen.queryByText('Bought thing')).not.toBeInTheDocument() // buying lives under My deals
    expect(screen.getByText('Sold').nextElementSibling).toHaveTextContent('$30,000')
    const nav = screen.getByRole('navigation', { name: 'Studio' })
    expect(within(nav).getByRole('link', { name: 'Deals & handovers' })).toHaveAttribute('aria-current', 'page')
  })

  it('explains how deals start when there are none', async () => {
    server.use(signedIn)
    renderApp('/studio/deals')
    expect(await screen.findByRole('heading', { name: 'No deals yet' })).toBeInTheDocument()
  })
})

describe('deal room', () => {
  it('shows progress, escrow and the checklist for the buyer', async () => {
    server.use(signedIn)
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByRole('heading', { name: 'Deal room: ShipLog' })).toBeInTheDocument()
    expect(screen.getByText('1 of 3 confirmed')).toBeInTheDocument()
    expect(screen.getByText('Asset handover').closest('li')).toHaveAttribute('aria-current', 'step')
    expect(screen.getByText('5% · $3,000')).toBeInTheDocument()
    expect(screen.getByText('Vercel project transfer confirmed by Marcus R.')).toBeInTheDocument()
    expect(screen.getByText('$60,000 received into escrow.')).toBeInTheDocument()
    // Unsent items can't be confirmed.
    const domain = screen.getByText('Domain: shiplog.app').closest('li')!
    expect(within(domain).getByRole('button', { name: 'Confirm received' })).toBeDisabled()
  })

  it('confirms an item and posts a message', async () => {
    server.use(signedIn)
    const confirms = captureBody('post', '*/api/v1/deals/:id/items/:itemId/confirm', () => HttpResponse.json({ deal: deal() }))
    const messages = captureBody('post', '*/api/v1/deals/:id/messages', () => HttpResponse.json({ deal: deal() }))
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const neon = (await screen.findByText('Neon Postgres')).closest('li')!
    await user.click(within(neon).getByRole('button', { name: 'Confirm received' }))
    await waitFor(() => expect(confirms).toHaveLength(1))

    await user.type(screen.getByLabelText('Message Priya'), 'Got the database, thanks!')
    await user.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(messages[0]).toEqual({ body: 'Got the database, thanks!' }))
  })

  it('lets the seller mark items sent', async () => {
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ viewerRole: 'seller' }) })))
    renderApp(`/deals/${dealId}`)
    const domain = (await screen.findByText('Domain: shiplog.app')).closest('li')!
    expect(within(domain).getByRole('button', { name: 'Mark as sent' })).toBeEnabled()
    expect(screen.getByText(/You \(seller\) and Marcus R\. \(buyer\)/)).toBeInTheDocument()
  })

  it('lets the buyer open Escrow.com funding', async () => {
    const awaiting = { status: 'awaiting_funding', fundedAt: null, escrowHeldCents: 0, escrowAvailable: true }
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal(awaiting) })))
    const starts = captureBody('post', '*/api/v1/deals/:id/escrow', () =>
      HttpResponse.json({ deal: deal({ ...awaiting, escrow: pendingEscrow() }) }),
    )
    captureBody('post', '*/api/v1/deals/:id/escrow/refresh', () =>
      HttpResponse.json({ deal: deal({ ...awaiting, escrow: pendingEscrow() }) }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const funding = await screen.findByRole('button', { name: 'Fund escrow with Escrow.com' })
    expect(screen.getByTestId('fee-summary')).toHaveTextContent(/success fee/i)
    await user.click(funding)
    await waitFor(() => expect(starts).toHaveLength(1))
    const link = await screen.findByRole('link', { name: /Open on Escrow.com/ })
    expect(link).toHaveAttribute('href', 'https://my.escrow-sandbox.com/transaction.asp?TID=190202')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByText(/Seller needs to agree to the terms/)).toBeInTheDocument()
  })

  it('tells the seller the buyer funds escrow, and says when it is unavailable', async () => {
    const awaiting = { status: 'awaiting_funding', fundedAt: null, escrowHeldCents: 0, viewerRole: 'seller' }
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal(awaiting) })))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText(/Online escrow funding isn't available yet/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Fund escrow with Escrow.com' })).not.toBeInTheDocument()
  })

  it('refreshes an open Escrow.com transaction when the deal room opens', async () => {
    const funded = deal({ escrowAvailable: true, escrow: pendingEscrow({ status: 'funded', sellerAgreed: true }) })
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: funded })))
    const refreshes = captureBody('post', '*/api/v1/deals/:id/escrow/refresh', () => HttpResponse.json({ deal: funded }))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText(/Escrow.com holds your payment/)).toBeInTheDocument()
    await waitFor(() => expect(refreshes).toHaveLength(1))
  })

  it('raises an issue', async () => {
    server.use(signedIn)
    const issues = captureBody('post', '*/api/v1/deals/:id/issues', () =>
      HttpResponse.json({ deal: deal({ status: 'disputed', openIssue: { reason: 'Repo is missing history.', openedByName: 'Marcus R.', openedAt: '2026-11-23T00:00:00Z' } }) }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Raise an issue' }))
    await user.type(screen.getByLabelText("What's wrong?"), 'Repo is missing history.')
    await user.click(screen.getByRole('button', { name: 'Raise issue' }))
    await waitFor(() => expect(issues[0]).toEqual({ reason: 'Repo is missing history.' }))
    expect(await screen.findByText(/Issue open: the deal is paused/)).toBeInTheDocument()
  })

  it('shows every agreement and signs each one with a typed name', async () => {
    const signs = captureBody('post', '*/api/v1/deals/:id/agreements/:kind/sign', () => HttpResponse.json({ deal: deal() }))
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({
      deal: deal({
        status: 'awaiting_signatures',
        agreementsSignedAt: null,
        fundedAt: null,
        escrowHeldCents: 0,
        agreements: [
          { kind: 'non_compete_support', body: 'For 12 months after the sale is completed, the seller will not create, operate, or acquire a product that competes with ShipLog.', buyerSignedAt: null, sellerSignedAt: '2026-11-14T00:00:00Z', buyerSignedName: '', sellerSignedName: 'Priya N.', documentHash: 'hash-1', blanks: [] },
          { kind: 'asset_purchase', body: 'ASSET PURCHASE AGREEMENT for ShipLog. [GOVERNING LAW: to be agreed by the parties]', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '', documentHash: 'hash-1', blanks: [{ text: '[GOVERNING LAW: to be agreed by the parties]', class: 'party', fieldKey: 'governing_law' }] },
          { kind: 'ip_assignment', body: '', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '', documentHash: 'hash-1', blanks: [] },
        ],
      }),
    })))
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/For 12 months after the sale is completed/)).toBeInTheDocument()
    expect(screen.getByText(/Priya N\. signed as Priya N\./)).toBeInTheDocument()
    expect(screen.getByText(/ASSET PURCHASE AGREEMENT for ShipLog/)).toBeInTheDocument()
    // An agreement with no text offers nothing to sign.
    expect(screen.getByText("This agreement has no text yet, so it can't be signed.")).toBeInTheDocument()
    expect(screen.queryByRole('form', { name: 'Sign IP assignment' })).not.toBeInTheDocument()
    const form = within(screen.getByRole('form', { name: 'Sign Asset purchase agreement' }))
    expect(form.getByText(/Text in square brackets is not filled in/)).toBeInTheDocument()
    expect(form.getByRole('button', { name: 'Sign agreement' })).toBeDisabled()
    await user.type(form.getByLabelText('Type your full name to sign'), 'Marcus Rivera')
    expect(form.getByRole('button', { name: 'Sign agreement' })).toBeDisabled()
    await user.click(await form.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(form.getByRole('button', { name: 'Sign agreement' }))
    await waitFor(() => expect(signs[0]).toEqual({ signedName: 'Marcus Rivera', electronicRecordsConsent: true, consentVersion: testConsent.version, documentHash: 'hash-1' }))
  })

  it('shows why a document with unfilled blanks cannot be signed', async () => {
    const message = "This document still has points in [SQUARE BRACKETS] that haven't been filled in, so it can't be signed yet. Contact Product Exit."
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({
        deal: deal({
          status: 'awaiting_signatures', agreementsSignedAt: null, fundedAt: null, escrowHeldCents: 0,
          agreements: [{ kind: 'asset_purchase', body: 'Price [PRICE]', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '', documentHash: 'hash-1', blanks: [{ text: '[PRICE]', class: 'system' }] }],
        }),
      })),
      http.post('*/api/v1/deals/:id/agreements/:kind/sign', () =>
        HttpResponse.json({ error: { code: 'DOCUMENT_HAS_PLACEHOLDERS', message } }, { status: 409 })),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const form = within(await screen.findByRole('form', { name: 'Sign Asset purchase agreement' }))
    await user.type(form.getByLabelText('Type your full name to sign'), 'Marcus Rivera')
    await user.click(await form.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(form.getByRole('button', { name: 'Sign agreement' }))
    expect(await screen.findByText(message)).toBeInTheDocument()
  })

  it('shows a non-binding letter of intent and posts a signature', async () => {
    const text = 'LETTER OF INTENT (version 1)\n\nTHIS LOI IS NON-BINDING, EXCEPT FOR THE EXCLUSIVITY AND CONFIDENTIALITY CLAUSES BELOW, WHICH ARE BINDING.'
    const loiDeal = deal({
      status: 'loi',
      usesLoi: true,
      viewerRole: 'buyer',
      agreementsSignedAt: null,
      fundedAt: null,
      escrowHeldCents: 0,
      loi: {
        amountCents: 6_000_000,
        paymentStructure: 'cash_at_close',
        assets: 'The codebase',
        ddDays: 21,
        exclusivityDays: 21,
        targetClose: '2027-01-15',
        supportDays: 30,
        conditions: '',
        governingLaw: 'Delaware',
        buyerSignedAt: null,
        sellerSignedAt: null,
        buyerSignedName: '',
        sellerSignedName: '',
        text,
        textVersion: 1,
        documentHash: 'letter-1',
      },
    })
    const signs = captureBody('post', '*/api/v1/deals/:id/loi/sign', () => HttpResponse.json({ deal: loiDeal }))
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: loiDeal })))
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    expect(await screen.findByText(/NON-BINDING, EXCEPT FOR THE EXCLUSIVITY AND CONFIDENTIALITY/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Sign agreement' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Handover checklist' })).not.toBeInTheDocument()
    await user.type(screen.getByLabelText('Type your full name to sign'), 'Marcus Rivera')
    await user.click(await screen.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(screen.getByRole('button', { name: 'Sign letter of intent' }))
    await waitFor(() => expect(signs[0]).toEqual({ signedName: 'Marcus Rivera', electronicRecordsConsent: true, consentVersion: testConsent.version, documentHash: 'letter-1' }))
  })

  it('hides deals from non-parties', async () => {
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Deal not found.' } }, { status: 404 })))
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByRole('heading', { name: 'Deal not found' })).toBeInTheDocument()
  })
})

describe('auctions', () => {
  it('shows the current bid, reserve status, countdown and bid history', async () => {
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: auctionListing() })))
    renderApp(`/listings/${listingId}`)
    const panel = (await screen.findByText('Current bid')).parentElement!
    expect(within(panel).getByText('$61,000')).toBeInTheDocument()
    expect(screen.getByText('Reserve not met')).toBeInTheDocument()
    expect(screen.getByText('Time left')).toBeInTheDocument()
    expect(screen.getByText('Minimum bid $62,220')).toBeInTheDocument()
    const history = screen.getByRole('heading', { name: 'Bid history' }).closest('section')!
    expect(within(history).getAllByRole('row')).toHaveLength(4)
    // Auctions take bids, not offers.
    expect(screen.queryByRole('button', { name: 'Make an offer' })).not.toBeInTheDocument()
  })

  it('places the minimum bid when the field is left empty', async () => {
    server.use(signedIn, http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: auctionListing({ isSeller: false, productId: null, pendingOffer: null, dealId: null }) })))
    const bids = captureBody('post', '*/api/v1/listings/:id/bids', () =>
      HttpResponse.json({ listing: auctionListing({ isSeller: false, productId: null, pendingOffer: null, dealId: null }, { currentBidCents: 6_222_000, bidCount: 4, viewerStatus: 'leading', minNextBidCents: 6_347_000 }) }, { status: 201 }),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('checkbox', { name: /figures are provided by the seller/ }))
    await user.click(screen.getByRole('button', { name: 'Place bid' }))
    await waitFor(() => expect(bids[0]).toEqual({ amountCents: 6_222_000, currency: 'USD' }))
    expect(await screen.findByText("You're the highest bidder.")).toBeInTheDocument()
  })

  it('shows a too-low bid error from the server', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: auctionListing({ isSeller: false, productId: null, pendingOffer: null, dealId: null }) })),
      http.post('*/api/v1/listings/:id/bids', () => HttpResponse.json({ error: { code: 'BID_TOO_LOW', message: 'Bids must be at least $62,220.' } }, { status: 400 })),
    )
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Your bid'), '62,000')
    await user.click(screen.getByRole('checkbox', { name: /figures are provided by the seller/ }))
    await user.click(screen.getByRole('button', { name: 'Place bid' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Bids must be at least $62,220.')
  })

  it('sends anonymous bidders to log in', async () => {
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: auctionListing() })))
    renderApp(`/listings/${listingId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Place bid' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('shows an ended auction without a bid form', async () => {
    server.use(http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: { ...auctionListing(null, { open: false }), status: 'ended' } })))
    renderApp(`/listings/${listingId}`)
    expect(await screen.findByText('This auction has ended.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Place bid' })).not.toBeInTheDocument()
  })

  it('lets a no-revenue listing price start at $500', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({
        product: studioProduct({
          mrrCents: null,
          revenueVerified: false,
          suggestedPriceCents: 100_000,
          listing: {
            id: '20000000-0000-4000-8000-000000000013', status: 'draft', listingType: 'fixed_price', askingPriceCents: 100_000, currency: 'USD', saleTypesAccepted: ['asset'],
            priceConfirmedAt: null, saleReason: '', inclusions: [], supportDays: null, nonCompeteMonths: null,
            handoverSignedAt: null, handoverSignedName: '', removedAt: null, removalReason: '', reviewNote: '', submittedAt: null,
            reservePriceCents: null, auctionDays: null, endsAt: null, currentBidCents: null, bidCount: 0,
            requireVerifiedIdentity: false, requireProofOfFunds: false, proofTier: 'under_50k', useLoi: false, underLoi: false, publicAt: null, earlyAccessOptOut: false, socialAutopostOptOut: false, socialPosting: null, plan: 'basic', planFeeBps: null, feeBps: 500,
          },
        }),
      })),
    )
    renderApp(`/studio/listings/${productId}`)
    const slider = await screen.findByLabelText('Drag to set a price')
    expect(slider).toHaveAttribute('min', '50000')
    expect(slider).toHaveAttribute('step', '50000')
    expect(screen.getByText('No revenue yet, so price on traction and the code. You set the price; buyers can still make offers.')).toBeInTheDocument()
  })

  it('takes an exact asking price that the slider cannot reach, and keeps focus in the field', async () => {
    let asking = 900_000
    const draft = () => {
      const p = studioProduct()
      return HttpResponse.json({ product: { ...p, listing: { ...p.listing!, askingPriceCents: asking } } })
    }
    server.use(signedIn, http.get('*/api/v1/studio/products/:id', draft))
    const puts = captureBody('put', '*/api/v1/studio/products/:id/listing', () => {
      asking = 890_000
      return draft()
    })
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    const field = await screen.findByLabelText('Asking price')
    expect(field).toHaveValue('9000')
    await user.clear(field)
    await user.type(field, '8,900{Enter}')
    await waitFor(() => expect(puts[0]).toEqual({ askingPriceCents: 890_000 }))
    await waitFor(() => expect(field).toHaveValue('8900'))
    expect(field).toHaveFocus()
    expect(screen.getByLabelText('Drag to set a price')).toHaveAttribute('aria-valuetext', '$8,900')
  })

  it('moves the asking price field with the slider', async () => {
    server.use(signedIn)
    renderApp(`/studio/listings/${productId}`)
    fireEvent.change(await screen.findByLabelText('Drag to set a price'), { target: { value: '950000' } })
    expect(screen.getByLabelText('Asking price')).toHaveValue('9500')
  })

  it('says so when a typed price cannot be read, and saves nothing', async () => {
    server.use(signedIn)
    const puts = captureBody('put', '*/api/v1/studio/products/:id/listing', () => HttpResponse.json({ product: studioProduct() }))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    const field = await screen.findByLabelText('Asking price')
    await user.clear(field)
    await user.type(field, '8.900')
    await user.tab()
    expect(field).toBeInvalid()
    expect(field).toHaveAccessibleDescription(/Enter a price, for example 9,500 or 9,500.50/)
    expect(puts).toEqual([])
  })

  it('lets a seller switch a draft to an auction', async () => {
    server.use(signedIn)
    const puts = captureBody('put', '*/api/v1/studio/products/:id/listing', () => HttpResponse.json({ product: studioProduct() }))
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    await user.click(await screen.findByRole('radio', { name: 'Auction' }))
    // Opens at half the $9,000 price, with the price as the minimum.
    await waitFor(() => expect(puts[0]).toEqual({ listingType: 'auction', askingPriceCents: 450_000, reservePriceCents: 900_000, auctionDays: 7 }))
  })

  it('offers accept-high-bid and relist on an ended auction', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: endedAuctionProduct() })),
      http.post('*/api/v1/studio/products/:id/listing/accept-high-bid', () => HttpResponse.json({ dealId }, { status: 201 })),
    )
    renderApp(`/studio/listings/${productId}`)
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: "Snapcron's auction has ended" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Relist' })).toBeInTheDocument()
    const accepted = captureBody('post', '*/api/v1/studio/products/:id/listing/accept-high-bid', () => HttpResponse.json({ dealId }, { status: 201 }))
    await user.click(screen.getByRole('button', { name: 'Accept $9,500' }))
    expect(screen.getByTestId('fee-summary')).toHaveTextContent(/success fee: .* of the price \(\$.*\), paid by the seller/i)
    expect(screen.getByTestId('fee-summary')).toHaveTextContent(/Escrow\.com fee:/)
    await user.type(screen.getByLabelText('Type your full name to sign'), 'Priya N.')
    await user.click(await screen.findByRole('checkbox', { name: /agree to sign electronically/ }))
    await user.click(screen.getByRole('button', { name: 'Sign and open deal' }))
    await waitFor(() => expect(accepted[0]).toEqual({ signedName: 'Priya N.', electronicRecordsConsent: true, consentVersion: testConsent.version }))
    expect(await screen.findByRole('heading', { name: 'Deal room: ShipLog' })).toBeInTheDocument()
  })
})
