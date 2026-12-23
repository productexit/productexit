import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { signedIn, testSession, testUser } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'

const version = (n: number, extra: Record<string, unknown> = {}) => ({
  id: `a0000000-0000-4000-8000-00000000000${n}`, version: n, effectiveAt: `2026-0${n}-01T00:00:00Z`,
  publishedAt: `2026-0${n}-01T00:00:00Z`, requiresReacceptance: false, ...extra,
})
const doc = (n: number, extra: Record<string, unknown> = {}) => ({
  ...version(n), kind: 'terms', title: 'Terms of Service', body: `# Terms\n\nVersion ${n} text.`,
  versions: [version(3), version(2), version(1)], current: n === 3, upcoming: null, ...extra,
})

beforeEach(() => localStorage.clear())

describe('legal pages', () => {
  it('shows the version in force with its history', async () => {
    server.use(http.get('*/api/v1/legal/:kind', () => HttpResponse.json({ document: doc(3) })))
    renderApp('/legal/terms')
    expect(await screen.findByRole('heading', { name: 'Terms' })).toBeInTheDocument()
    expect(screen.getByText(/Last updated/)).toHaveTextContent('version 3')
    const versions = within(screen.getByRole('navigation', { name: 'Earlier versions' }))
    expect(versions.getAllByRole('link')).toHaveLength(3)
    expect(versions.getAllByRole('link')[2]).toHaveAttribute('href', '/legal/terms/v/1')
  })

  it('renders the tables a policy uses, such as its retention schedule', async () => {
    server.use(http.get('*/api/v1/legal/:kind', () =>
      HttpResponse.json({ document: doc(3, { body: '# Privacy\n\n| Data | How long |\n|---|---|\n| Notifications | 90 days |' }) })))
    renderApp('/legal/privacy')
    const table = await screen.findByRole('table')
    expect(within(table).getByRole('columnheader', { name: 'How long' })).toBeInTheDocument()
    expect(within(table).getByRole('cell', { name: '90 days' })).toBeInTheDocument()
  })

  it('says so when it is an earlier version, and announces an upcoming one', async () => {
    server.use(
      http.get('*/api/v1/legal/:kind/versions/:v', () => HttpResponse.json({ document: doc(2, { upcoming: version(4) }) })),
    )
    renderApp('/legal/terms/v/2')
    expect(await screen.findByText(/This is version 2, not the one in force/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Read the current version' })).toHaveAttribute('href', '/legal/terms')
    expect(screen.getByText(/Version 4 takes effect/)).toBeInTheDocument()
  })

  it('links every document from the footer and redirects the old addresses', async () => {
    server.use(http.get('*/api/v1/legal/:kind', () => HttpResponse.json({ document: doc(3) })))
    renderApp('/terms')
    expect(await screen.findByRole('heading', { name: 'Terms' })).toBeInTheDocument()
    const footer = screen.getByRole('contentinfo')
    for (const [name, href] of [['Terms', '/legal/terms'], ['Privacy', '/legal/privacy'], ['Fees', '/legal/fees'], ['Acceptable use', '/legal/acceptable-use'], ['Cookies', '/legal/cookies']]) {
      expect(within(footer).getByRole('link', { name })).toHaveAttribute('href', href)
    }
  })

  it('treats an unknown document as not found', async () => {
    renderApp('/legal/nonsense')
    expect(await screen.findByText('Page not found')).toBeInTheDocument()
  })
})

describe('consent', () => {
  it('sends the current versions with signup, and needs the box ticked', async () => {
    let body: unknown
    server.use(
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
    await screen.findByRole('button', { name: 'Create account' })
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(body).toBeUndefined()
    await user.click(screen.getByRole('checkbox', { name: /I agree to the/ }))
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(body).toBeUndefined()
    await user.selectOptions(screen.getByLabelText('Country of residence'), 'US')
    await user.click(screen.getByRole('checkbox', { name: /18 years old/ }))
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    await waitFor(() => expect(body).toMatchObject({
      acceptedTermsVersion: 3, acceptedPrivacyVersion: 2, country: 'US', eligibilityAttested: true,
    }))
  })

  it('blocks a signed-in user until they accept updated terms', async () => {
    const accepted: unknown[] = []
    let pending = [{ id: 'b0000000-0000-4000-8000-000000000004', kind: 'terms', title: 'Terms of Service', version: 4, effectiveAt: '2026-11-01T00:00:00Z' }]
    server.use(
      signedIn,
      http.get('*/api/v1/me/legal/pending', () => HttpResponse.json({ pending })),
      http.post('*/api/v1/me/legal/accept', async ({ request }) => {
        accepted.push(await request.json())
        pending = []
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/')
    const dialog = await screen.findByRole('alertdialog', { name: "We've updated our terms" })
    expect(within(dialog).getByRole('link', { name: /Terms of Service \(version 4\)/ })).toHaveAttribute('href', '/legal/terms/v/4')
    await userEvent.setup().click(within(dialog).getByRole('button', { name: 'I agree' }))
    await waitFor(() => expect(accepted).toEqual([{ documentIds: ['b0000000-0000-4000-8000-000000000004'] }]))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })

  it('opens the same notice when the API refuses an action until terms are accepted', async () => {
    let pending: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/legal/pending', () => HttpResponse.json({ pending })),
      http.get('*/api/v1/me/notifications/unread-count', () => HttpResponse.json({ count: 1 })),
      http.get('*/api/v1/me/notifications', () => {
        // Terms changed while the page was open.
        pending = [{ id: 'b0000000-0000-4000-8000-000000000004', kind: 'privacy', title: 'Privacy Policy', version: 3, effectiveAt: '2026-11-01T00:00:00Z' }]
        return HttpResponse.json({ error: { code: 'TERMS_REACCEPTANCE_REQUIRED', message: 'Accept the updated terms.' } }, { status: 403 })
      }),
    )
    renderApp('/')
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Notifications, 1 unread' }))
    expect(await screen.findByRole('alertdialog', { name: "We've updated our terms" })).toBeInTheDocument()
  })

  it('shows a cookie notice once, with no consent wall', async () => {
    renderApp('/')
    const notice = await screen.findByRole('region', { name: 'Cookies' })
    expect(within(notice).getByRole('link', { name: 'Cookie policy' })).toHaveAttribute('href', '/legal/cookies')
    await userEvent.setup().click(within(notice).getByRole('button', { name: 'Got it' }))
    expect(screen.queryByRole('region', { name: 'Cookies' })).not.toBeInTheDocument()
  })

  it('labels unverified figures and shows the disclaimer on a listing', async () => {
    renderApp('/listings/20000000-0000-4000-8000-000000000001')
    expect(await screen.findByText(/Figures are provided by the seller/)).toBeInTheDocument()
    expect(screen.getAllByText('Self-reported').length).toBeGreaterThan(0)
    expect(testUser.id).toBeTruthy()
  })
})

describe('admin legal editor', () => {
  it('saves a draft, previews it, and publishes it', async () => {
    const calls: string[] = []
    const base = { ...version(3), kind: 'terms', title: 'Terms of Service', body: 'Live text', renderedBody: 'Live text', draft: false }
    const draft = { ...version(4, { publishedAt: null, requiresReacceptance: true, effectiveAt: '2026-12-20T00:00:00Z' }), kind: 'terms', title: 'Terms of Service', body: 'Draft text', renderedBody: 'Draft text', draft: true }
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json({ ...testSession, user: { ...testUser, platformRole: 'admin' } })),
      http.get('*/api/v1/admin/queues', () => HttpResponse.json({ pendingReview: 0, openFlags: 0, openDisputes: 0, openReports: 0, openReviewReports: 0, boostsToReview: 0, boostsNeedRefund: 0 })),
      http.get('*/api/v1/admin/legal', () => HttpResponse.json({ documents: [draft, base] })),
      http.put('*/api/v1/admin/legal', async ({ request }) => {
        calls.push(`save:${JSON.stringify(await request.json())}`.slice(0, 60))
        return HttpResponse.json({ document: draft })
      }),
      http.post('*/api/v1/admin/legal/:id/publish', () => {
        calls.push('publish')
        return HttpResponse.json({ document: { ...draft, draft: false } })
      }),
    )
    renderApp('/admin/legal')
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Draft of version 4' })).toBeInTheDocument()
    expect(screen.getByLabelText(/Text \(Markdown\)/)).toHaveValue('Draft text')
    await user.click(screen.getByRole('button', { name: 'Preview' }))
    expect(within(screen.getByLabelText('Preview')).getByText('Draft text')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Save draft' }))
    await waitFor(() => expect(calls[0]).toContain('save:{"kind":"terms","body":"Draft text"'))
    // Publishing waits for the save, and asks first.
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    const publish = screen.getByRole('button', { name: 'Publish…' })
    await waitFor(() => expect(publish).toBeEnabled())
    await user.click(publish)
    await waitFor(() => expect(calls).toContain('publish'))
    confirm.mockRestore()
  })
})
