// Fixture API responses for the listing, studio and deal-room tests.

export const listingId = '20000000-0000-4000-8000-000000000001'
export const dealId = '30000000-0000-4000-8000-000000000001'
export const productId = '10000000-0000-4000-8000-000000000013'

const months = ['2025-12-01', '2026-01-01', '2026-02-01', '2026-03-01', '2026-04-01', '2026-05-01',
  '2026-06-01', '2026-07-01', '2026-08-01', '2026-09-01', '2026-10-01', '2026-11-01']
const mrr = [62000, 71000, 79000, 88000, 100000, 110000, 130000, 140000, 160000, 180000, 200000, 214000]

export function listingDetail(viewer: unknown = null, overrides: Record<string, unknown> = {}) {
  return {
    id: listingId,
    path: '/listings/shiplog-20000000',
    status: 'published',
    name: 'ShipLog',
    logoUrl: '', images: [], video: null, socials: [], links: [],
    tagline: 'Embeddable changelog and release-notes SaaS for product teams.',
    description: 'ShipLog lets product teams publish release notes once.',
    saleReason: "It's outgrown the evenings I can give it.",
    category: 'developer_tools',
    billingModel: 'subscription',
    stage: 'post_revenue',
    techStack: ['Next.js', 'Postgres'],
    listingType: 'fixed_price',
    auction: null,
    askingPriceCents: 6_400_000, saleTypesAccepted: ['asset'],
    currency: 'USD',
    publishedAt: '2026-11-17T00:00:00Z',
    ageMonths: 14,
    metrics: {
      mrrCents: 214_000,
      trailingRevenueCents: 1_534_000,
      payingCustomers: 186,
      churnBps: 310,
      nrrBps: 10_400,
      monthlyCostsCents: 5_900,
      revenueSource: 'stripe',
      revenueSyncedAt: '2026-11-23T10:00:00Z',
      revenueVerifiedUntil: null,
    },
    mrrHistory: months.map((period, i) => ({
      period, mrrCents: mrr[i], verified: true, revenueCents: mrr[i],
      newMrrCents: 20_000, expansionMrrCents: 5_000, contractionMrrCents: 2_000, churnedMrrCents: 6_000,
    })),
    mrrCaveats: [{ source: 'stripe', codes: ['rebuilt_from_current_subscriptions'], note: '' }],
    saasMetrics: [
      { key: 'gross_churn', unit: 'bps', value: 270, source: 'verified', na: false },
      { key: 'nrr', unit: 'bps', value: 11_200, source: 'verified', na: false },
      { key: 'arpu', unit: 'cents', value: 1_150, source: 'verified', na: false },
      { key: 'ltv', unit: 'cents', value: 0, source: 'partial', na: true },
    ],
    traction: [],
    verifications: [
      { kind: 'revenue', status: 'passed', detail: 'Read-only Stripe connection', verifiedAt: '2026-11-23T10:00:00Z' },
      { kind: 'code_scan', status: 'passed', detail: 'No secrets in history, licenses OK', verifiedAt: '2026-11-18T10:00:00Z' },
    ],
    inclusions: ['Full source code (GitHub repo + history)', 'shiplog.app domain and DNS'],
    tech: {
      commitCount: 1940,
      testCoverageBps: 7100,
      codeScanPassed: true,
      languages: [
        { name: 'TypeScript', shareBps: 8200 },
        { name: 'CSS', shareBps: 1100 },
        { name: 'SQL', shareBps: 700 },
      ],
      services: [
        { layer: 'App', service: 'Next.js 14 on Vercel', transfersAs: 'Project transfer', monthlyCostCents: 2000, costNote: '' },
        { layer: 'Payments', service: 'Stripe Billing', transfersAs: 'Account ownership transfer', monthlyCostCents: null, costNote: '% of volume' },
      ],
    },
    seller: {
      id: '00000000-0000-4000-8000-00000000d3e0',
      displayName: 'Priya N.',
      headline: 'Full-stack engineer',
      memberSince: '2025-03-01T00:00:00Z',
      productsSold: 2,
      identityVerified: true,
      backgroundClear: false,
      avatarUrl: '',
      ratingAverage: 4.8,
      ratingCount: 5,
    },
    supportDays: 30,
    nonCompeteMonths: 12,
    inspectionDays: 7,
    viewer: viewer && typeof viewer === 'object' ? { watching: false, ...viewer } : viewer,
    nda: null,
    buyerRequirements: { requireIdentity: false, requireProofOfFunds: false, proofTier: '' },
    underLoi: false,
    earlyAccessUntil: null,
    plan: 'basic',
    proViewer: false,
    domainUnverified: false,
    ...overrides,
  }
}

