import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'

// Listing boosts (epic 32 phase B): the seller's Studio card and the staff queue.

const time = z.iso.datetime({ offset: true })
const cents = z.number().int()
const count = z.number().int()

export const boostStatusSchema = z.enum([
  'pending_approval',
  'changes_requested',
  'approved',
  'scheduled',
  'running',
  'paused',
  'completed',
  'cancelled',
  'rejected',
  'needs_refund',
])
export type BoostStatus = z.infer<typeof boostStatusSchema>

export const boostPauseReasonSchema = z.enum(['', 'under_offer', 'mask_changed', 'staff', 'platform_rejected'])
export type BoostPauseReason = z.infer<typeof boostPauseReasonSchema>

export const boostEndReasonSchema = z.enum([
  '',
  'seller_cancelled',
  'rejected',
  'not_started',
  'listing_unavailable',
  'staff_cancelled',
  'refunded',
  'removed',
  'suspended',
  'revoked',
  'sold',
  'listing_ended',
  'staff_ended',
  'platform_rejected',
  'completed',
])
export type BoostEndReason = z.infer<typeof boostEndReasonSchema>

export const boostFormatSchema = z.enum(['square', 'vertical', 'landscape'])
export type BoostFormat = z.infer<typeof boostFormatSchema>
/** The formats in the order they are shown. */
export const boostFormats: BoostFormat[] = ['square', 'vertical', 'landscape']

/** Meta's recommended lengths, in characters (the server enforces the same). */
export const HEADLINE_MAX = 40
export const PRIMARY_TEXT_MAX = 125

export const boostCopySchema = z.object({
  headline: z.string(),
  primaryText: z.string(),
  description: z.string(),
})
export type BoostCopy = z.infer<typeof boostCopySchema>

export const boostCreativeSchema = z.object({
  version: z.number().int(),
  templateVersion: z.string(),
  contentHash: z.string(),
  shown: z.array(z.enum(['identity', 'financials'])),
  inputs: z.object({
    name: z.string(),
    tagline: z.string(),
    categoryLabel: z.string(),
    stageLabel: z.string(),
    priceLabel: z.string(),
    priceText: z.string(),
    verifiedRevenue: z.boolean(),
    mrrText: z.string(),
    revenueSource: z.string(),
    showLogo: z.boolean(),
    path: z.string(),
  }),
  copy: boostCopySchema,
  generated: boostCopySchema,
  editedBy: z.enum(['', 'seller', 'staff']),
  images: z.record(z.string(), z.string()),
  logoKey: z.string(),
})
export type BoostCreative = z.infer<typeof boostCreativeSchema>

export const boostPackageSchema = z.object({
  productKey: z.string(),
  name: z.string(),
  description: z.string(),
  amountCents: cents,
  currency: z.string(),
  days: z.number().int(),
  mediaBudgetCents: cents,
  minReach: z.number().int(),
})
export type BoostPackage = z.infer<typeof boostPackageSchema>

export const boostEligibilitySchema = z.object({
  eligible: z.boolean(),
  reason: z.enum(['', 'not_public', 'already_boosted', 'disabled']),
  detail: z.enum([
    '',
    'no_listing',
    'draft',
    'in_review',
    'early_access',
    'under_offer',
    'ended',
    'sold',
    'removed',
    'already_boosted',
    'disabled',
    'no_packages',
  ]),
  message: z.string(),
})
export type BoostEligibility = z.infer<typeof boostEligibilitySchema>

export const boostDaySchema = z.object({
  day: z.iso.date(),
  impressions: z.number().int(),
  reach: z.number().int(),
  clicks: z.number().int(),
  spendCents: cents,
  source: z.enum(['manual', 'meta_api']),
})
export type BoostDay = z.infer<typeof boostDaySchema>

export const boostWindowCountsSchema = z.object({
  paidViews: count,
  ndaRequests: count,
  messages: count,
  watches: count,
  offers: count,
})
export type BoostWindowCounts = z.infer<typeof boostWindowCountsSchema>

