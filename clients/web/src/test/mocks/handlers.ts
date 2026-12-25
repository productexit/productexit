import { http, HttpResponse } from 'msw'
import { deal, listingDetail, receivedOffers, studioCards, studioListingRows, studioProduct } from './fixtures'

export const testUser = {
  id: '6f1c1d3e-0000-4000-8000-000000000001',
  email: 'seller@example.com',
  displayName: 'Test Seller',
  platformRole: 'user',
  kycStatus: 'unverified',
  createdAt: '2026-01-01T00:00:00Z',
  firstName: '',
  lastName: '',
  about: '',
  expertise: [] as string[],
  avatarUrl: '',
  backgroundCheckStatus: 'none',
  checkrInvitationUrl: '',
  checkrInvitationExpiresAt: null,
  identityError: '',
  identityVerifiedAt: null,
  emailVerified: true,
  residenceCountry: 'US',
  eligibilityAttestedAt: '2026-01-01T00:00:00Z',
}

export const testSession = {
  user: testUser,
  accessToken: 'test-access-token',
  accessTokenExpiresAt: '2099-01-01T00:00:00Z',
}

export const testListings = [
  {
    id: '20000000-0000-4000-8000-000000000001',

    path: '/listings/listing-20000000',
    name: 'ShipLog',
    logoUrl: '',
    tagline: 'Embeddable changelog and release-notes widget for SaaS teams.',
    category: 'developer_tools',
    assetType: 'web_app',
    channel: null,
    billingModel: 'subscription',
    stage: 'post_revenue',
    techStack: ['Next.js', 'Postgres'],
    listingType: 'fixed_price',
    auction: null,
    askingPriceCents: 6_400_000,
    currency: 'USD',
    publishedAt: '2026-11-17T00:00:00Z',
    ageMonths: 14,
    mrrCents: 214_000,
    payingCustomers: 186,
    traction: [],
    revenueVerified: true,
    codeScanPassed: true,
    domainUnverified: false,
    ndaRequired: false,
    earlyAccess: false,
    plan: 'basic',
    featured: false,
    status: 'published',
  },
  {
    id: '20000000-0000-4000-8000-000000000003',

    path: '/listings/listing-20000000',
    name: 'Queuebird',
    logoUrl: '',
    tagline: 'A clean dashboard for Node background jobs and retries.',
    category: 'developer_tools',
    assetType: 'web_app',
    channel: null,
    billingModel: 'usage_based',
    stage: 'pre_revenue',
    techStack: ['TypeScript', 'Redis'],
    listingType: 'auction',
    auction: { startingBidCents: 1_000_000, currentBidCents: 1_250_000, bidCount: 3, endsAt: '2099-01-01T00:00:00Z', reserveMet: false },
    askingPriceCents: 1_000_000,
    currency: 'USD',
    publishedAt: '2026-11-13T00:00:00Z',
    ageMonths: 6,
    mrrCents: null,
    payingCustomers: null,
    traction: [
      { label: 'Waitlist', value: 1200 },
      { label: 'Stars', value: 840 },
    ],
    revenueVerified: false,
    codeScanPassed: true,
    domainUnverified: false,
    ndaRequired: false,
    earlyAccess: false,
    plan: 'basic',
    featured: false,
    status: 'published',
  },
]

export const legalDocuments = [
  { kind: 'terms', title: 'Terms of Service', version: 3, effectiveAt: '2026-10-01T00:00:00Z' },
  { kind: 'privacy', title: 'Privacy Policy', version: 2, effectiveAt: '2026-10-01T00:00:00Z' },
  { kind: 'fees', title: 'Fees', version: 1, effectiveAt: '2026-01-01T00:00:00Z' },
  { kind: 'acceptable_use', title: 'Acceptable Use Policy', version: 1, effectiveAt: '2026-01-01T00:00:00Z' },
  { kind: 'cookies', title: 'Cookie Policy', version: 1, effectiveAt: '2026-01-01T00:00:00Z' },
]

export const testConsent = { version: 'test-consent-1', text: 'I agree to sign electronically.' }