/** ShipLog as a live auction: $50k start, $61k high bid from 3 bids, reserve not met. */
export function auctionListing(viewer: unknown = null, auction: Record<string, unknown> = {}) {
  return listingDetail(viewer, {
    listingType: 'auction',
    askingPriceCents: 5_000_000, saleTypesAccepted: ['asset'],
    auction: {
      startingBidCents: 5_000_000, currentBidCents: 6_100_000, bidCount: 3, endsAt: '2099-01-01T00:00:00Z', reserveMet: false,
      open: true, minNextBidCents: 6_222_000, viewerStatus: 'none',
      bids: [
        { alias: 'Bidder 2', amountCents: 6_100_000, createdAt: '2026-11-22T10:00:00Z', isViewer: false },
        { alias: 'Bidder 1', amountCents: 5_500_000, createdAt: '2026-11-21T10:00:00Z', isViewer: false },
        { alias: 'Bidder 2', amountCents: 5_000_000, createdAt: '2026-11-20T10:00:00Z', isViewer: false },
      ],
      ...auction,
    },
  })
}

export const readiness = (doneKeys: string[]) =>
  ['connect_repo', 'code_scan', 'verify_revenue', 'verify_domain', 'runbook', 'accounts', 'listing_copy', 'asking_price', 'handover_terms'].map(
    (key) => ({ key, done: doneKeys.includes(key), detail: `${key} detail`, optional: false }),
  )

export const studioCards = [
  {
    id: '10000000-0000-4000-8000-000000000011', name: 'Tidepool', tagline: 'Hosted feature flags for small teams.', stage: 'building',
    column: 'building', readyCount: 0, readyTotal: 6, commitCount: 212, mrrCents: null, payingCustomers: null, traction: null,
    listingStatus: null, listingType: null, askingPriceCents: null, currentBidCents: null, bidCount: 0, endsAt: null, pendingOffers: 0, traffic: null, activeDealId: null, deleteBlockedReason: '',
  },
  {
    id: productId, name: 'Snapcron', tagline: 'Cron monitoring with Slack alerts.', stage: 'post_revenue',
    column: 'post_revenue', readyCount: 3, readyTotal: 6, commitCount: 418, mrrCents: 31_000, payingCustomers: 38, traction: null,
    listingStatus: 'draft', listingType: 'fixed_price', askingPriceCents: 900_000, saleTypesAccepted: ['asset'], currentBidCents: null, bidCount: 0, endsAt: null, pendingOffers: 0, traffic: { views7d: 0, watchers: 0, newWatchers7d: 0 }, activeDealId: null, deleteBlockedReason: '',
  },
  {
    id: '10000000-0000-4000-8000-000000000002', name: 'Formwell', tagline: 'Intake forms for clinics.', stage: 'post_revenue',
    column: 'listed', readyCount: 6, readyTotal: 6, commitCount: null, mrrCents: 480_000, payingCustomers: 41, traction: null,
    listingStatus: 'published', listingType: 'fixed_price', askingPriceCents: 15_000_000, saleTypesAccepted: ['asset'], currentBidCents: null, bidCount: 0, endsAt: null, pendingOffers: 2, traffic: { views7d: 128, watchers: 9, newWatchers7d: 3 }, activeDealId: null, deleteBlockedReason: 'This listing has offers, so it can\'t be deleted.',
  },
]

