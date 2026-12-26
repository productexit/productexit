import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { keepWhileSorting, type Sort } from './sort'
import { listingStatusSchema } from '../studio/schemas'

const time = z.iso.datetime({ offset: true })
const cents = z.number().int()

export const flagReasonSchema = z.enum([
  'misleading', 'scam', 'prohibited', 'ip', 'other', 'price_high', 'mrr_mismatch', 'domain_unverified', 'new_seller', 'possible_shill', 'party_suspended',
])
export type FlagReason = z.infer<typeof flagReasonSchema>

export const adminListingRowSchema = z.object({
  id: z.uuid(),
  productId: z.uuid(),
  name: z.string(),
  sellerId: z.uuid(),
  sellerName: z.string(),
  status: listingStatusSchema,
  listingType: z.enum(['fixed_price', 'auction']),
  askingPriceCents: cents,
  currency: z.string(),
  publishedAt: time.nullable(),
  submittedAt: time.nullable(),
  createdAt: time,
  offerCount: z.number().int(),
  openFlags: z.number().int(),
  verifications: z.array(z.string()),
})
export type AdminListingRow = z.infer<typeof adminListingRowSchema>

const adminListingPageSchema = z.object({ listings: z.array(adminListingRowSchema), nextCursor: z.string() })

export const listingFlagSchema = z.object({
  id: z.uuid(),
  listingId: z.uuid(),
  source: z.enum(['user', 'system']),
  reason: flagReasonSchema,
  detail: z.string(),
  status: z.enum(['open', 'dismissed', 'actioned']),
  reporterName: z.string(),
  createdAt: time,
  resolvedAt: time.nullable(),
  resolutionNote: z.string(),
})
export type ListingFlag = z.infer<typeof listingFlagSchema>

export const auditEntrySchema = z.object({
  action: z.string(),
  actorName: z.string(),
  data: z.record(z.string(), z.unknown()),
  createdAt: time,
})

export const listingPromotionSchema = z.object({
  endRule: z.enum(['days', 'date', 'until_sold', 'until_removed']),
  endsAt: time.nullable(),
  note: z.string(),
  createdByName: z.string(),
  createdAt: time,
  endedAt: time.nullable(),
  endReason: z.enum(['', 'admin', 'sold', 'removed', 'relisted']),
  active: z.boolean(),
})
export type ListingPromotion = z.infer<typeof listingPromotionSchema>
export type PromotionEndRule = ListingPromotion['endRule']

const adminListingDetailSchema = adminListingRowSchema.extend({
  publicAt: time.nullable(),
  promotion: listingPromotionSchema.nullable(),
  tagline: z.string(),
  description: z.string(),
  category: z.string(),
  websiteUrl: z.string(),
  saleReason: z.string(),
  mrrCents: cents.nullable(),
  removedAt: time.nullable(),
  removalReason: z.string(),
  reviewNote: z.string(),
  sellerCreatedAt: time,
  canAct: z.boolean(),
  flags: z.array(listingFlagSchema),
  offers: z.array(z.object({ id: z.uuid(), buyerName: z.string(), amountCents: cents, status: z.string(), createdAt: time })),
  deals: z.array(
    z.object({ id: z.uuid(), reference: z.string(), status: z.string(), amountCents: cents, buyerName: z.string(), createdAt: time }),
  ),
  signatures: z.array(z.object({ id: z.uuid(), signerName: z.string(), status: z.string(), signedAt: time })),
  history: z.array(auditEntrySchema),
})
export type AdminListingDetail = z.infer<typeof adminListingDetailSchema>

export const staffQueuesSchema = z.object({
  pendingReview: z.number().int(),
  openFlags: z.number().int(),
  openDisputes: z.number().int(),
  openReports: z.number().int(),
  openReviewReports: z.number().int(),
  boostsToReview: z.number().int(),
  boostsNeedRefund: z.number().int(),
})
export type StaffQueues = z.infer<typeof staffQueuesSchema>

export type AdminListingFilters = { status: string; query: string; flagged: boolean }

export const listingSortColumns = ['name', 'seller', 'status', 'price', 'offers', 'flags'] as const
export type ListingSort = Sort<(typeof listingSortColumns)[number]>

export function useAdminListings(filters: AdminListingFilters, sort: ListingSort | null = null) {
  return useInfiniteQuery({
    queryKey: ['admin', 'listings', filters, sort],
    placeholderData: keepWhileSorting(filters),
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) => {
      const params = new URLSearchParams()
      if (filters.status) params.set('status', filters.status)
      if (filters.query) params.set('q', filters.query)
      if (filters.flagged) params.set('flagged', 'true')
      if (sort) {
        params.set('sort', sort.column)
        params.set('order', sort.order)
      }
      if (pageParam) params.set('cursor', pageParam)
      return apiFetch(`/api/v1/admin/listings?${params}`, adminListingPageSchema, { signal })
    },
    getNextPageParam: (last) => last.nextCursor || undefined,
  })
}

