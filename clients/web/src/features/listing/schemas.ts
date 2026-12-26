import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { labeledLinkSchema, socialLinkSchema } from '../links/schemas'
import { mediaImageSchema, mediaVideoSchema } from '../media/schemas'
import { listingBuyerRequirementsSchema } from '../buyers/schemas'
import { listingCodeSchema } from '../github/schemas'
import { listingNdaSchema } from '../nda/schemas'
import { assetTypeSchema, auctionSummarySchema, billingModelSchema, categorySchema, listingChannelSchema, listingTypeSchema, stageSchema } from '../marketplace/schemas'
import { listingPlanSchema } from '../promotions/schemas'

const cents = z.number().int()
const time = z.iso.datetime({ offset: true })

export const offerSideSchema = z.enum(['buyer', 'seller'])
export const offerRefSchema = z.object({
  id: z.uuid(),
  amountCents: cents,
  createdAt: time,
  proposedBy: offerSideSchema,
  awaiting: offerSideSchema,
  message: z.string(),
  expiresAt: time.nullable(),
  inspectionDays: z.number().int().nullable(),
  supportDays: z.number().int().nullable(),
  termsNote: z.string(),
  round: z.number().int(),
})

export const productServiceSchema = z.object({
  layer: z.string(),
  service: z.string(),
  transfersAs: z.string(),
  monthlyCostCents: cents.nullable(),
  costNote: z.string(),
})
export type ProductService = z.infer<typeof productServiceSchema>

export const verificationSchema = z.object({
  kind: z.enum(['revenue', 'code_scan', 'domain', 'traffic']),
  status: z.enum(['pending', 'passed', 'failed']),
  detail: z.string(),
  verifiedAt: time.nullable(),
})
export type Verification = z.infer<typeof verificationSchema>

/** Verified site traffic (Plausible), oldest month first. Null while the traction NDA section hides it. */
export const verifiedTrafficSchema = z.object({
  source: z.enum(['plausible']),
  months: z.array(z.object({ period: time, visitors: z.number().int(), pageviews: z.number().int() })),
  syncedAt: time.nullable(),
  verifiedUntil: time.nullable(),
})
export type VerifiedTraffic = z.infer<typeof verifiedTrafficSchema>