export function studioProduct(overrides: Record<string, unknown> = {}) {
  return {
    id: productId, name: 'Snapcron', logoUrl: '', images: [], video: null, socials: [], links: [], contentEditable: true,
    nda: { mode: 'none', hidden: [], documentName: '', pendingCount: 0, documentCheck: '', documentBlanks: [], documentBlanksConfirmed: false },
    stats: {
      mrrCents: 31_000, trailingRevenueCents: null, payingCustomers: 38, churnBps: null, nrrBps: null, monthlyCostsCents: null,
      startedOn: '2025-01-15', traction: [], revenueFromConnector: false,
    },
    tagline: 'Cron monitoring with Slack alerts.', description: '', runbook: 'Fly.io',
    category: 'developer_tools', billingModel: 'subscription', stage: 'post_revenue', column: 'post_revenue',
    techStack: ['Go'], websiteUrl: null, mrrCents: 31_000, revenueVerified: true,
    readiness: readiness(['connect_repo', 'code_scan', 'verify_revenue', 'verify_domain', 'runbook', 'accounts']),
    sources: [{ kind: 'github', externalRef: 'snapcron/app', connectedAt: '2026-11-01T00:00:00Z', lastSyncedAt: null }],
    domainChallenge: null,
    noDomainKind: null,
    services: [],
    noThirdPartyAccounts: false,
    listing: {
      id: '20000000-0000-4000-8000-000000000013', status: 'draft', listingType: 'fixed_price', askingPriceCents: 900_000, saleTypesAccepted: ['asset'], currency: 'USD',
      priceConfirmedAt: null, saleReason: '', inclusions: [], supportDays: null, nonCompeteMonths: null,
      handoverSignedAt: null, handoverSignedName: '', removedAt: null, removalReason: '', reviewNote: '', submittedAt: null,
      reservePriceCents: null, auctionDays: null, endsAt: null, currentBidCents: null, bidCount: 0,
      requireVerifiedIdentity: false, requireProofOfFunds: false, useLoi: false, underLoi: false, publicAt: null, earlyAccessOptOut: false, socialAutopostOptOut: false, plan: 'basic', planFeeBps: null, feeBps: 500,
    },
    suggestedPriceCents: 950_000,
    offers: [],
    activeDealId: null,
    deleteBlockedReason: '',
    ...overrides,
  }
}

export function listedProduct() {
  return studioProduct({
    id: '10000000-0000-4000-8000-000000000002', name: 'Formwell', column: 'listed',
    readiness: readiness(['connect_repo', 'code_scan', 'verify_revenue', 'verify_domain', 'runbook', 'accounts', 'listing_copy', 'asking_price', 'handover_terms']),
    listing: {
      id: '20000000-0000-4000-8000-000000000002', status: 'published', listingType: 'fixed_price', askingPriceCents: 15_000_000, saleTypesAccepted: ['asset'], currency: 'USD',
      priceConfirmedAt: '2026-11-10T00:00:00Z', saleReason: 'Back to clinic.', inclusions: [], supportDays: 14, nonCompeteMonths: 12,
      handoverSignedAt: '2026-11-10T00:00:00Z', handoverSignedName: 'Priya N.', removedAt: null, removalReason: '', reviewNote: '', submittedAt: null,
      reservePriceCents: null, auctionDays: null, endsAt: null, currentBidCents: null, bidCount: 0,
      requireVerifiedIdentity: false, requireProofOfFunds: false, useLoi: false, underLoi: false, publicAt: null, earlyAccessOptOut: false, socialAutopostOptOut: false, plan: 'basic', planFeeBps: null, feeBps: 500,
    },
    offers: [{
      id: '40000000-0000-4000-8000-000000000002', listingId: '20000000-0000-4000-8000-000000000002', productName: 'Formwell',
      buyerName: 'Marcus R.', amountCents: 14_000_000, currency: 'USD', message: 'Interested.', status: 'pending',
      createdAt: '2026-11-21T00:00:00Z', decidedAt: null, dealId: null, ...thread('40000000-0000-4000-8000-000000000002', 14_000_000),
    }],
  })
}

