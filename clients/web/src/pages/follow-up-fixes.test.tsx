import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { emptyFilters, hasActiveFilters, parseDollars } from '../features/marketplace/filters'
import { htmlToMarkdown } from '../features/messages/markdown'
import { fromSavedQuery, toSavedQuery } from '../features/watch/search-query'
import { percentFromBps } from '../lib/format'
import { safeNext } from '../lib/safe-next'
import { deal, dealId, listedProduct, listingDetail, listingId, receivedOffers, thread } from '../test/mocks/fixtures'
import { settingsWith, signedIn, testListings, testSession, testUser } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const asRole = (platformRole: 'admin' | 'support') =>
  http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole } }))
const queues = http.get('*/api/v1/admin/queues', () =>
  HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 }),
)
const failing = (status = 503) => HttpResponse.json({ error: { code: 'INTERNAL', message: 'Something broke.' } }, { status })
const md = (html: string) => {
  const el = document.createElement('div')
  el.innerHTML = html
  return htmlToMarkdown(el)
}
/** What coming back to the tab does: every query on screen loads again. */
const comeBack = () => act(() => { window.dispatchEvent(new Event('visibilitychange')) })

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const convA = '70000000-0000-4000-8000-000000000001'
const convB = '70000000-0000-4000-8000-000000000002'
const conversation = (id: string, name: string) => ({
  id, listingId, listingName: 'ShipLog', role: 'buyer', other: { id: '00000000-0000-4000-8000-00000000d3e0', displayName: name, avatarUrl: '' },
  lastMessage: 'Hello', lastMessageAt: '2026-11-23T10:00:00Z', unreadCount: 0,
})

describe('messages', () => {
  const serve = () => server.use(
    signedIn,
    http.get('*/api/v1/me/conversations', () => HttpResponse.json({ conversations: [conversation(convA, 'Priya N.'), conversation(convB, 'Sam S.')] })),
    http.get('*/api/v1/conversations/:id', ({ params }) => HttpResponse.json({
      conversation: { ...conversation(String(params.id), params.id === convA ? 'Priya N.' : 'Sam S.'), buyer: null, blockedByMe: false, messages: [] },
    })),
  )

  it('starts the next conversation with an empty reply', async () => {
    serve()
    renderApp(`/messages/${convA}`)
    const user = userEvent.setup()
    // Both are loaded, so moving between them never shows the loading state.
    await screen.findByRole('heading', { name: 'Priya N.' })
    await user.click(screen.getByRole('link', { name: /Sam S\./ }))
    await screen.findByRole('heading', { name: 'Sam S.' })
    await user.click(screen.getByRole('link', { name: /Priya N\./ }))
    await screen.findByRole('heading', { name: 'Priya N.' })
    const box = await screen.findByRole('textbox', { name: 'Reply' })
    await user.click(box)
    await user.keyboard('Only for Priya')
    expect(box).toHaveTextContent('Only for Priya')
    await user.click(screen.getByRole('link', { name: /Sam S\./ }))
    await screen.findByRole('heading', { name: 'Sam S.' })
    expect(screen.getByRole('textbox', { name: 'Reply' })).toHaveTextContent('')
  })

  it('keeps the conversation on screen when a background refresh fails', async () => {
    serve()
    renderApp(`/messages/${convA}`)
    await screen.findByRole('heading', { name: 'Priya N.' })
    let calls = 0
    server.use(
      http.get('*/api/v1/conversations/:id', () => { calls += 1; return failing() }),
      http.get('*/api/v1/me/conversations', () => { calls += 1; return failing() }),
    )
    comeBack()
    await waitFor(() => expect(calls).toBe(2))
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.getByRole('heading', { name: 'Priya N.' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Sam S\./ })).toBeInTheDocument()
  })

  it('escapes a line that only looks like a list, and indents nested lists under their item', () => {
    expect(md('1. First we talk')).toBe('1\\. First we talk')
    expect(md('- not a list')).toBe('\\- not a list')
    expect(md('<ol><li>a<ul><li>b<ol><li>c</li></ol></li></ul></li></ol>')).toBe('1. a\n   - b\n     1. c')
    expect(md(`<ol>${'<li>x</li>'.repeat(9)}<li>ten<ul><li>in</li></ul></li></ol>`)).toMatch(/10\. ten\n {4}- in$/)
  })
})

