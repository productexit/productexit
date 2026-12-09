import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import type { components } from '../../lib/generated/openapi-types'
import { listingStatusSchema } from '../studio/schemas'

const count = z.number().int()
const fraction = z.number().nullable()

export const analyticsRangeSchema = z.union([z.literal(7), z.literal(30), z.literal(90)])
export type AnalyticsRange = z.infer<typeof analyticsRangeSchema>

export const viewSourceSchema = z.enum(['search', 'direct', 'social', 'email_alert', 'internal', 'other', 'ai_agent', 'paid'])
export type ViewSource = z.infer<typeof viewSourceSchema>
export const funnelStepKeySchema = z.enum(['visitors', 'watchers', 'nda', 'data_room', 'conversations', 'buyers'])
export const tipKeySchema = z.enum(['slow_replies', 'no_verified_revenue', 'price_above_valuation', 'few_photos', 'no_video'])

export const listingAnalyticsSchema = z.object({
  listingId: z.uuid().nullable(),
  listingStatus: listingStatusSchema.nullable(),
  range: analyticsRangeSchema,
  series: z.array(z.object({ day: z.string(), views: count, agentViews: count, uniqueVisitors: count })),
  sources: z.array(z.object({ source: viewSourceSchema, views: count, share: z.number() })),
  funnel: z.object({
    views: count,
    agentViews: count,
    uniqueVisitors: count,
    watchers: count,
    watchersNew: count,
    ndaRequests: count,
    ndaApproved: count,
    ndaDeclined: count,
    conversations: count,
    dataRoomVisitors: count,
    offers: count,
    bids: count,
    buyers: count,
    currency: z.string(),
    highestOfferCents: z.number().int().nullable(),
    medianOfferCents: z.number().int().nullable(),
    highestBidCents: z.number().int().nullable(),
  }),
  steps: z.array(z.object({ key: funnelStepKeySchema, label: z.string(), count, rateOfVisitors: fraction })),
  benchmark: z
    .object({
      category: z.string(),
      priceBand: z.string(),
      comparable: count,
      viewsPerDay: z.number(),
      medianViewsPerDay: z.number(),
      engagementRate: z.number(),
      medianEngagementRate: z.number(),
    })
    .nullable(),
  tips: z.array(z.object({ key: tipKeySchema, title: z.string(), detail: z.string(), href: z.string() })),
})
export type ListingAnalytics = z.infer<typeof listingAnalyticsSchema>

export function useListingAnalytics(productId: string, range: AnalyticsRange) {
  return useQuery({
    queryKey: ['studio', 'analytics', productId, range] as const,
    queryFn: ({ signal }) => apiFetch(`/api/v1/studio/products/${productId}/analytics?range=${range}`, listingAnalyticsSchema, { signal }),
  })
}

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const analyticsContractMatches = {
  analytics: true satisfies Same<ListingAnalytics, components['schemas']['ListingAnalytics']>,
}