const item = (n: number, title: string, code: string, sent: boolean, confirmed: boolean) => ({
  id: `50000000-0000-4000-8000-00000000000${n}`, kind: 'other', code, title, detail: `${title} detail`,
  sentAt: sent ? '2026-11-20T00:00:00Z' : null, sellerNote: '', confirmedAt: confirmed ? '2026-11-21T00:00:00Z' : null,
})

export function deal(overrides: Record<string, unknown> = {}) {
  return {
    id: dealId, reference: 'SLB-2041', status: 'handover_in_progress', source: 'offer', viewerRole: 'buyer', listingId,
    saleType: 'asset', upfrontCents: null,
    productName: 'ShipLog',
    buyer: { id: '00000000-0000-4000-8000-00000000d3e1', displayName: 'Marcus R.' },
    seller: { id: '00000000-0000-4000-8000-00000000d3e0', displayName: 'Priya N.' },
    amountCents: 6_000_000, askingPriceCents: 6_400_000, currency: 'USD', feeBps: 500, feeCents: 300_000,
    escrowHeldCents: 6_000_000, inspectionDays: 7, supportDays: 30, nonCompeteMonths: 12,
    createdAt: '2026-11-12T00:00:00Z', agreementsSignedAt: '2026-11-14T00:00:00Z', fundedAt: '2026-11-15T00:00:00Z',
    inspectionStartedAt: null, inspectionEndsAt: null, completedAt: null,
    items: [
      item(1, 'GitHub repository', 'GH', true, true),
      item(2, 'Neon Postgres', 'PG', true, false),
      item(3, 'Domain: shiplog.app', 'DNS', false, false),
    ],
    agreements: [
      { kind: 'asset_purchase', body: 'ASSET PURCHASE AGREEMENT for ShipLog.', buyerSignedAt: '2026-11-14T00:00:00Z', sellerSignedAt: '2026-11-14T00:00:00Z', buyerSignedName: 'Marcus R.', sellerSignedName: 'Priya N.', blanks: [] },
      { kind: 'ip_assignment', body: 'INTELLECTUAL PROPERTY ASSIGNMENT for ShipLog.', buyerSignedAt: '2026-11-14T00:00:00Z', sellerSignedAt: '2026-11-14T00:00:00Z', buyerSignedName: 'Marcus R.', sellerSignedName: 'Priya N.', blanks: [] },
      { kind: 'transition_services', body: 'TRANSITION SERVICES AGREEMENT for ShipLog.', buyerSignedAt: '2026-11-14T00:00:00Z', sellerSignedAt: '2026-11-14T00:00:00Z', buyerSignedName: 'Marcus R.', sellerSignedName: 'Priya N.', blanks: [] },
      { kind: 'non_compete_support', body: 'Non-compete and post-sale support\n\nFor 12 months after the sale is completed, the seller will not create, operate, or acquire a product that competes with ShipLog.', buyerSignedAt: '2026-11-14T00:00:00Z', sellerSignedAt: '2026-11-14T00:00:00Z', buyerSignedName: 'Marcus R.', sellerSignedName: 'Priya N.', blanks: [] },
    ],
    activity: [
      { id: 'm-1', type: 'message', kind: 'message', actorName: 'Priya N.', body: 'Started the domain transfer.', data: {}, createdAt: '2026-11-23T09:12:00Z' },
      { id: 'e-3', type: 'event', kind: 'item_confirmed', actorName: 'Marcus R.', body: '', data: { title: 'Vercel project' }, createdAt: '2026-11-22T09:00:00Z' },
      { id: 'e-1', type: 'event', kind: 'funded', actorName: null, body: '', data: { amountCents: 6_000_000 }, createdAt: '2026-11-15T09:00:00Z' },
    ],
    openIssue: null,
    escrow: null,
    escrowAvailable: false,
    usesLoi: false,
    loi: null,
    ddEndsAt: null,
    exclusivityEndsAt: null,
    proceedRequestedAt: null,
    openAmendment: null,
    saleVisibility: 'anonymous',
    saleVisibilityAnswered: false,
    saleIdentityConfidential: false,
    caseStudyConsent: { mine: false, theirs: false },
    agreementFields: [],
    blanksBlockSigning: false,
    ...overrides,
  }
}