describe('a failed background refresh', () => {
  it('leaves the deal room open, but not once the deal is gone', async () => {
    server.use(signedIn)
    renderApp(`/deals/${dealId}`)
    await screen.findByRole('heading', { name: 'Handover checklist' })
    let calls = 0
    server.use(http.get('*/api/v1/deals/:id', () => { calls += 1; return failing() }))
    comeBack()
    await waitFor(() => expect(calls).toBe(1))
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.getByRole('heading', { name: 'Handover checklist' })).toBeInTheDocument()
    server.use(http.get('*/api/v1/deals/:id', () => failing(404)))
    comeBack()
    expect(await screen.findByRole('heading', { name: 'Deal not found' })).toBeInTheDocument()
  })
})

describe('the letter of intent', () => {
  const loi = {
    amountCents: 6_000_000, paymentStructure: 'cash_at_close', assets: 'The code', ddDays: 21, exclusivityDays: 21, targetClose: '2099-01-15',
    supportDays: 30, conditions: '', governingLaw: 'Delaware', buyerSignedAt: null, sellerSignedAt: null, buyerSignedName: '', sellerSignedName: '',
    text: 'LETTER', textVersion: 2, documentHash: 'letter-1',
  }
  const letter = (hash: string) => deal({ status: 'loi', usesLoi: true, agreementsSignedAt: null, fundedAt: null, loi: { ...loi, documentHash: hash, text: `LETTER ${hash}` } })

  it('sends the version the edit started from, even after the other side changed it', async () => {
    let hash = 'letter-1'
    const bodies: { documentHash?: string }[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: letter(hash) })),
      http.post('*/api/v1/deals/:id/loi', async ({ request }) => {
        bodies.push((await request.json()) as { documentHash?: string })
        if (bodies.length > 1) return HttpResponse.json({ deal: letter('letter-3') })
        return HttpResponse.json({ error: { code: 'DOCUMENT_CHANGED', message: 'The other side changed this letter after you opened it.' } }, { status: 409 })
      }),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Conditions'), 'Mine')
    hash = 'letter-2'
    comeBack()
    await screen.findByText('LETTER letter-2')
    await user.click(screen.getByRole('button', { name: 'Save draft' }))
    expect(await screen.findByText(/The other side changed this letter/)).toBeInTheDocument()
    expect(bodies[0]?.documentHash).toBe('letter-1')
    expect(screen.getByLabelText('Conditions')).toHaveValue('Mine')
    // They have now been told: saving again is a choice made with the new letter on screen.
    await user.click(screen.getByRole('button', { name: 'Save draft' }))
    await waitFor(() => expect(bodies[1]?.documentHash).toBe('letter-2'))
  })

  it('moves focus into the panel when accepting opens a letter', async () => {
    server.use(signedIn, settingsWith({ loiThresholds: { USD: 1 } }))
    renderApp('/studio/offers')
    const user = userEvent.setup()
    await user.click((await screen.findAllByRole('button', { name: 'Accept' }))[0]!)
    expect(screen.getByText(/non-binding except for exclusivity/)).toHaveFocus()
    expect(receivedOffers.length).toBeGreaterThan(0)
  })
})

describe('the deal timeline in a dispute', () => {
  it('keeps due diligence done once the agreements are signed', async () => {
    server.use(signedIn, http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'disputed', usesLoi: true, ddEndsAt: '2026-11-13T00:00:00Z' }) })))
    renderApp(`/deals/${dealId}`)
    const step = (await screen.findByText('Due diligence')).closest('li')!
    expect(step).toHaveTextContent('(done)')
  })
})

describe('buyer profile', () => {
  const profile = (extra: Record<string, unknown> = {}) => ({
    saved: true, offerCount: 0, buyerType: 'individual', companyName: 'Acme', about: '', budgetMinCents: null, budgetMaxCents: null, currency: 'USD', categories: [], businessModels: [],
    minMrrCents: null, maxMrrCents: null, acquisitionsCount: null, linkedinUrl: '', websiteUrl: '', completeness: 20, updatedAt: '2026-11-01T00:00:00Z',
    openToInvitations: true, proof: { status: 'none', tier: '', expiresAt: null, rejectionReason: '', pending: false }, ...extra,
  })

  it('says the profile was saved, and a change to the proof leaves unsaved text alone', async () => {
    let current = profile()
    server.use(
      signedIn,
      http.get('*/api/v1/me/buyer-profile', () => HttpResponse.json({ profile: current })),
      http.put('*/api/v1/me/buyer-profile', () => {
        current = profile({ completeness: 40, updatedAt: '2026-12-01T00:00:00Z' })
        return HttpResponse.json({ profile: current })
      }),
    )
    renderApp('/account/buyer-profile')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Save buyer profile' }))
    expect(await screen.findByText(/Saved\. Your profile is 40% complete/)).toBeInTheDocument()
    await user.type(screen.getByLabelText('About you as a buyer'), 'Not saved yet')
    // What an uploaded statement or a decision on one does to the loaded profile.
    current = { ...current, proof: { ...current.proof, status: 'pending', pending: true } }
    comeBack()
    await screen.findByText('Your statement is waiting for review.')
    expect(screen.getByLabelText('About you as a buyer')).toHaveValue('Not saved yet')
  })
})