/** The next background check is already paid for, so the start form shows. */
export const paidBackgroundCheck = {
  available: true,
  paymentRequired: true,
  paid: true,
  forSale: true,
  productKey: 'background_check',
  amountCents: 4900,
  currency: 'usd',
}

export const publicSettings = { successFeeBps: 500, auctionDurationsDays: [3, 5, 7, 10, 14, 30], loiThresholdCents: 5_000_000, loiThresholds: { USD: 5_000_000, EUR: 4_629_629, AUD: 7_638_888, CAD: 6_944_444, GBP: 0 }, earlyAccessHours: 48, freeSavedSearchLimit: 3, freeWatchlistLimit: 25, supportedCurrencies: ['USD', 'EUR', 'GBP', 'AUD', 'CAD'], fxRatesAsOf: '2026-11-24', waitlistMode: false, turnstileSiteKey: '', escrowFeePayer: 'buyer', publishRequiresKyc: false, listingReviewMode: 'off', backgroundChecks: true, stripeConnect: true, channelListingsEnabled: false }

export const handlers = [
  http.get('*/api/v1/me/background-check', () => HttpResponse.json(paidBackgroundCheck)),
  http.get('*/api/v1/esign-consent', () => HttpResponse.json(testConsent)),
  http.get('*/api/v1/legal', () => HttpResponse.json({ documents: legalDocuments })),
  http.get('*/api/v1/me/legal/pending', () => HttpResponse.json({ pending: [] })),
  http.get('*/api/v1/settings', () => HttpResponse.json(publicSettings)),
  http.get('*/api/v1/listings/featured', () => HttpResponse.json({ listings: [] })),
  http.get('*/api/v1/managed-sale/threshold', () => HttpResponse.json({ minCents: 25_000_000, minByCurrency: { USD: 25_000_000, EUR: 23_148_148, AUD: 0, CAD: 0, GBP: 0 } })),
  http.get('*/api/v1/deals/:id/structure', () =>
    HttpResponse.json({
      saleType: 'asset', disclosure: null, sellerNote: null, installments: [], earnout: null, measurements: [],
      transitionPlan: null, supportSessions: [],
    }),
  ),
  http.get('*/api/v1/deals/:id/dd-review', () => HttpResponse.json({ review: null })),
  http.get('*/api/v1/studio/products/:id/promotion', () =>
    HttpResponse.json({
      plan: 'basic',
      plans: [{ plan: 'basic', name: 'Basic', productKey: '', amountCents: 0, currency: 'usd', available: true, paid: true, feeBps: 500, homepageDays: 0, reviewCall: false }],
      boosts: [],
      featuredFrom: null,
      featuredUntil: null,
      homepageUntil: null,
      adminFeature: null,
    }),
  ),
  http.get('*/api/v1/studio/products/:id/boost', () =>
    HttpResponse.json({
      current: null,
      history: [],
      packages: [],
      eligibility: { eligible: false, reason: 'disabled', detail: 'disabled', message: "Boosts aren't on sale at the moment." },
    }),
  ),
  http.get('*/api/v1/listings/facets', () =>
    HttpResponse.json({ techStacks: [{ name: 'Next.js', count: 1 }, { name: 'Go', count: 1 }] }),
  ),
  http.get('*/api/v1/listings', ({ request }) => {
    const url = new URL(request.url)
    const stage = url.searchParams.get('stage')
    const q = url.searchParams.get('q')?.trim().toLowerCase() ?? ''
    let listings = stage ? testListings.filter((l) => l.stage === stage) : testListings
    if (q) {
      listings = listings.filter((l) =>
        [l.name, l.tagline, l.category.replace(/_/g, ' '), l.techStack.join(' ')].join(' ').toLowerCase().includes(q),
      )
    }
    return HttpResponse.json({ listings, total: listings.length, limit: 24, offset: 0 })
  }),
  // No session cookie by default.
  http.post('*/api/v1/auth/refresh', () =>
    HttpResponse.json({ error: { code: 'UNAUTHORIZED', message: 'No session.' } }, { status: 401 }),
  ),
  http.post('*/api/v1/auth/password-reset', () => HttpResponse.json({ status: 'accepted' }, { status: 202 })),
  http.post('*/api/v1/auth/login', async ({ request }) => {
    const body = (await request.json()) as { password: string }
    if (body.password !== 'correct-password') {
      return HttpResponse.json(
        { error: { code: 'UNAUTHORIZED', message: 'Invalid email or password.' } },
        { status: 401 },
      )
    }
    return HttpResponse.json(testSession)
  }),
  http.get('*/api/v1/me', () => HttpResponse.json({ user: testUser })),
  http.get('*/api/v1/me/settings', () =>
    HttpResponse.json({
      notifyOffers: true,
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
  ),
  http.get('*/api/v1/listings/:id', () => HttpResponse.json({ listing: listingDetail() })),
  http.get('*/api/v1/listings/:id/data-room', () =>
    HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Data room not found.' } }, { status: 404 }),
  ),
  http.get('*/api/v1/me/signed-documents', () => HttpResponse.json({ documents: [] })),
  http.get('*/api/v1/deals/:id/signed-documents', () => HttpResponse.json({ documents: [] })),
  http.get('*/api/v1/deals/:id/data-room', () =>
    HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Data room not found.' } }, { status: 404 }),
  ),
  http.get('*/api/v1/studio/products/:id/data-room', () =>
    HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Data room not found.' } }, { status: 404 }),
  ),
  http.get('*/api/v1/studio/products', () => HttpResponse.json({ products: studioCards })),
  http.get('*/api/v1/studio/products/:id', () => HttpResponse.json({ product: studioProduct() })),
  http.get('*/api/v1/studio/listings', () => HttpResponse.json({ listings: studioListingRows })),
  http.get('*/api/v1/studio/offers', () => HttpResponse.json({ offers: receivedOffers })),
  http.get('*/api/v1/studio/ndas', () => HttpResponse.json({ ndas: [] })),
  http.get('*/api/v1/deals/:id', () => HttpResponse.json({ deal: deal() })),
  http.get('*/api/v1/deals', () => HttpResponse.json({ deals: [] })),
  http.get('*/api/v1/me/offers', () => HttpResponse.json({ offers: [] })),
  http.get('*/api/v1/studio/products/:id/github', () =>
    HttpResponse.json({ configured: false, installations: [], available: [], repos: [], suggestedTechStack: [] })),
  http.get('*/api/v1/me/github', () => HttpResponse.json({ configured: false, identity: null })),
  http.get('*/api/v1/me/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
  http.get('*/api/v1/me/notifications', () => HttpResponse.json({ notifications: [], nextCursor: '' })),
  http.get('*/api/v1/me/conversations/unread', () => HttpResponse.json({ count: 0 })),
  http.post('*/api/v1/conversations/:id/read', () => new HttpResponse(null, { status: 204 })),
  http.get('*/api/v1/me/blocks', () => HttpResponse.json({ blocks: [] })),
  http.get('*/api/v1/me/conversations', () => HttpResponse.json({ conversations: [] })),
  http.get('*/api/v1/me/buyer-profile', () => HttpResponse.json({
    profile: {
      saved: false, buyerType: '', companyName: '', about: '', budgetMinCents: null, budgetMaxCents: null, currency: 'USD',
      categories: [], businessModels: [], minMrrCents: null, maxMrrCents: null, acquisitionsCount: null,
      linkedinUrl: '', websiteUrl: '', updatedAt: null, completeness: 100, offerCount: 1,
      proof: { status: 'none', tier: '', rejectionReason: '', expiresAt: null, pending: false },
    },
  })),
]

/** Start tests signed in (the refresh cookie "exists"). */
export const signedIn = http.post('*/api/v1/auth/refresh', () => HttpResponse.json(testSession))

/** The public settings with some values changed. */
export const settingsWith = (overrides: Record<string, unknown>) =>
  http.get('*/api/v1/settings', () => HttpResponse.json({ ...publicSettings, ...overrides }))