/** A pending Escrow.com transaction: the buyer agreed, the seller hasn't. */
export function pendingEscrow(overrides: Record<string, unknown> = {}) {
  return {
    provider: 'escrow_com', transactionId: '190202', reference: 'SLB-2041', status: 'pending',
    buyerAgreed: true, sellerAgreed: false, url: 'https://my.escrow-sandbox.com/transaction.asp?TID=190202',
    syncedAt: '2026-11-16T00:00:00Z', createdAt: '2026-11-15T00:00:00Z',
    ...overrides,
  }
}

/** Snapcron listed as an auction that ended below its $12k minimum. */
export function endedAuctionProduct() {
  return studioProduct({
    column: 'listed',
    listing: {
      id: '20000000-0000-4000-8000-000000000013', status: 'ended', listingType: 'auction', askingPriceCents: 500_000, saleTypesAccepted: ['asset'], currency: 'USD',
      priceConfirmedAt: '2026-11-10T00:00:00Z', saleReason: 'Moving on.', inclusions: [], supportDays: 30, nonCompeteMonths: 12,
      handoverSignedAt: '2026-11-10T00:00:00Z', handoverSignedName: 'Priya N.', removedAt: null, removalReason: '', reviewNote: '', submittedAt: null,
      reservePriceCents: 1_200_000, auctionDays: 7, endsAt: '2026-11-20T00:00:00Z', currentBidCents: 950_000, bidCount: 4,
      requireVerifiedIdentity: false, requireProofOfFunds: false, useLoi: false, underLoi: false, publicAt: null, earlyAccessOptOut: false, socialAutopostOptOut: false, plan: 'basic', planFeeBps: null, feeBps: 500,
    },
  })
}

export const studioListingRows = [
  {
    id: '20000000-0000-4000-8000-000000000002', productId: '10000000-0000-4000-8000-000000000002', productName: 'Formwell',
    status: 'published', listingType: 'fixed_price', askingPriceCents: 15_000_000, saleTypesAccepted: ['asset'], currency: 'USD', reservePriceCents: null,
    currentBidCents: null, bidCount: 0, endsAt: null, publishedAt: '2026-11-10T00:00:00Z', createdAt: '2026-11-01T00:00:00Z',
    pendingOffers: 2, offerCount: 3, dealId: null,
  },
  {
    id: '20000000-0000-4000-8000-000000000004', productId: '10000000-0000-4000-8000-000000000004', productName: 'Queuebird',
    status: 'published', listingType: 'auction', askingPriceCents: 1_000_000, saleTypesAccepted: ['asset'], currency: 'USD', reservePriceCents: 2_000_000,
    currentBidCents: 1_250_000, bidCount: 3, endsAt: '2099-01-01T00:00:00Z', publishedAt: '2026-11-13T00:00:00Z', createdAt: '2026-11-12T00:00:00Z',
    pendingOffers: 0, offerCount: 0, dealId: null,
  },
  {
    id: '20000000-0000-4000-8000-000000000005', productId: '10000000-0000-4000-8000-000000000005', productName: 'Pagecraft',
    status: 'sold', listingType: 'fixed_price', askingPriceCents: 3_000_000, currency: 'USD', reservePriceCents: null,
    currentBidCents: null, bidCount: 0, endsAt: null, publishedAt: '2026-06-01T00:00:00Z', createdAt: '2026-05-20T00:00:00Z',
    pendingOffers: 0, offerCount: 1, dealId,
  },
]