describe('data-room question', () => {
  it('stays in the box when sending fails, and clears once sent', async () => {
    const room = { productId: '10000000-0000-4000-8000-000000000002', canAsk: true, ndaMode: 'none', hint: '', folders: [], questions: [], candidates: [] }
    let fail = true
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id/data-room', () => HttpResponse.json({ room })),
      http.post('*/api/v1/deals/:id/data-room/questions', () => (fail ? failing() : HttpResponse.json({ room }))),
    )
    renderApp(`/deals/${dealId}`)
    const user = userEvent.setup()
    const box = await screen.findByLabelText('Ask the seller')
    await user.type(box, 'Who hosts it?')
    await user.click(screen.getByRole('button', { name: 'Send question' }))
    expect(await screen.findByText('Something broke.')).toBeInTheDocument()
    expect(box).toHaveValue('Who hosts it?')
    fail = false
    await user.click(screen.getByRole('button', { name: 'Send question' }))
    await waitFor(() => expect(box).toHaveValue(''))
  })
})

describe('marketplace filters', () => {
  it('reads cents and never glues them on', () => {
    expect(parseDollars('1500.50')).toBe(1501)
    expect(parseDollars('$12,500')).toBe(12_500)
    expect(parseDollars('1500.')).toBe(1500)
    expect(parseDollars('abc')).toBeNull()
  })
  it('does not count the display currency as a filter', () => {
    expect(hasActiveFilters({ ...emptyFilters, currency: 'EUR' })).toBe(false)
    expect(hasActiveFilters({ ...emptyFilters, currency: 'EUR', maxPrice: 5 })).toBe(true)
  })
  it('saves the currency price limits were typed in', () => {
    const filters = { ...emptyFilters, currency: 'EUR', maxPrice: 50_000 }
    expect(toSavedQuery(filters)).toEqual({ maxPriceCents: 5_000_000, currency: 'EUR' })
    expect(fromSavedQuery(toSavedQuery(filters))).toEqual(filters)
    expect(toSavedQuery({ ...emptyFilters, currency: 'EUR' })).toEqual({})
  })
})

it('shows a fee rate to two decimals', () => {
  expect(percentFromBps(325)).toBe('3.25%')
  expect(percentFromBps(500)).toBe('5%')
})

it('only comes back to a path on this site', () => {
  expect(safeNext('/deals/1?x=1')).toBe('/deals/1?x=1')
  for (const bad of ['//evil.example', '/\\evil.example', 'https://evil.example', '', null]) expect(safeNext(bad)).toBeNull()
})

describe('updated terms', () => {
  const pending = http.get('*/api/v1/me/legal/pending', () => HttpResponse.json({
    pending: [{ id: '90000000-0000-4000-8000-000000000001', kind: 'terms', title: 'Terms of Service', version: 2, effectiveAt: '2026-11-01T00:00:00Z' }],
  }))
  it('can be read before they are accepted', async () => {
    server.use(signedIn, pending, http.get('*/api/v1/legal/:kind/:rest*', () => failing(404)))
    renderApp('/legal/terms/v/2')
    await screen.findByRole('heading', { name: /not found/i })
    await new Promise((r) => setTimeout(r, 100)) // long enough for the pending list to load
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })
  it('block everything else', async () => {
    server.use(signedIn, pending)
    renderApp('/watchlist')
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
  })
})

