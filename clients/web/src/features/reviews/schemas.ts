import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'

const time = z.iso.datetime({ offset: true })
const score = z.number().int()
const role = z.enum(['buyer', 'seller'])

export const reviewReplySchema = z.object({ body: z.string(), createdAt: time })

export const reviewSchema = z.object({
  id: z.uuid(),
  dealId: z.uuid(),
  reviewerId: z.uuid(),
  reviewerName: z.string(),
  reviewerAvatarUrl: z.string(),
  reviewerRole: role,
  revieweeId: z.uuid(),
  rating: score,
  accuracy: score.nullable(),
  communication: score,
  handover: score.nullable(),
  body: z.string(),
  createdAt: time,
  publishedAt: time.nullable(),
  reply: reviewReplySchema.nullable(),
  hidden: z.boolean(),
  listingName: z.string(),
})
export type Review = z.infer<typeof reviewSchema>

export const dealReviewStateSchema = z.object({
  canReview: z.boolean(),
  windowEndsAt: time.nullable(),
  revieweeId: z.uuid(),
  revieweeName: z.string(),
  revieweeRole: role,
  mine: reviewSchema.nullable(),
  theirs: reviewSchema.nullable(),
  publishesAt: time.nullable(),
})
export type DealReviewState = z.infer<typeof dealReviewStateSchema>
export const dealReviewResponseSchema = z.object({ review: dealReviewStateSchema })

export const trackRecordSchema = z.object({
  dealsAsBuyer: z.number().int(),
  dealsAsSeller: z.number().int(),
  volumeBand: z.string(),
  ratingAverage: z.number().nullable(),
  ratingCount: z.number().int(),
  accuracyAverage: z.number().nullable(),
  communicationAverage: z.number().nullable(),
  handoverAverage: z.number().nullable(),
  medianResponseSeconds: z.number().int().nullable(),
  recentDeals: z.array(z.object({ listingName: z.string(), role, completedAt: time })),
})
export type TrackRecord = z.infer<typeof trackRecordSchema>

export const reportedReviewSchema = reviewSchema.extend({
  revieweeName: z.string(),
  hiddenReason: z.string(),
  status: z.enum(['open', 'closed']),
  reports: z.array(z.object({ reporterName: z.string(), reason: z.string(), createdAt: time })),
})
export type ReportedReview = z.infer<typeof reportedReviewSchema>

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  review: true satisfies Same<Review, Api['Review']>,
  state: true satisfies Same<DealReviewState, Api['DealReviewState']>,
  track: true satisfies Same<TrackRecord, Api['TrackRecord']>,
}
