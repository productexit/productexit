import { test, expect, type Browser, type Page } from '@playwright/test'
import { api, record, requireOk, str } from './fixtures/api'
import { BUYER_EMAIL, DEMO_PASSWORD, SELLER_EMAIL } from './fixtures/auth'

// U-6: phone-width checks for the table- and sidebar-heavy seller pages.
// Needs the dev stack with demo data (make dev). Seeded ShipLog product and
// its deal are owned by the demo seller.
const PRODUCT_ID = '10000000-0000-4000-8000-000000000001'
const DEAL_ID = '30000000-0000-4000-8000-000000000001'
// Seeded Formwell: the demo seller's published fixed-price listing, no NDA.
const FORMWELL_PRODUCT_ID = '10000000-0000-4000-8000-000000000002'
const FORMWELL_LISTING_ID = '20000002-0000-4000-8000-000000000002'

type PhoneSession = { page: Page; token: string }

async function phoneLogin(browser: Browser, baseURL: string | undefined, email = SELLER_EMAIL): Promise<PhoneSession> {
  const context = await browser.newContext({
    baseURL,
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
    deviceScaleFactor: 3,
  })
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
  const token = str((JSON.parse(raw) as { accessToken?: string }).accessToken, `${email} access token`)
  await page.waitForURL((url) => !url.pathname.startsWith('/login'))
  return { page, token }
}

// Waits for the page to settle, then asserts nothing widens the document and
// every table sits inside a container that scrolls sideways on its own.
async function expectNoOverflow(page: Page): Promise<void> {
  await page.waitForLoadState('networkidle')
  const result = await page.evaluate(() => {
    const doc = document.documentElement
    const unwrapped: string[] = []
    for (const table of Array.from(document.querySelectorAll('table'))) {
      if (table.scrollWidth <= table.parentElement!.clientWidth + 1) continue
      let el: HTMLElement | null = table.parentElement
      let scrolls = false
      while (el && el !== document.body) {
        const ox = getComputedStyle(el).overflowX
        if (ox === 'auto' || ox === 'scroll') {
          scrolls = true
          break
        }
        el = el.parentElement
      }
      if (!scrolls) unwrapped.push(table.className || 'table')
    }
    return { scrollWidth: doc.scrollWidth, unwrapped }
  })
  // Compare with the configured viewport, not window.innerWidth: on a mobile
  // viewport, overflowing content widens the layout viewport (and innerWidth)
  // to fit, so the two would always match.
  // One pixel of slack: fractional column widths round scrollWidth up.
  const width = page.viewportSize()?.width ?? 0
  expect(result.scrollWidth, 'document is wider than the viewport').toBeLessThanOrEqual(width + 1)
  expect(result.unwrapped, 'wide tables must sit in an overflow-x container').toEqual([])
}