describe('an error that is not "not found"', () => {
  it.each([
    ['/sold/30000000-0000-4000-8000-000000000001'],
    ['/sold/stories/30000000-0000-4000-8000-000000000001'],
    ['/legal/terms'],
    ['/guides/how-to-value-a-saas'],
  ])('says so on %s', async (path) => {
    server.use(http.get('*/api/v1/*', ({ request }) => (/\/(sold|case-studies|legal|guides)/.test(request.url) ? failing() : undefined)))
    renderApp(path)
    expect(await screen.findByRole('heading', { name: "We couldn't load this page" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })
})

describe('your data', () => {
  it('opens the export an email linked to', async () => {
    const asked: string[] = []
    server.use(signedIn, http.get('*/api/v1/me/export/:id', ({ params }) => {
      asked.push(String(params.id))
      return HttpResponse.json({ status: 'running' }, { status: 202 })
    }))
    renderApp('/account/data?export=a0000000-0000-4000-8000-000000000001')
    expect(await screen.findByText(/Building your copy/)).toBeInTheDocument()
    await waitFor(() => expect(asked[0]).toBe('a0000000-0000-4000-8000-000000000001'))
  })

  it('still opens the link older emails carry', async () => {
    const asked: string[] = []
    server.use(signedIn, http.get('*/api/v1/me/export/:id', ({ params }) => {
      asked.push(String(params.id))
      return HttpResponse.json({ status: 'running' }, { status: 202 })
    }))
    renderApp('/account/export/a0000000-0000-4000-8000-000000000001')
    expect(await screen.findByText(/Building your copy/)).toBeInTheDocument()
    await waitFor(() => expect(asked[0]).toBe('a0000000-0000-4000-8000-000000000001'))
  })

  it('signs out once deletion is scheduled and still says when', async () => {
    server.use(signedIn, http.post('*/api/v1/me/delete', () => HttpResponse.json({ scheduledFor: '2027-01-05T10:00:00Z' })))
    renderApp('/account/data')
    const user = userEvent.setup()
    const form = await screen.findByRole('form', { name: 'Delete my account' })
    await user.type(within(form).getByLabelText('Password'), 'a-long-password')
    await user.type(screen.getByLabelText('Type DELETE to confirm'), 'DELETE')
    await user.click(screen.getByRole('button', { name: 'Schedule deletion' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(screen.getByText(/Your account will be deleted on/)).toHaveTextContent('2027')
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeInTheDocument()
  })
})

describe('referrals', () => {
  const summary = {
    code: 'abc', link: 'https://productexit.com/r/abc', signups: 1, listingsReferred: 1, closedDeals: 2, rewards: [],
    pendingCents: 1000, approvedCents: 0, paidCents: 0, taxFormOnFile: false, w9ThresholdCents: 60_000,
    totals: [{ currency: 'EUR', pendingCents: 0, approvedCents: 25_000, paidCents: 0 }, { currency: 'USD', pendingCents: 1000, approvedCents: 0, paidCents: 0 }],
    terms: { rewardBps: 0, holdDays: 30, exampleSaleCents: 1, rates: [] },
  }
  it('adds up each currency on its own', async () => {
    server.use(signedIn, http.get('*/api/v1/me/referrals', () => HttpResponse.json(summary)))
    renderApp('/account/referrals')
    expect(await screen.findByText('€250')).toBeInTheDocument()
    expect(screen.getByText('$10')).toBeInTheDocument()
  })
  it('does not claim a copy that failed', async () => {
    server.use(signedIn, http.get('*/api/v1/me/referrals', () => HttpResponse.json(summary)))
    renderApp('/account/referrals')
    const user = userEvent.setup()
    const button = await screen.findByRole('button', { name: 'Copy link' })
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'))
    await user.click(button)
    expect(await screen.findByText(/couldn’t copy/i)).toBeInTheDocument()
    expect(screen.queryByText('Copied')).not.toBeInTheDocument()
  })
})

describe('offers', () => {
  const mine = () => http.get('*/api/v1/me/offers', () =>
    HttpResponse.json({ offers: [{
      id: '50000000-0000-4000-8000-000000000001', assetType: 'web_app', listingId, productName: 'ShipLog', buyerName: 'Marcus R.', amountCents: 6_000_000, currency: 'USD',
      message: '', status: 'pending', createdAt: '2026-11-21T00:00:00Z', decidedAt: null, dealId: null, saleType: 'asset',
      ...thread('50000000-0000-4000-8000-000000000001', 6_000_000, { awaiting: 'buyer' }),
    }] }))

  it("does not quote the platform's fee on a counter, which the listing may not pay", async () => {
    server.use(signedIn, mine())
    renderApp('/deals')
    const fees = await screen.findByTestId('fee-summary')
    expect(fees).toHaveTextContent('Escrow.com fee')
    expect(fees).not.toHaveTextContent('success fee')
  })

  it("asks for the platform's own minimum inspection", async () => {
    server.use(signedIn, mine(), settingsWith({ minInspectionDays: 3 }))
    renderApp('/deals')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Counter back' }))
    expect(screen.getByLabelText(/Inspection period/)).toHaveAttribute('placeholder', '3–30')
  })

  it('shows a buyer the seller note they proposed', async () => {
    const note = {
      status: 'proposed', principalCents: 2_000_000, upfrontCents: 4_000_000, rateBps: 500, termMonths: 12, frequency: 'monthly', deferredFeeCents: 0,
      acceptedAt: '', acceptedName: '', buyerSignedAt: '', buyerSignedName: '', documentText: 'NOTE', documentHash: 'n1',
    }
    server.use(
      signedIn,
      http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal({ status: 'awaiting_signatures', fundedAt: null }) })),
      http.get('*/api/v1/deals/:id/structure', () => HttpResponse.json({
        saleType: 'asset', disclosure: null, sellerNote: note, installments: [], earnout: null, measurements: [], transitionPlan: null, supportSessions: [],
      })),
    )
    renderApp(`/deals/${dealId}`)
    expect(await screen.findByText(/You proposed \$20,000 over 12 months/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send a new offer' })).toBeInTheDocument()
  })
})

it('sends a visitor who reports a listing back to it after signing in', async () => {
  renderApp(`/listings/${listingId}`)
  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: 'Report this listing' }))
  expect(await screen.findByRole('link', { name: 'Create an account' })).toHaveAttribute('href', expect.stringContaining(encodeURIComponent('/listings/')))
  expect(listingDetail().id).toBe(listingId)
})

it('shows what an archived product sold for, not what was asked', async () => {
  const sold = { ...listedProduct(), salePriceCents: 5_250_000, saleCurrency: 'EUR', activeDealId: dealId }
  server.use(signedIn, http.get('*/api/v1/studio/archive/:id', () => HttpResponse.json({ product: sold })))
  renderApp('/studio/archive/10000000-0000-4000-8000-000000000002')
  const label = await screen.findByText('Sale price')
  expect(label.nextElementSibling).toHaveTextContent('€52,500')
})

describe('admin', () => {
  it('hides what only an admin may decide from support', async () => {
    const sender = { id: '00000000-0000-4000-8000-00000000d3e1', displayName: 'Marcus R.' }
    const report = {
      messageId: 'b0000000-0000-4000-8000-000000000001', conversationId: convA, listingName: 'ShipLog', sender, senderSuspended: false, sentAt: '2026-11-20T00:00:00Z', body: 'Buy now',
      removed: false, status: 'open', reports: [{ reporterName: 'Priya', reason: 'spam', details: '', createdAt: '2026-11-20T00:00:00Z' }], context: [],
    }
    const routes = [queues, http.get('*/api/v1/admin/message-reports', () => HttpResponse.json({ reports: [report] }))]
    server.use(asRole('support'), ...routes)
    const { unmount } = renderApp('/admin/reports')
    await screen.findByRole('article')
    expect(screen.queryByRole('button', { name: 'Dismiss' })).not.toBeInTheDocument()
    unmount()
    server.use(asRole('admin'))
    renderApp('/admin/reports')
    expect(await screen.findByRole('button', { name: 'Dismiss' })).toBeInTheDocument()
  })

  it('loads accounts past the first fifty', async () => {
    const user = (n: number) => ({
      id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`, email: `p${n}@example.com`, displayName: `Person ${n}`, platformRole: 'user',
      kycStatus: 'unverified', suspendedAt: null, suspensionReason: '', createdAt: '2026-11-01T00:00:00Z',
    })
    server.use(asRole('admin'), queues, http.get('*/api/v1/admin/users', ({ request }) => {
      const offset = Number(new URL(request.url).searchParams.get('offset') ?? 0)
      return HttpResponse.json({ users: Array.from({ length: offset === 0 ? 50 : 2 }, (_, i) => user(offset + i)), total: 52 })
    }))
    renderApp('/admin/users')
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Load more' }))
    expect(await screen.findByText('Person 51')).toBeInTheDocument()
    expect(screen.getByText('Person 0')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument()
  })

  it('cancels an assisted review after asking', async () => {
    let cancelled = 0
    vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true)
    server.use(asRole('admin'), queues,
      http.get('*/api/v1/admin/service-requests', () => HttpResponse.json({ items: [{
        id: 'b0000000-0000-4000-8000-000000000002', status: 'requested', assigneeId: null, sellerConsentedAt: null, createdAt: '2026-11-20T00:00:00Z',
        notes: '', buyerName: 'Marcus', assigneeName: '', dealNumber: 2041,
      }] })),
      http.post('*/api/v1/admin/service-requests/:id/cancel', () => { cancelled += 1; return new HttpResponse(null, { status: 204 }) }))
    renderApp('/admin/reviews')
    const user = userEvent.setup()
    const button = await screen.findByRole('button', { name: 'Cancel the review' })
    await user.click(button)
    expect(cancelled).toBe(0)
    await user.click(button)
    await waitFor(() => expect(cancelled).toBe(1))
  })

  it('does not wipe a stored secret when the field is typed in and emptied again', async () => {
    server.use(asRole('admin'), queues, http.get('*/api/v1/admin/integrations', () => HttpResponse.json({
      storageKeyDedicated: true,
      groups: [{ id: 'email', label: 'Email', help: '', settings: [
        { key: 'SMTP_PASSWORD', label: 'SMTP password', help: '', secret: true, set: true, source: 'database', value: '', hint: '…abcd', updatedAt: null },
      ] }],
    })))
    renderApp('/admin/integrations')
    const user = userEvent.setup()
    const field = await screen.findByLabelText(/SMTP password/)
    await user.type(field, 'x')
    expect(screen.getByRole('button', { name: 'Save Email' })).toBeEnabled()
    await user.clear(field)
    expect(screen.getByRole('button', { name: 'Save Email' })).toBeDisabled()
  })

  it('publishes a legal draft only once it is saved and confirmed', async () => {
    let published = 0
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true)
    const draft = {
      id: '90000000-0000-4000-8000-000000000009', kind: 'terms', title: 'Terms of Service', version: 2, body: 'Text', renderedBody: 'Text', draft: true,
      effectiveAt: '2027-02-01T00:00:00Z', publishedAt: null, requiresReacceptance: false, current: false,
    }
    server.use(asRole('admin'), queues,
      http.get('*/api/v1/admin/legal', () => HttpResponse.json({ documents: [draft] })),
      http.post('*/api/v1/admin/legal/:id/publish', () => { published += 1; return HttpResponse.json({ document: draft }) }))
    renderApp('/admin/legal')
    const user = userEvent.setup()
    const publish = await screen.findByRole('button', { name: 'Publish…' })
    await user.type(screen.getByLabelText('Text (Markdown)'), ' more')
    expect(publish).toBeDisabled()
    await user.type(screen.getByLabelText('Text (Markdown)'), '{Backspace}{Backspace}{Backspace}{Backspace}{Backspace}')
    expect(publish).toBeEnabled()
    await user.click(publish)
    expect(confirm).toHaveBeenCalledOnce()
    expect(published).toBe(0)
    await user.click(publish)
    await waitFor(() => expect(published).toBe(1))
  })

  it('keeps saying "Saved" after the identity threshold changes', async () => {
    let amountCents = 100_000
    server.use(asRole('admin'), queues,
      http.get('*/api/v1/admin/settings/identity-threshold', () => HttpResponse.json({ amountCents, currency: 'USD', label: '' })),
      http.put('*/api/v1/admin/settings/identity-threshold', () => { amountCents = 200_000; return HttpResponse.json({ amountCents, currency: 'USD', label: '' }) }),
      http.get('*/api/v1/admin/settings/channel-listings', () => HttpResponse.json({ enabled: false })))
    renderApp('/admin/settings')
    const user = userEvent.setup()
    const field = await screen.findByLabelText('Threshold (USD)')
    await user.clear(field)
    await user.type(field, '2000')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(screen.getAllByText(/^\$2,000(\.00)?$/).length).toBe(2))
    expect(screen.getByText('Saved.')).toBeInTheDocument()
  })
})

it('says so when the next page fails, and keeps the rows it has', async () => {
  server.use(http.get('*/api/v1/listings', ({ request }) =>
    new URL(request.url).searchParams.get('offset') === '0'
      ? HttpResponse.json({ listings: testListings, total: 99, limit: 24, offset: 0 })
      : failing()))
  renderApp('/c/finance')
  await userEvent.setup().click(await screen.findByRole('button', { name: 'Show more' }))
  expect(await screen.findByText('Something broke.')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'ShipLog' })).toBeInTheDocument()
})
