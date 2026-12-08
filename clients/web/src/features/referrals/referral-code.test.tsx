import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { testSession } from '../../test/mocks/handlers'
import { server } from '../../test/mocks/server'
import { renderApp } from '../../test/render'
import { captureReferralCode, clearReferralCode, normaliseReferralCode, readReferralCode } from './referral-code'

async function fillSignup() {
  const user = userEvent.setup()
  await user.type(await screen.findByLabelText('Display name'), 'Ada')
  await user.type(screen.getByLabelText('Email'), 'ada@example.com')
  await user.type(screen.getByLabelText('Password'), 'correct-horse-battery')
  await user.selectOptions(screen.getByLabelText('Country of residence'), 'US')
  await user.click(screen.getByRole('checkbox', { name: /18 years old/ }))
  await user.click(screen.getByRole('checkbox', { name: /I agree to the/ }))
  await waitFor(() => expect(screen.getByRole('button', { name: 'Create account' })).toBeEnabled())
  await user.click(screen.getByRole('button', { name: 'Create account' }))
}

describe('referral code', () => {
  afterEach(() => clearReferralCode())

  it('accepts only the server-side shape', () => {
    expect(normaliseReferralCode(' AbCd1234 ')).toBe('AbCd1234')
    expect(normaliseReferralCode('AbCd-234')).toBe('')
    expect(normaliseReferralCode('AbCd12345')).toBe('')
    expect(normaliseReferralCode(null)).toBe('')
  })

  it('keeps the code for the tab and prefers a new one from the URL', () => {
    expect(captureReferralCode(new URLSearchParams('referral=AbCd1234'))).toBe('AbCd1234')
    expect(captureReferralCode(new URLSearchParams(''))).toBe('AbCd1234')
    expect(captureReferralCode(new URLSearchParams('referral=bad'))).toBe('AbCd1234')
    expect(captureReferralCode(new URLSearchParams('referral=ZZzz9999'))).toBe('ZZzz9999')
  })

  it('sends the code with signup, without a cookie, and clears it afterwards', async () => {
    let body: unknown
    server.use(
      http.post('*/api/v1/auth/signup', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json(testSession, { status: 201 })
      }),
    )
    renderApp('/signup?referral=AbCd1234')
    await fillSignup()
    await waitFor(() => expect(body).toMatchObject({ referralCode: 'AbCd1234', email: 'ada@example.com' }))
    expect(document.cookie).not.toContain('ref')
    await waitFor(() => expect(readReferralCode()).toBe(''))
  })

  it('remembers the code after a detour away from the signup page', async () => {
    captureReferralCode(new URLSearchParams('referral=AbCd1234'))
    let body: unknown
    server.use(
      http.post('*/api/v1/auth/signup', async ({ request }) => {
        body = await request.json()
        return HttpResponse.json(testSession, { status: 201 })
      }),
    )
    renderApp('/signup?next=/valuation')
    await fillSignup()
    await waitFor(() => expect(body).toMatchObject({ referralCode: 'AbCd1234' }))
  })

  it('sends no code when there is none', async () => {
    let body: Record<string, unknown> = {}
    server.use(
      http.post('*/api/v1/auth/signup', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>
        return HttpResponse.json(testSession, { status: 201 })
      }),
    )
    renderApp('/signup')
    await fillSignup()
    await waitFor(() => expect(body.email).toBe('ada@example.com'))
    expect(body).not.toHaveProperty('referralCode')
  })
})
