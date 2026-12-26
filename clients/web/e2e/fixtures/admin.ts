import { createHmac } from 'node:crypto'
import { expect, type Browser, type Page } from '@playwright/test'
import { api, record, requireOk, str } from './api'
import { prepareA11yAdmin } from './db'

// The a11y scan's own admin. Demo accounts stay without two-factor (the money
// tests sign in as them), so the admin portal is scanned with this account.
export const A11Y_ADMIN_EMAIL = 'a11y-admin@productexit.invalid'
const A11Y_ADMIN_PASSWORD = 'productexit-a11y-admin-pw'

// RFC 6238 TOTP (SHA-1, 6 digits, 30 s), matching service/mfa.go.
export function totp(secret: string, at = Date.now()): string {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const ch of secret.replace(/=+$/, '').toUpperCase()) {
    const v = alphabet.indexOf(ch)
    if (v < 0) throw new Error('secret is not base32')
    bits += v.toString(2).padStart(5, '0')
  }
  const bytes = Buffer.alloc(Math.floor(bits.length / 8))
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(bits.slice(i * 8, i * 8 + 8), 2)
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)))
  const mac = createHmac('sha1', bytes).update(counter).digest()
  const offset = mac[mac.length - 1]! & 0x0f
  const code = (mac.readUInt32BE(offset) & 0x7fffffff) % 1_000_000
  return code.toString().padStart(6, '0')
}

type Session = { accessToken?: string; mfaRequired?: boolean }

async function signUp(page: Page): Promise<string> {
  await page.goto('/signup')
  await page.getByLabel('Display name').fill('A11y Admin')
  await page.getByLabel('Email').fill(A11Y_ADMIN_EMAIL)
  await page.getByLabel('Password').fill(A11Y_ADMIN_PASSWORD)
  await page.getByLabel('Country of residence').selectOption('US')
  await page.getByRole('checkbox', { name: /at least 18 years old/ }).check()
  await page.getByRole('checkbox', { name: /I agree to the/ }).check()
  const pending = page.waitForResponse(
    (res) => res.url().includes('/api/v1/auth/signup') && res.request().method() === 'POST',
  )
  await page.getByRole('button', { name: 'Create account' }).click()
  const res = await pending
  const raw = await res.text()
  expect(res.ok(), raw).toBeTruthy()
  await page.waitForURL((url) => !url.pathname.startsWith('/signup'))
  return str((JSON.parse(raw) as Session).accessToken, 'signup access token')
}

// Signs the dedicated admin in (creating it on the first run), resets its
// two-factor in the dev database and enrols a fresh TOTP secret, because the
// API refuses admin routes until two-factor is on (MFA_REQUIRED). Needs
// `make dev` (database access, SKIP_EMAIL_VERIFICATION, no Turnstile).
export async function adminPage(browser: Browser, baseURL: string | undefined): Promise<Page> {
  prepareA11yAdmin(A11Y_ADMIN_EMAIL)
  const context = await browser.newContext({ baseURL })
  const page = await context.newPage()

  // page.request shares the context's cookies, so the refresh cookie set here
  // signs the SPA in on the next navigation.
  const login = await page.request.post('/api/v1/auth/login', {
    data: { email: A11Y_ADMIN_EMAIL, password: A11Y_ADMIN_PASSWORD },
  })
  let token: string
  if (login.ok()) {
    const body = (await login.json()) as Session
    expect(body.mfaRequired, 'two-factor was not reset for the a11y admin').toBeFalsy()
    token = str(body.accessToken, 'login access token')
  } else {
    expect(login.status(), await login.text()).toBe(401)
    token = await signUp(page)
    prepareA11yAdmin(A11Y_ADMIN_EMAIL)
  }

  const setup = await api(page, token, 'POST', '/api/v1/me/mfa/setup', { password: A11Y_ADMIN_PASSWORD })
  requireOk(setup, 'mfa setup')
  const secret = str(record(setup.body, 'mfa setup').secret, 'mfa secret')
  requireOk(await api(page, token, 'POST', '/api/v1/me/mfa/confirm', { code: totp(secret) }), 'mfa confirm')
  return page
}