/** Seller-facing buyer card. Never includes an email. */
export function buyerSummary(displayName: string, overrides: Record<string, unknown> = {}) {
  return {
    id: '00000000-0000-4000-8000-0000000000b1',
    displayName,
    avatarUrl: '',
    buyerType: 'individual',
    budgetMinCents: 5_000_000,
    budgetMaxCents: 25_000_000,
    currency: 'USD',
    identityVerified: true,
    backgroundClear: false,
    proofOfFunds: true,
    proofTier: '50k_250k',
    memberSince: '2025-01-01T00:00:00Z',
    acquisitions: 1,
    proBuyer: false,
    responseRateBps: 8000,
    ratingAverage: null,
    ratingCount: 0,
    ...overrides,
  }
}

/** The thread fields of an offer that is a buyer's first proposal, waiting on the seller. */
export const thread = (id: string, amountCents: number, overrides: Record<string, unknown> = {}) => ({
  threadId: id, proposedBy: 'buyer', awaiting: 'seller', expiresAt: '2099-01-01T00:00:00Z', proposedInspectionDays: null, proposedSupportDays: null, pausedAt: null,
  termsNote: '', round: 1,
  history: [{ id, proposedBy: 'buyer', amountCents, message: '', inspectionDays: null, supportDays: null, termsNote: '', status: 'pending', createdAt: '2026-11-21T00:00:00Z' }],
  ...overrides,
})

const receivedOffer = (n: number, overrides: Record<string, unknown>) => {
  const buyerName = typeof overrides.buyerName === 'string' ? overrides.buyerName : 'Marcus R.'
  return {
    id: `40000000-0000-4000-8000-00000000001${n}`, listingId: '20000000-0000-4000-8000-000000000002', productId: '10000000-0000-4000-8000-000000000002',
    productName: 'Formwell', buyerName, amountCents: 13_200_000, currency: 'USD', message: '', status: 'pending',
    createdAt: '2026-11-21T00:00:00Z', decidedAt: null, dealId: null, askingPriceCents: 15_000_000, listingStatus: 'published',
    supportDays: 14, nonCompeteMonths: 12, useLoi: false, feeBps: 500, saleType: 'asset',
    ...thread(`40000000-0000-4000-8000-00000000001${n}`, 13_200_000, overrides.status === 'pending' || overrides.status === undefined ? {} : { awaiting: '' }),
    ...overrides,
    buyer: overrides.buyer ?? buyerSummary(typeof overrides.buyerName === 'string' ? overrides.buyerName : buyerName),
  }
}

export const receivedOffers = [
  receivedOffer(1, { message: 'Can close this month.' }),
  receivedOffer(2, { buyerName: 'Jordan T.', amountCents: 12_000_000 }),
  receivedOffer(3, {
    listingId: '20000000-0000-4000-8000-000000000005', productId: '10000000-0000-4000-8000-000000000005', productName: 'Pagecraft',
    buyerName: 'Ana P.', amountCents: 3_000_000, askingPriceCents: 3_000_000, status: 'accepted', listingStatus: 'sold',
    decidedAt: '2026-06-05T00:00:00Z', dealId,
  }),
]

/** A track record for a person with no completed deals. */
export const noTrack = {
  dealsAsBuyer: 0, dealsAsSeller: 0, volumeBand: '', ratingAverage: null, ratingCount: 0, accuracyAverage: null,
  communicationAverage: null, handoverAverage: null, medianResponseSeconds: null, recentDeals: [],
}
