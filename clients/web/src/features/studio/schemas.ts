import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { labeledLinkSchema, socialLinkSchema } from '../links/schemas'
import { mediaImageSchema, mediaVideoSchema } from '../media/schemas'
import { buyerSummarySchema, proofTierSchema } from '../buyers/schemas'
import { studioNdaSchema } from '../nda/schemas'
import { productServiceSchema } from '../listing/schemas'
import { assetTypeSchema, billingModelSchema, categorySchema, channelPlatformSchema, listingTypeSchema } from '../marketplace/schemas'
import { saleTypeSchema } from '../deals/schemas'
import { listingPlanSchema } from '../promotions/schemas'
import { socialNetworkSchema } from '../social/api'

const cents = z.number().int()
const time = z.iso.datetime({ offset: true })

export const productStageSchema = z.enum(['building', 'pre_revenue', 'post_revenue'])
export type ProductStage = z.infer<typeof productStageSchema>
export const studioColumnSchema = z.enum(['building', 'pre_revenue', 'post_revenue', 'listed'])
export type StudioColumn = z.infer<typeof studioColumnSchema>
export const listingStatusSchema = z.enum(['draft', 'pending_review', 'published', 'under_offer', 'ended', 'sold', 'withdrawn', 'removed'])
export type ListingStatus = z.infer<typeof listingStatusSchema>
export const readinessKeySchema = z.enum([
  'connect_repo',
  'code_scan',
  'verify_revenue',
  'connect_revenue_source',
  'verify_domain',
  'runbook',
  'accounts',
  'listing_copy',
  'asking_price',
  'handover_terms',
  'channel_details',
  'channel_revenue_review',
])
export type ReadinessKey = z.infer<typeof readinessKeySchema>
export const noDomainKindSchema = z.enum(['browser_extension', 'mobile_app', 'api_only', 'other'])
export type NoDomainKind = z.infer<typeof noDomainKindSchema>
export const sourceKindSchema = z.enum(['github', 'stripe', 'paddle', 'lemon_squeezy', 'dodo_payments', 'plausible', 'domain'])
export type SourceKind = z.infer<typeof sourceKindSchema>

export const offerStepSchema = z.object({
  id: z.uuid(),
  proposedBy: z.enum(['buyer', 'seller']),
  amountCents: cents,
  message: z.string(),
  inspectionDays: z.number().int().nullable(),
  supportDays: z.number().int().nullable(),
  termsNote: z.string(),
  status: z.enum(['pending', 'accepted', 'declined', 'withdrawn', 'countered', 'expired']),
  createdAt: time,
})

export const offerSchema = z.object({
  id: z.uuid(),
  listingId: z.uuid(),
  assetType: assetTypeSchema,
  productName: z.string(),
  buyerName: z.string(),
  amountCents: cents,
  currency: z.string(),
  message: z.string(),
  status: z.enum(['pending', 'accepted', 'declined', 'withdrawn', 'countered', 'expired']),
  createdAt: time,
  decidedAt: time.nullable(),
  dealId: z.uuid().nullable(),
  threadId: z.uuid(),
  proposedBy: z.enum(['buyer', 'seller']),
  awaiting: z.enum(['buyer', 'seller', '']),
  expiresAt: time.nullable(),
  proposedInspectionDays: z.number().int().nullable(),
  proposedSupportDays: z.number().int().nullable(),
  termsNote: z.string(),
  round: z.number().int(),
  history: z.array(offerStepSchema),
  pausedAt: time.nullable(),
})
export type Offer = z.infer<typeof offerSchema>

export const studioProductCardSchema = z.object({
  id: z.uuid(),
  assetType: assetTypeSchema,
  name: z.string(),
  tagline: z.string(),
  stage: productStageSchema,
  column: studioColumnSchema,
  readyCount: z.number().int(),
  readyTotal: z.number().int(),
  commitCount: z.number().int().nullable(),
  mrrCents: cents.nullable(),
  payingCustomers: z.number().int().nullable(),
  traction: z.object({ label: z.string(), value: z.number().int() }).nullable(),
  listingStatus: listingStatusSchema.nullable(),
  listingType: listingTypeSchema.nullable(),
  askingPriceCents: cents.nullable(),
  /** What it sold for: set only in the seller's archive. */
  salePriceCents: cents.nullable().default(null),
  saleCurrency: z.string().nullable().default(null),
  currentBidCents: cents.nullable(),
  currency: z.string().nullable(),
  bidCount: z.number().int(),
  endsAt: time.nullable(),
  pendingOffers: z.number().int(),
  traffic: z.object({ views7d: z.number().int(), watchers: z.number().int(), newWatchers7d: z.number().int() }).nullable(),
  activeDealId: z.uuid().nullable(),
  deleteBlockedReason: z.string(),
})
export type StudioProductCard = z.infer<typeof studioProductCardSchema>