export const boostSchema = z.object({
  id: z.uuid(),
  productId: z.uuid(),
  listingId: z.uuid(),
  packageKey: z.string(),
  packageName: z.string(),
  status: boostStatusSchema,
  pauseReason: boostPauseReasonSchema,
  priceCents: cents,
  mediaBudgetCents: cents,
  currency: z.string(),
  durationDays: z.number().int(),
  minReach: z.number().int(),
  creative: boostCreativeSchema,
  previewUrls: z.record(z.string(), z.string()),
  reviewNote: z.string(),
  sellerApprovedAt: time.nullable(),
  staffApprovedAt: time.nullable(),
  canEdit: z.boolean(),
  canApprove: z.boolean(),
  canCancel: z.boolean(),
  startsAt: time.nullable(),
  endsAt: time.nullable(),
  daysLeft: z.number().int().nullable(),
  pausedSeconds: z.number().int(),
  endedAt: time.nullable(),
  endReason: boostEndReasonSchema,
  spendCents: cents,
  impressions: z.number().int(),
  reach: z.number().int(),
  clicks: z.number().int(),
  lastSyncedAt: time.nullable(),
  daily: z.array(boostDaySchema),
  during: boostWindowCountsSchema.nullable(),
  refundCents: cents,
  refundReason: z.string(),
  refundFlaggedAt: time.nullable(),
  refundIssuedAt: time.nullable(),
  refundIssuedCents: cents,
  createdAt: time,
})
export type Boost = z.infer<typeof boostSchema>

export const studioBoostSchema = z.object({
  current: boostSchema.nullable(),
  history: z.array(boostSchema),
  packages: z.array(boostPackageSchema),
  eligibility: boostEligibilitySchema,
})
export type StudioBoost = z.infer<typeof studioBoostSchema>

export const boostTabSchema = z.enum(['to_review', 'to_launch', 'running', 'needs_refund', 'done'])
export type BoostTab = z.infer<typeof boostTabSchema>
export const boostTabs: BoostTab[] = ['to_review', 'to_launch', 'running', 'needs_refund', 'done']

export const adminBoostSchema = z.object({
  ...boostSchema.shape,
  sellerId: z.uuid(),
  sellerName: z.string(),
  listingName: z.string(),
  listingStatus: z.string(),
  listingPath: z.string(),
  staffApprover: z.string(),
  fulfilment: z.enum(['manual', 'meta_api']),
  external: z.record(z.string(), z.unknown()),
  boostAgain: z.enum(['', 'yes', 'no']),
  tab: boostTabSchema,
})
export type AdminBoost = z.infer<typeof adminBoostSchema>

export const staffTaskKindSchema = z.enum([
  'review_call',
  'boost_pause',
  'boost_resume',
  'boost_stop',
  'boost_refund',
  'boost_launch_failed',
  'boost_meta_rejected',
  'boost_review',
  'escrow_mismatch',
  'payment_dispute',
])
export type StaffTaskKind = z.infer<typeof staffTaskKindSchema>

export const staffTaskSchema = z.object({
  id: z.uuid(),
  kind: staffTaskKindSchema,
  boostId: z.uuid().nullable(),
  detail: z.string(),
  /** Null only for a boost paid for a product deleted before the payment arrived. */
  listingId: z.uuid().nullable(),
  listingName: z.string(),
  sellerId: z.uuid(),
  sellerName: z.string(),
  sellerEmail: z.string(),
  status: z.enum(['open', 'done']),
  note: z.string(),
  createdAt: time,
  completedAt: time.nullable(),
})
export type StaffTask = z.infer<typeof staffTaskSchema>

export const boostTargetingSchema = z.object({
  countries: z.array(z.string()),
  ageMin: z.number().int(),
  interests: z.array(z.string()),
  removedCountries: z.array(z.string()),
  specialAdCategory: z.string().nullable(),
  landingUrl: z.string(),
  campaignName: z.string(),
  lifetimeBudgetText: z.string(),
})
export type BoostTargeting = z.infer<typeof boostTargetingSchema>

export const boostEventSchema = z.object({
  action: z.string(),
  actorName: z.string(),
  data: z.record(z.string(), z.unknown()).nullable(),
  at: time,
})
export type BoostEvent = z.infer<typeof boostEventSchema>