test.describe('@mobile phone layout', () => {
  // One sign-in for the file: login is rate limited per IP.
  test.describe.configure({ mode: 'serial' })
  let page: Page
  let sellerToken = ''

  test.beforeAll(async ({ browser, baseURL }) => {
    ;({ page, token: sellerToken } = await phoneLogin(browser, baseURL))
  })
  test.afterAll(async () => {
    await page.context().close()
  })

  test('studio listings page', async () => {
    await page.goto('/studio')
    await expect(page.getByRole('navigation', { name: 'Studio' })).toBeVisible()
    await expectNoOverflow(page)
    // The sidebar is a horizontal strip on a phone: every link can be scrolled to and used.
    await page.getByRole('navigation', { name: 'Studio' }).getByRole('link', { name: 'Offers' }).click()
    await expect(page).toHaveURL(/\/studio\/offers/)
    await expectNoOverflow(page)
  })

  test('studio listing page and data room manager', async () => {
    await page.goto(`/studio/listings/${PRODUCT_ID}`)
    await expect(page.getByRole('navigation', { name: 'Studio' })).toBeVisible()
    await expectNoOverflow(page)
    for (const tab of ['Data room', 'Analytics']) {
      await page.getByRole('tab', { name: tab, exact: true }).click()
      if (tab === 'Data room') await expect(page.getByRole('heading', { name: 'Folders' })).toBeVisible()
      await expectNoOverflow(page)
    }
  })

  test('deal room and its data room', async () => {
    await page.goto(`/deals/${DEAL_ID}`)
    await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
    await expectNoOverflow(page)
    // Main navigation on the public layout hides behind the menu button.
    await page.getByRole('button', { name: 'Open menu' }).click()
    await expect(page.locator('#site-menu')).toBeVisible()
  })

  // The buyer's view of a listing's data room: folder list, file rows and the
  // inline viewer. The seller shares one folder with the demo buyer through a
  // grant, with a long unbroken file name, and removes it afterwards.
  test('buyer listing data room', async ({ browser, baseURL }) => {
    const stamp = Date.now().toString(36)
    const base = `/api/v1/studio/products/${FORMWELL_PRODUCT_ID}/data-room`
    const created = await api(page, sellerToken, 'POST', `${base}/folders`, { name: `E2E mobile ${stamp}`, access: 'seller_only' })
    requireOk(created, 'create folder')
    const folders = record(record(created.body, 'response').room, 'room').folders as { id: string; name: string }[]
    const folderId = str(folders.find((f) => f.name === `E2E mobile ${stamp}`)?.id, 'folder id')
    const buyer = await phoneLogin(browser, baseURL, BUYER_EMAIL)
    try {
      const fileName = `monthly_recurring_revenue_by_plan_and_region_${stamp}_${'x'.repeat(40)}.csv`
      const upload = await page.request.post(`${base}/folders/${folderId}/files`, {
        headers: { Authorization: `Bearer ${sellerToken}` },
        multipart: {
          file: {
            name: fileName,
            mimeType: 'text/csv',
            buffer: Buffer.from(`month,plan,region,mrr_cents\n2026-10,pro,north-america-and-latin-america,${'1'.repeat(120)}\n`),
          },
        },
      })
      expect(upload.ok(), await upload.text()).toBeTruthy()
      const me = await api(buyer.page, buyer.token, 'GET', '/api/v1/me')
      requireOk(me, 'buyer profile')
      const buyerId = str(record(record(me.body, 'me').user, 'user').id, 'buyer id')
      requireOk(await api(page, sellerToken, 'PUT', `${base}/folders/${folderId}/grants`, { userId: buyerId }), 'grant folder')

      await buyer.page.goto(`/listings/${FORMWELL_LISTING_ID}`)
      await expect(buyer.page.getByRole('heading', { name: 'Data room' })).toBeVisible()
      await expectNoOverflow(buyer.page)

      const folderButton = buyer.page.getByRole('button', { name: `E2E mobile ${stamp}` })
      await folderButton.click()
      await expect(folderButton).toHaveAttribute('aria-current', 'true')
      await expect(buyer.page.getByText(fileName)).toBeVisible()
      await expectNoOverflow(buyer.page)

      const view = buyer.page.getByRole('button', { name: 'View', exact: true }).first()
      // The file row's buttons stay on screen beside a long name.
      await view.scrollIntoViewIfNeeded()
      const box = await view.boundingBox()
      expect(box, 'View button has no box').not.toBeNull()
      expect(box!.x + box!.width, 'View button is off the right edge').toBeLessThanOrEqual(page.viewportSize()?.width ?? 390)
      await view.click()
      await expect(buyer.page.locator('pre', { hasText: 'mrr_cents' })).toBeVisible()
      await expect(buyer.page.getByRole('button', { name: 'Hide', exact: true })).toBeVisible()
      await expectNoOverflow(buyer.page)
    } finally {
      await buyer.page.context().close()
      requireOk(await api(page, sellerToken, 'DELETE', `${base}/folders/${folderId}`), 'delete folder')
    }
  })
})