export const studioListingSchema = z.object({
  id: z.uuid(),
  status: listingStatusSchema,
  listingType: listingTypeSchema,
  askingPriceCents: cents,
  saleTypesAccepted: z.array(z.enum(['asset', 'share'])),
  currency: z.string(),
  priceConfirmedAt: time.nullable(),
  reservePriceCents: cents.nullable(),
  auctionDays: z.number().int().nullable(),
  endsAt: time.nullable(),
  currentBidCents: cents.nullable(),
  bidCount: z.number().int(),
  saleReason: z.string(),
  inclusions: z.array(z.string()),
  supportDays: z.number().int().nullable(),
  nonCompeteMonths: z.number().int().nullable(),
  handoverSignedAt: time.nullable(),
  handoverSignedName: z.string(),
  removedAt: time.nullable(),
  removalReason: z.string(),
  reviewNote: z.string(),
  submittedAt: time.nullable(),
  requireVerifiedIdentity: z.boolean(),
  requireProofOfFunds: z.boolean(),
  proofTier: proofTierSchema,
  useLoi: z.boolean(),
  underLoi: z.boolean(),
  publicAt: z.iso.datetime({ offset: true }).nullable(),
  earlyAccessOptOut: z.boolean(),
  socialAutopostOptOut: z.boolean(),
  /** Null when Product Exit won't post the listing anywhere, so there's no opt-out to offer. */
  socialPosting: z.object({ networks: z.array(socialNetworkSchema), plans: z.array(listingPlanSchema) }).nullable(),
  plan: listingPlanSchema,
  planFeeBps: z.number().int().nullable(),
  feeBps: z.number().int(),
})
export type StudioListing = z.infer<typeof studioListingSchema>

export const domainChallengeSchema = z.object({
  domain: z.string(),
  recordHost: z.string(),
  recordType: z.literal('TXT'),
  recordValue: z.string(),
  metaTag: z.string(),
  expiresAt: time,
})
export type DomainChallenge = z.infer<typeof domainChallengeSchema>

/** How a seller proves they control a domain. */
export type DomainMethod = 'dns' | 'meta'

export const revenueDiscrepancySchema = z.object({
  selfReportedMrrCents: cents,
  connectorMrrCents: cents,
  diffBps: z.number().int(),
})

export const valuationFactorSchema = z.object({ label: z.string(), delta: z.number() })
export const suggestedRangeSchema = z.object({
  lowCents: cents,
  midCents: cents,
  highCents: cents,
  factors: z.array(valuationFactorSchema),
  verified: z.boolean(),
})
export type SuggestedRange = z.infer<typeof suggestedRangeSchema>

export const sourceSchema = z.object({
  kind: sourceKindSchema,
  externalRef: z.string(),
  connectedAt: time,
  lastSyncedAt: time.nullable(),
  syncStatus: z.enum(['', 'idle', 'syncing', 'error']).default(''),
  syncNote: z.string().default(''),
  disconnectedAt: time.nullable().default(null),
  promptDisconnect: z.boolean().default(false),
  heldForEarnout: z.boolean().default(false),
  retiredAt: time.nullable().default(null),
})
export type Source = z.infer<typeof sourceSchema>

/** The new owner's revenue feed after a sale (F-19). */
export const revenueHandoverSchema = z.object({
  transferredAt: time,
  sellerFeedKinds: z.array(sourceKindSchema),
  earnoutLastMeasureOn: time.nullable(),
  connectPrompt: z.boolean(),
  importFrom: time,
})
export type RevenueHandover = z.infer<typeof revenueHandoverSchema>

export const productStatsSchema = z.object({
  mrrCents: cents.nullable(),
  trailingRevenueCents: cents.nullable(),
  payingCustomers: z.number().int().nullable(),
  churnBps: z.number().int().nullable(),
  nrrBps: z.number().int().nullable(),
  monthlyCostsCents: cents.nullable(),
  startedOn: z.iso.date(),
  traction: z.array(z.object({ label: z.string(), value: z.number().int() })),
  revenueFromConnector: z.boolean(),
  churnedMrrCents: cents.nullable().default(null),
  newCustomers: z.number().int().nullable().default(null),
  marketingSpendCents: cents.nullable().default(null),
  discrepancy: revenueDiscrepancySchema.nullable().default(null),
})
export type ProductStats = z.infer<typeof productStatsSchema>

/** A social channel's facts as the seller states them. Money is a monthly average. */
export const channelDetailsSchema = z.object({
  platform: channelPlatformSchema,
  channelUrl: z.string(),
  niche: z.string(),
  subscribers: z.number().int(),
  monthlyViews: z.number().int(),
  monetized: z.boolean(),
  brandAccount: z.boolean(),
  activeStrikes: z.number().int(),
  contentNotes: z.string(),
  monthlyRevenueCents: cents,
  monthlyProfitCents: cents.nullable(),
})
export type ChannelDetails = z.infer<typeof channelDetailsSchema>

export const channelReviewStatusSchema = z.enum(['pending', 'approved', 'declined', 'withdrawn', 'superseded'])
export type ChannelReviewStatus = z.infer<typeof channelReviewStatusSchema>

