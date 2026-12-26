import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { signedIn, testSession } from '../test/mocks/handlers'
import { server } from '../test/mocks/server'
import { renderApp } from '../test/render'

const codes = Array.from({ length: 10 }, (_, i) => `ABCDE-${String(i).padStart(5, 'F')}`)

describe('security settings', () => {
  it('turns two-factor on and shows the recovery codes once', async () => {
    let enabled = false
    server.use(
      signedIn,
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({ enabled, recoveryCodesLeft: enabled ? 10 : 0, stepUpFresh: false, adminMustEnableMfa: false, enabledAt: null }),
      ),
      http.post('*/api/v1/me/mfa/setup', async ({ request }) => {
        expect(await request.json()).toEqual({ password: 'my password' })
        return HttpResponse.json({ secret: 'JBSWY3DPEHPK3PXP', otpauthUrl: 'otpauth://totp/x', qrPngBase64: 'iVBORw0KGgo=', issuer: 'Product Exit', accountName: 'a@b.c' })
      }),
      http.post('*/api/v1/me/mfa/confirm', async ({ request }) => {
        const body = (await request.json()) as { code: string }
        if (body.code !== '123456') return HttpResponse.json({ error: { code: 'MFA_INVALID_CODE', message: 'That code didn’t match.' } }, { status: 400 })
        enabled = true
        return HttpResponse.json({ recoveryCodes: codes })
      }),
    )
    renderApp('/account/security')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Password'), 'my password')
    await user.click(screen.getByRole('button', { name: 'Turn on two-factor' }))
    expect(await screen.findByAltText('QR code for your authenticator app')).toBeInTheDocument()
    expect(screen.getByText('JBSWY3DPEHPK3PXP')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Code from your app'), '123456')
    await user.click(screen.getByRole('button', { name: 'Confirm and turn on' }))
    const region = await screen.findByRole('region', { name: 'Recovery codes' })
    expect(region).toHaveTextContent(codes[0] ?? '')
    await user.click(screen.getByRole('button', { name: "I've saved them" }))
    await waitFor(() => expect(screen.getByText('Two-factor is on')).toBeInTheDocument())
    expect(screen.getByText(/10 recovery codes left/)).toBeInTheDocument()
  })

  it('keeps two-factor setup closed until the email is confirmed', async () => {
    server.use(
      http.post('*/api/v1/auth/refresh', () =>
        HttpResponse.json({ ...testSession, user: { ...testSession.user, emailVerified: false } }),
      ),
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({ enabled: false, recoveryCodesLeft: 0, stepUpFresh: false, adminMustEnableMfa: false }),
      ),
    )
    renderApp('/account/security')
    expect(await screen.findByText('Confirm your email before turning on two-factor authentication.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Turn on two-factor' })).toBeDisabled()
  })
})

describe('data export', () => {
  it('sends the password with the request', async () => {
    const sent: unknown[] = []
    server.use(
      signedIn,
      http.get('*/api/v1/me/signed-documents', () => HttpResponse.json({ documents: [] })),
      http.post('*/api/v1/me/export', async ({ request }) => {
        sent.push(await request.json())
        return HttpResponse.json({ error: { code: 'VALIDATION_FAILED', message: 'Your password is wrong.' } }, { status: 400 })
      }),
    )
    renderApp('/account/data')
    const form = await screen.findByRole('form', { name: 'Download a copy' })
    const user = userEvent.setup()
    await user.type(within(form).getByLabelText('Password'), 'my password')
    await user.click(within(form).getByRole('button', { name: 'Request my data' }))
    expect(await screen.findByText('Your password is wrong.')).toBeInTheDocument()
    expect(sent).toEqual([{ password: 'my password' }])
  })
})

describe('referrals', () => {
  it('shows the referral link, the counts and what is owed', async () => {
    server.use(
      signedIn,
      http.get('*/api/v1/me/referrals', () =>
        HttpResponse.json({
          code: 'Ab3dEf7g',
          link: 'https://productexit.test/r/Ab3dEf7g',
          signups: 3,
          listingsReferred: 2,
          closedDeals: 1,
          rewards: [
            {
              id: '30000000-0000-4000-8000-000000000001',
              dealNumber: 2042,
              amountCents: 12_500,
              currency: 'USD',
              status: 'approved',
              availableAt: '2026-12-01T00:00:00Z',
              paidAt: null,
              payoutReference: '',
              createdAt: '2026-11-01T00:00:00Z',
            },
          ],
          pendingCents: 0,
          approvedCents: 12_500,
          paidCents: 0,
          taxFormOnFile: false,
          w9ThresholdCents: 60_000,
          terms: {
            rewardBps: 2000,
            holdDays: 14,
            exampleSaleCents: 10_000_000,
            rates: [
              { plan: 'basic', feeBps: 150, exampleFeeCents: 150_000, exampleRewardCents: 30_000, exampleKeptCents: 120_000 },
            ],
          },
        }),
      ),
    )
    renderApp('/account/referrals')
    expect(await screen.findByText('https://productexit.test/r/Ab3dEf7g')).toBeInTheDocument()
    expect(screen.getByText('Approved, awaiting payout')).toBeInTheDocument()
    expect(screen.getByText('SLB-2042')).toBeInTheDocument()
    expect(screen.getByText('No W-9 on file yet.')).toBeInTheDocument()
    const table = screen.getByRole('table', { name: /success fee split/i })
    expect(within(table).getByRole('rowheader', { name: 'Every listing' })).toBeInTheDocument()
    expect(within(table).getByText('1.5% of the sale')).toBeInTheDocument()
    expect(within(table).getByText('1.2% of the sale')).toBeInTheDocument()
    expect(within(table).getByText('0.3% of the sale')).toBeInTheDocument()
    expect(within(table).getByText('$300 on $100,000')).toBeInTheDocument()
  })
})

describe('login with two-factor', () => {
  it('asks for the authenticator code instead of signing in', async () => {
    server.use(
      http.post('*/api/v1/auth/login', () =>
        HttpResponse.json({ mfaRequired: true, mfaToken: 'challenge-token', mfaExpiresAt: '2026-11-24T12:05:00Z' }),
      ),
    )
    renderApp('/login')
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Email'), 'someone@example.com')
    await user.type(screen.getByLabelText('Password'), 'a-long-password')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('heading', { name: 'Two-factor check' })).toBeInTheDocument()
    expect(screen.getByLabelText('Authenticator code')).toBeInTheDocument()
  })
})