export function useAdminListing(id: string) {
  return useQuery({
    queryKey: ['admin', 'listing', id],
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/listings/${id}`, z.object({ listing: adminListingDetailSchema }), { signal }).then((b) => b.listing),
  })
}

export function useStaffQueues() {
  return useQuery({
    queryKey: ['admin', 'queues'],
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/queues', staffQueuesSchema, { signal }),
    refetchInterval: 60_000,
  })
}

function useRefreshListings() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['admin', 'listings'] })
    void queryClient.invalidateQueries({ queryKey: ['admin', 'listing'] })
    void queryClient.invalidateQueries({ queryKey: ['admin', 'queues'] })
  }
}

export function useListingModeration(listingId: string) {
  const refresh = useRefreshListings()
  const post = (action: string, body?: unknown) =>
    apiFetch(`/api/v1/admin/listings/${listingId}/${action}`, z.undefined(), { method: 'POST', body })
  return {
    remove: useMutation({
      mutationFn: (input: { reason: string; notifySeller: boolean; force: boolean; platformFault: boolean }) => post('remove', input),
      onSuccess: refresh,
    }),
    restore: useMutation({ mutationFn: () => post('restore'), onSuccess: refresh }),
    // submittedAt is the version on screen: the server refuses it if the seller has changed the listing since.
    approve: useMutation({ mutationFn: (submittedAt: string | null) => post('approve', { submittedAt }), onSuccess: refresh }),
    requestChanges: useMutation({ mutationFn: (note: string) => post('request-changes', { note }), onSuccess: refresh }),
  }
}

export type SetPromotionInput = {
  endRule: PromotionEndRule
  days?: number
  endsOn?: string
  note: string
  endEarlyAccess: boolean
}

export function useSetListingPromotion(listingId: string) {
  const refresh = useRefreshListings()
  return useMutation({
    mutationFn: (input: SetPromotionInput) =>
      apiFetch(`/api/v1/admin/listings/${listingId}/promotion`, z.undefined(), { method: 'PUT', body: input }),
    onSuccess: refresh,
  })
}

export function useEndListingPromotion(listingId: string) {
  const refresh = useRefreshListings()
  return useMutation({
    mutationFn: () => apiFetch(`/api/v1/admin/listings/${listingId}/promotion`, z.undefined(), { method: 'DELETE' }),
    onSuccess: refresh,
  })
}

export function useShowListingToEveryone(listingId: string) {
  const refresh = useRefreshListings()
  return useMutation({
    mutationFn: () => apiFetch(`/api/v1/admin/listings/${listingId}/show-to-everyone`, z.undefined(), { method: 'POST' }),
    onSuccess: refresh,
  })
}

export function useResolveFlag() {
  const refresh = useRefreshListings()
  return useMutation({
    mutationFn: (input: { flagId: string; status: 'dismissed' | 'actioned'; note: string }) =>
      apiFetch(`/api/v1/admin/listing-flags/${input.flagId}/resolve`, z.undefined(), {
        method: 'POST',
        body: { status: input.status, note: input.note },
      }),
    onSuccess: refresh,
  })
}

export function flagReasonLabel(reason: FlagReason): string {
  switch (reason) {
    case 'misleading':
      return 'Misleading'
    case 'scam':
      return 'Scam'
    case 'prohibited':
      return 'Prohibited business'
    case 'ip':
      return 'IP infringement'
    case 'other':
      return 'Other'
    case 'price_high':
      return 'Price far above revenue'
    case 'mrr_mismatch':
      return 'Self-reported MRR above connected'
    case 'domain_unverified':
      return 'Domain not verified'
    case 'new_seller':
      return 'New seller account'
    case 'possible_shill':
      return 'Possible shill'
    case 'party_suspended':
      return 'Deal party suspended'
    default: {
      const exhaustive: never = reason
      return exhaustive
    }
  }
}

export const reportReasons = ['misleading', 'scam', 'prohibited', 'ip', 'other'] as const

export function useReportListing(listingId: string) {
  return useMutation({
    mutationFn: (input: { reason: (typeof reportReasons)[number]; detail: string }) =>
      apiFetch(`/api/v1/listings/${listingId}/report`, z.undefined(), { method: 'POST', body: input }),
  })
}
