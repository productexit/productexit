import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { signedIn, testSession } from './test/mocks/handlers'
import { server } from './test/mocks/server'
import { renderApp } from './test/render'

describe('App', () => {
  it('renders the homepage with a sample of what is for sale', async () => {
    renderApp('/')
    expect(await screen.findByRole('heading', { level: 1 })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'For sale now' })).toBeInTheDocument()
  })

  it('redirects anonymous users from the studio to login', async () => {
    renderApp('/studio')
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
  })

  it('shows an error for bad credentials', async () => {
    renderApp('/login')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'seller@example.com')
    await user.type(screen.getByLabelText('Password'), 'wrong')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid email or password.')
  })

  it('logs in and lands in the studio', async () => {
    renderApp('/login')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'seller@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-password')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Listings' })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Test Seller' })).toBeInTheDocument()
  })
})

describe('password reset', () => {
  it('links to the forgot-password page and confirms without revealing the account', async () => {
    renderApp('/login')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('link', { name: 'Forgot password?' }))
    await user.type(await screen.findByLabelText('Email'), 'anyone@example.com')
    await user.click(screen.getByRole('button', { name: 'Send reset link' }))
    expect(await screen.findByRole('status')).toHaveTextContent('If an account exists for that email')
  })

  it('sets a new password and sends the person to log in with a notice', async () => {
    const bodies: unknown[] = []
    server.use(
      http.post('*/api/v1/auth/password-reset/confirm', async ({ request }) => {
        bodies.push(await request.json())
        return new HttpResponse(null, { status: 204 })
      }),
    )
    renderApp('/reset-password?token=abc123')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('New password'), 'a-new-long-password')
    await user.type(screen.getByLabelText('Confirm new password'), 'a-different-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("The passwords don't match.")
    expect(bodies).toHaveLength(0)

    await user.clear(screen.getByLabelText('Confirm new password'))
    await user.type(screen.getByLabelText('Confirm new password'), 'a-new-long-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Password updated')
    expect(bodies).toEqual([{ token: 'abc123', password: 'a-new-long-password' }])
  })

  it('offers a new link when the token is rejected', async () => {
    server.use(
      http.post('*/api/v1/auth/password-reset/confirm', () =>
        HttpResponse.json({ error: { code: 'RESET_TOKEN_INVALID', message: 'bad' } }, { status: 400 }),
      ),
    )
    renderApp('/reset-password?token=old')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('New password'), 'a-new-long-password')
    await user.type(screen.getByLabelText('Confirm new password'), 'a-new-long-password')
    await user.click(screen.getByRole('button', { name: 'Update password' }))
    expect(await screen.findByRole('link', { name: 'Send me a new link' })).toBeInTheDocument()
  })
})

describe('email verification', () => {
  const unverified = { ...testSession, user: { ...testSession.user, emailVerified: false } }

  afterEach(() => sessionStorage.clear())

  it('confirms the address from the link when that account is signed in', async () => {
    const bodies: unknown[] = []
    server.use(
      signedIn,
      http.post('*/api/v1/auth/verify-email', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ status: 'verified' })
      }),
    )
    renderApp('/verify-email?token=tok123')
    expect(await screen.findByText(/Your email is confirmed/)).toBeInTheDocument()
    expect(bodies).toEqual([{ token: 'tok123' }])
  })

  it('does not confirm a link until the visitor signs in, then confirms after they do', async () => {
    const bodies: unknown[] = []
    server.use(
      http.post('*/api/v1/auth/verify-email', async ({ request }) => {
        bodies.push(await request.json())
        return HttpResponse.json({ status: 'verified' })
      }),
    )
    renderApp('/verify-email?token=tok123')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('link', { name: 'Sign in to confirm' }))
    expect(bodies).toHaveLength(0)
    await user.type(await screen.findByLabelText('Email'), 'seller@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-password')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByText(/Your email is confirmed/)).toBeInTheDocument()
    expect(bodies).toEqual([{ token: 'tok123' }])
  })

  it('refuses a link opened in a different account and keeps it for the right one', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/auth/verify-email', () =>
        HttpResponse.json(
          { error: { code: 'VERIFY_ACCOUNT_MISMATCH', message: 'Sign in to the account this link was sent to, then confirm again.' } },
          { status: 403 },
        ),
      ),
    )
    renderApp('/verify-email?token=tok123')
    expect(await screen.findByRole('alert')).toHaveTextContent('Sign in to the account this link was sent to')
    expect(screen.getByRole('button', { name: 'Sign out and switch account' })).toBeInTheDocument()
    expect(sessionStorage.getItem('productexit.verifyEmailToken')).toBe('tok123')
  })

  it('says so when the link is dead', async () => {
    server.use(
      signedIn,
      http.post('*/api/v1/auth/verify-email', () =>
        HttpResponse.json({ error: { code: 'VERIFY_TOKEN_INVALID', message: 'bad' } }, { status: 400 }),
      ),
    )
    renderApp('/verify-email?token=old')
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or has expired')
  })

  it('shows a dismissible banner with resend until the user is verified', async () => {
    server.use(http.post('*/api/v1/auth/refresh', () => HttpResponse.json(unverified)))
    let resent = 0
    server.use(
      http.post('*/api/v1/me/verify-email/resend', () => {
        resent++
        return HttpResponse.json({ status: 'accepted' }, { status: 202 })
      }),
    )
    renderApp('/')
    const user = userEvent.setup()
    const banner = await screen.findByRole('region', { name: 'Confirm your email' })
    await user.click(within(banner).getByRole('button', { name: 'Resend' }))
    expect(await within(banner).findByRole('status')).toHaveTextContent('Sent')
    expect(resent).toBe(1)
    await user.click(within(banner).getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByRole('region', { name: 'Confirm your email' })).not.toBeInTheDocument()
  })

  it('has no banner for a verified user', async () => {
    renderApp('/')
    await screen.findByRole('heading', { level: 1 })
    expect(screen.queryByRole('region', { name: 'Confirm your email' })).not.toBeInTheDocument()
  })

  it('explains EMAIL_NOT_VERIFIED in a dialog instead of failing silently', async () => {
    const gated = '*/api/v1/me/verify-email/resend'
    server.use(
      http.post('*/api/v1/auth/refresh', () => HttpResponse.json(unverified)),
      http.post(gated, () =>
        HttpResponse.json({ error: { code: 'EMAIL_NOT_VERIFIED', message: 'Confirm your email.' } }, { status: 403 }),
      ),
    )
    renderApp('/')
    const user = userEvent.setup()
    const banner = await screen.findByRole('region', { name: 'Confirm your email' })
    await user.click(within(banner).getByRole('button', { name: 'Resend' }))
    expect(await screen.findByRole('dialog', { name: 'Confirm your email first' })).toBeInTheDocument()
  })
})