/** Staff's check of the seller's revenue exports. */
export const channelReviewSchema = z.object({
  id: z.uuid(),
  status: channelReviewStatusSchema,
  monthlyRevenueCents: cents,
  periodFrom: z.iso.date(),
  periodTo: z.iso.date(),
  submittedAt: time,
  decidedAt: time.nullable(),
  reason: z.string(),
  files: z.array(z.object({ id: z.uuid(), fileName: z.string(), contentType: z.string(), sizeBytes: z.number().int() })),
})
export type ChannelReview = z.infer<typeof channelReviewSchema>

export const studioProductSchema = z.object({
  id: z.uuid(),
  assetType: assetTypeSchema,
  /** A social channel's details, once the seller saved them, and its latest revenue review. */
  channel: channelDetailsSchema.nullable(),
  channelReview: channelReviewSchema.nullable(),
  name: z.string(),
  logoUrl: z.string(),
  images: z.array(mediaImageSchema),
  video: mediaVideoSchema.nullable(),
  socials: z.array(socialLinkSchema),
  links: z.array(labeledLinkSchema),
  nda: studioNdaSchema,
  stats: productStatsSchema,
  contentEditable: z.boolean(),
  tagline: z.string(),
  description: z.string(),
  runbook: z.string(),
  category: categorySchema,
  billingModel: billingModelSchema,
  stage: productStageSchema,
  column: studioColumnSchema,
  techStack: z.array(z.string()),
  websiteUrl: z.string().nullable(),
  mrrCents: cents.nullable(),
  revenueVerified: z.boolean(),
  readiness: z.array(z.object({ key: readinessKeySchema, done: z.boolean(), detail: z.string(), optional: z.boolean().default(false) })),
  sources: z.array(sourceSchema),
  domainChallenge: domainChallengeSchema.nullable(),
  noDomainKind: noDomainKindSchema.nullable(),
  services: z.array(productServiceSchema),
  noThirdPartyAccounts: z.boolean(),
  listing: studioListingSchema.nullable(),
  /** What it sold for: set only in the seller's archive. */
  salePriceCents: cents.nullable().default(null),
  saleCurrency: z.string().nullable().default(null),
  suggestedPriceCents: cents,
  suggestedRange: suggestedRangeSchema.nullable().default(null),
  offers: z.array(offerSchema),
  activeDealId: z.uuid().nullable(),
  deleteBlockedReason: z.string(),
  revenueHandover: revenueHandoverSchema.nullable().default(null),
})
export type StudioProduct = z.infer<typeof studioProductSchema>

export const receivedOfferSchema = offerSchema.extend({
  productId: z.uuid(),
  askingPriceCents: cents,
  listingStatus: listingStatusSchema,
  supportDays: z.number().int(),
  nonCompeteMonths: z.number().int(),
  buyer: buyerSummarySchema,
  useLoi: z.boolean(),
  feeBps: z.number().int(),
  saleType: saleTypeSchema,
})
export type ReceivedOffer = z.infer<typeof receivedOfferSchema>

export const studioListingRowSchema = z.object({
  id: z.uuid(),
  productId: z.uuid(),
  productName: z.string(),
  status: listingStatusSchema,
  listingType: listingTypeSchema,
  askingPriceCents: cents,
  currency: z.string(),
  reservePriceCents: cents.nullable(),
  currentBidCents: cents.nullable(),
  bidCount: z.number().int(),
  endsAt: time.nullable(),
  publishedAt: time.nullable(),
  createdAt: time,
  pendingOffers: z.number().int(),
  offerCount: z.number().int(),
  dealId: z.uuid().nullable(),
})
export type StudioListingRow = z.infer<typeof studioListingRowSchema>

export const autofillDraftSchema = z.object({
  websiteUrl: z.string(),
  name: z.string(),
  tagline: z.string(),
  description: z.string(),
  category: categorySchema.nullable(),
  billingModel: billingModelSchema.nullable(),
  techStack: z.array(z.string()),
})
export type AutofillDraft = z.infer<typeof autofillDraftSchema>

export const autofillResponseSchema = z.object({ draft: autofillDraftSchema })
export const productsResponseSchema = z.object({ products: z.array(studioProductCardSchema) })
export const productResponseSchema = z.object({ product: studioProductSchema })
export const acceptOfferResponseSchema = z.object({ dealId: z.uuid() })
export const listingsResponseSchema = z.object({ listings: z.array(studioListingRowSchema) })
export const receivedOffersResponseSchema = z.object({ offers: z.array(receivedOfferSchema) })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  card: true satisfies Same<StudioProductCard, Api['StudioProductCard']>,
  product: true satisfies Same<StudioProduct, Api['StudioProduct']>,
  stats: true satisfies Same<ProductStats, Api['ProductStats']>,
  channel: true satisfies Same<ChannelDetails, Api['ChannelDetails']>,
  channelReview: true satisfies Same<ChannelReview, Api['ChannelReview']>,
  offer: true satisfies Same<Offer, Api['Offer']>,
  receivedOffer: true satisfies Same<ReceivedOffer, Api['ReceivedOffer']>,
  listingRow: true satisfies Same<StudioListingRow, Api['StudioListingRow']>,
  autofillDraft: true satisfies Same<AutofillDraft, Api['AutofillDraft']>,
}