const metaStatusSchema = z.enum(['', 'active', 'paused', 'stopped'])

/** A boost's objects and state in Meta (phase C, the Marketing API). */
export const boostMetaViewSchema = z.object({
  configured: z.boolean(),
  accountId: z.string(),
  campaignId: z.string(),
  adSetId: z.string(),
  creativeId: z.string(),
  adId: z.string(),
  campaignUrl: z.string(),
  adSetUrl: z.string(),
  adUrl: z.string(),
  desiredStatus: metaStatusSchema,
  appliedStatus: metaStatusSchema,
  effectiveStatus: z.string(),
  reviewFeedback: z.string(),
  lastError: z.string(),
  attempts: z.number().int(),
  nextAttemptAt: time.nullable(),
  gaveUpAt: time.nullable(),
  statsFrozenAt: time.nullable(),
  retries: z.number().int(),
  canRetry: z.boolean(),
  canForceSync: z.boolean(),
})
export type BoostMetaView = z.infer<typeof boostMetaViewSchema>

export const adminBoostDetailSchema = z.object({
  ...adminBoostSchema.shape,
  targeting: boostTargetingSchema,
  history: z.array(boostEventSchema),
  tasks: z.array(staffTaskSchema),
  canAct: z.boolean(),
  meta: boostMetaViewSchema.nullable(),
  copyWarnings: z.array(z.string()),
})
export type AdminBoostDetail = z.infer<typeof adminBoostDetailSchema>

export const adminBoostListSchema = z.object({ boosts: z.array(adminBoostSchema) })

export const boostReportSchema = z.object({
  periodDays: z.number().int(),
  byStatus: z.record(z.string(), z.number().int()),
  sold: count,
  currency: z.string(),
  grossCents: cents,
  feeRevenueCents: cents,
  mediaBudgetCents: cents,
  mediaSpendCents: cents,
  refundsFlagged: count,
  refundFlaggedCents: cents,
  refundsIssued: count,
  refundIssuedCents: cents,
  clicks: z.number().int(),
  paidViews: count,
  costPerClickCents: cents.nullable(),
  costPerPaidViewCents: cents.nullable(),
  repeatSellers: count,
  sellers: count,
  againYes: count,
  againNo: count,
})
export type BoostReport = z.infer<typeof boostReportSchema>

/** The Marketing API connection on /admin/integrations. */
export const metaAdsConnectionSchema = z.object({
  configured: z.boolean(),
  missing: z.array(z.string()),
  ok: z.boolean(),
  error: z.string(),
  accountId: z.string(),
  accountStatus: z.string(),
  active: z.boolean(),
  currency: z.string(),
  amountSpentCents: cents,
  spendCapCents: cents.nullable(),
  remainingCents: cents.nullable(),
  checkedAt: time.nullable(),
  throttledUntil: time.nullable(),
})
export type MetaAdsConnection = z.infer<typeof metaAdsConnectionSchema>

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  status: true satisfies Same<BoostStatus, Api['BoostStatus']>,
  pauseReason: true satisfies Same<BoostPauseReason, Api['BoostPauseReason']>,
  creative: true satisfies Same<BoostCreative, Api['BoostCreative']>,
  pkg: true satisfies Same<BoostPackage, Api['BoostPackage']>,
  eligibility: true satisfies Same<BoostEligibility, Api['BoostEligibility']>,
  day: true satisfies Same<BoostDay, Api['BoostDay']>,
  boost: true satisfies Same<Boost, Api['Boost']>,
  studio: true satisfies Same<StudioBoost, Api['StudioBoost']>,
  admin: true satisfies Same<AdminBoost, Api['AdminBoost']>,
  detail: true satisfies Same<AdminBoostDetail, Api['AdminBoostDetail']>,
  report: true satisfies Same<BoostReport, Api['BoostReport']>,
  taskKind: true satisfies Same<StaffTaskKind, Api['StaffTaskKind']>,
  meta: true satisfies Same<BoostMetaView, Api['BoostMetaView']>,
  connection: true satisfies Same<MetaAdsConnection, Api['MetaAdsConnection']>,
}