export const revenueSourceSchema = z.enum(['', 'self_reported', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments'])
export type RevenueSource = z.infer<typeof revenueSourceSchema>

export const saasMetricKeySchema = z.enum([
  'growth_3m',
  'growth_6m',
  'growth_12m',
  'gross_churn',
  'nrr',
  'logo_churn',
  'arpu',
  'ltv',
  'cac',
  'annual_profit',
  'profit_margin',
  'top_customer',
  'top10_customers',
])
export type SaaSMetricKey = z.infer<typeof saasMetricKeySchema>
export const saasMetricSchema = z.object({
  key: saasMetricKeySchema,
  unit: z.enum(['bps', 'cents']),
  value: z.number().int(),
  source: z.enum(['verified', 'self_reported', 'partial']),
  na: z.boolean(),
})
export type SaaSMetric = z.infer<typeof saasMetricSchema>

export const mrrPointSchema = z.object({
  period: z.iso.date(),
  mrrCents: cents,
  verified: z.boolean().default(false),
  revenueCents: cents.default(0),
  newMrrCents: cents.nullable().default(null),
  expansionMrrCents: cents.nullable().default(null),
  contractionMrrCents: cents.nullable().default(null),
  churnedMrrCents: cents.nullable().default(null),
})
export type MrrPoint = z.infer<typeof mrrPointSchema>

export const mrrCaveatSchema = z.object({
  source: z.enum(['stripe', 'paddle', 'lemon_squeezy', 'dodo_payments']),
  codes: z.array(z.enum(['rebuilt_from_current_subscriptions', 'discounts_not_subtracted', 'current_variant_prices'])),
  note: z.string().default(''),
})
export type MrrCaveat = z.infer<typeof mrrCaveatSchema>

export const auctionDetailSchema = auctionSummarySchema.extend({
  open: z.boolean(),
  minNextBidCents: cents,
  bids: z.array(z.object({ alias: z.string(), amountCents: cents, createdAt: time, isViewer: z.boolean() })),
  viewerStatus: z.enum(['none', 'leading', 'outbid']),
})
export type AuctionDetail = z.infer<typeof auctionDetailSchema>

export const listingDetailSchema = z.object({
  id: z.uuid(),
  path: z.string(),
  status: z.enum(['published', 'under_offer', 'ended']),
  name: z.string(),
  logoUrl: z.string(),
  images: z.array(mediaImageSchema),
  video: mediaVideoSchema.nullable(),
  socials: z.array(socialLinkSchema),
  links: z.array(labeledLinkSchema),
  tagline: z.string(),
  description: z.string(),
  saleReason: z.string(),
  category: categorySchema,
  assetType: assetTypeSchema,
  /** Set only for a social channel. */
  channel: listingChannelSchema.nullable(),
  billingModel: billingModelSchema,
  stage: stageSchema,
  techStack: z.array(z.string()),
  listingType: listingTypeSchema,
  askingPriceCents: cents,
  saleTypesAccepted: z.array(z.enum(['asset', 'share'])),
  auction: auctionDetailSchema.nullable(),
  currency: z.string(),
  /** The asking price in the viewer's currency, approximate. Only when the page named a currency. */
  displayPriceCents: z.number().int().nullable().optional(),
  displayCurrency: z.string().optional(),
  publishedAt: time,
  ageMonths: z.number().int(),
  metrics: z.object({
    mrrCents: cents.nullable(),
    trailingRevenueCents: cents.nullable(),
    payingCustomers: z.number().int().nullable(),
    churnBps: z.number().int().nullable(),
    nrrBps: z.number().int().nullable(),
    monthlyCostsCents: cents.nullable(),
    revenueSource: revenueSourceSchema,
    revenueSyncedAt: time.nullable(),
    revenueVerifiedUntil: time.nullable().default(null),
  }),
  mrrHistory: z.array(mrrPointSchema),
  saasMetrics: z.array(saasMetricSchema).default([]),
  mrrCaveats: z.array(mrrCaveatSchema).default([]),
  traction: z.array(z.object({ label: z.string(), value: z.number().int() })),
  traffic: verifiedTrafficSchema.nullable().default(null),
  verifications: z.array(verificationSchema),
  inclusions: z.array(z.string()),
  tech: z.object({
    commitCount: z.number().int().nullable(),
    testCoverageBps: z.number().int().nullable(),
    codeScanPassed: z.boolean(),
    languages: z.array(z.object({ name: z.string(), shareBps: z.number().int() })),
    services: z.array(productServiceSchema),
    code: listingCodeSchema.nullable().default(null),
  }),
  seller: z.object({
    id: z.uuid(),
    displayName: z.string(),
    /** The NDA hides who they are: `id` is then the listing's and opens no profile. */
    nameHidden: z.boolean(),
    headline: z.string(),
    memberSince: time,
    productsSold: z.number().int(),
    identityVerified: z.boolean(),
    backgroundClear: z.boolean(),
    avatarUrl: z.string(),
    ratingAverage: z.number().nullable(),
    ratingCount: z.number().int(),
  }),
  supportDays: z.number().int().nullable(),
  nonCompeteMonths: z.number().int().nullable(),
  inspectionDays: z.number().int(),
  viewer: z
    .object({ isSeller: z.boolean(), productId: z.uuid().nullable(), pendingOffer: offerRefSchema.nullable(), dealId: z.uuid().nullable(), watching: z.boolean() })
    .nullable(),
  nda: listingNdaSchema.nullable(),
  buyerRequirements: listingBuyerRequirementsSchema,
  underLoi: z.boolean(),
  earlyAccessUntil: z.iso.datetime({ offset: true }).nullable(),
  plan: listingPlanSchema,
  proViewer: z.boolean(),
  /** The seller has no verifiable domain (extension, app, API) and has not verified one. */
  domainUnverified: z.boolean(),
})
export type ListingDetail = z.infer<typeof listingDetailSchema>

export const listingResponseSchema = z.object({ listing: listingDetailSchema })
export const makeOfferResponseSchema = z.object({ offer: offerRefSchema })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  listing: true satisfies Same<ListingDetail, Api['ListingDetail']>,
  service: true satisfies Same<ProductService, Api['ProductService']>,
}
