import { test as base, expect, type Browser, type Page } from '@playwright/test'

// Demo accounts from the dev seed. Password is DEMO_PASSWORD / E2E_PASSWORD.
export const SELLER_EMAIL = 'priya@productexit.invalid'
export const BUYER_EMAIL = 'marcus@productexit.invalid'
export const DEMO_PASSWORD = process.env.E2E_PASSWORD ?? 'productexit-demo'

export type AuthedPage = {
  page: Page
  token: string
  email: string
  displayName: string
}

type SessionBody = {
  accessToken?: string
  mfaRequired?: boolean
  user?: { displayName?: string }
}

// Signs in through the form on the page origin so the refresh cookie is
// first-party. The access token is only in the login response, so the helper
// keeps it for API setup.
async function login(browser: Browser, email: string, baseURL: string | undefined): Promise<AuthedPage> {
  const context = await browser.newContext({ baseURL })
  const page = await context.newPage()
  await page.goto('/login')
  const pending = page.waitForResponse(
    (res) => res.url().includes('/api/v1/auth/login') && res.request().method() === 'POST',
  )
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(DEMO_PASSWORD)
  await page.getByRole('button', { name: 'Log in' }).click()
  const res = await pending
  const raw = await res.text()
  expect(res.ok(), raw).toBeTruthy()
  const body = JSON.parse(raw) as SessionBody
  expect(body.mfaRequired, `${email} is asked for a second factor; money tests use the demo accounts without MFA`).toBeFalsy()
  if (!body.accessToken || !body.user?.displayName) {
    throw new Error(`login for ${email} did not return a session`)
  }
  await page.waitForURL((url) => !url.pathname.startsWith('/login'))
  return { page, token: body.accessToken, email, displayName: body.user.displayName }
}

type MoneyFixtures = {
  seller: AuthedPage
  buyer: AuthedPage
}

export const test = base.extend<MoneyFixtures>({
  seller: async ({ browser, baseURL }, run) => {
    const authed = await login(browser, SELLER_EMAIL, baseURL)
    await run(authed)
    await authed.page.context().close()
  },
  buyer: async ({ browser, baseURL }, run) => {
    const authed = await login(browser, BUYER_EMAIL, baseURL)
    await run(authed)
    await authed.page.context().close()
  },
})

export { expect }
