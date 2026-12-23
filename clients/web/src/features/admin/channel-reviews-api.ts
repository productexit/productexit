import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { components } from '../../lib/generated/openapi-types'
import { apiFetch, apiFetchBlob } from '../../lib/api'
import { z } from '../../lib/zod-config'
import { channelReviewSchema } from '../studio/schemas'

export const adminChannelReviewSchema = channelReviewSchema.extend({
  productId: z.uuid(),
  productName: z.string(),
  channelUrl: z.string(),
  currency: z.string(),
  sellerId: z.uuid(),
  sellerName: z.string(),
  sellerEmail: z.string(),
  /** Other products that claim the same channel. */
  otherProducts: z.number().int(),
})
export type AdminChannelReview = z.infer<typeof adminChannelReviewSchema>

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const contractMatches = {
  review: true satisfies Same<AdminChannelReview, components['schemas']['AdminChannelReview']>,
}

export type ChannelReviewQueue = 'pending' | 'approved' | 'declined'

const reviewsKey = ['admin', 'channel-reviews'] as const
const channelListingsKey = ['admin', 'channel-listings'] as const

export function useAdminChannelReviews(status: ChannelReviewQueue) {
  return useQuery({
    queryKey: [...reviewsKey, status],
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/admin/channel-reviews?status=${status}`, z.object({ reviews: z.array(adminChannelReviewSchema) }), { signal })).reviews,
  })
}

export type ChannelReviewDecision = { decision: 'approve' } | { decision: 'decline'; reason: string }

export function useDecideChannelReview(reviewId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: ChannelReviewDecision) =>
      apiFetch(`/api/v1/admin/channel-reviews/${reviewId}/decision`, z.object({ review: adminChannelReviewSchema }), { method: 'POST', body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: reviewsKey }),
  })
}

/** Save an export to disk. The route needs the access token, so a plain link can't fetch it. */
export async function downloadChannelReviewFile(reviewId: string, file: { id: string; fileName: string }) {
  const url = URL.createObjectURL(await apiFetchBlob(`/api/v1/admin/channel-reviews/${reviewId}/files/${file.id}`))
  const link = document.createElement('a')
  link.href = url
  link.download = file.fileName
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

const channelListingsSchema = z.object({ enabled: z.boolean() })

export function useChannelListingsSetting() {
  return useQuery({
    queryKey: channelListingsKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/settings/channel-listings', channelListingsSchema, { signal }),
  })
}

export function useSetChannelListings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (enabled: boolean) =>
      apiFetch('/api/v1/admin/settings/channel-listings', channelListingsSchema, { method: 'PUT', body: { enabled } }),
    onSuccess: (data) => {
      qc.setQueryData(channelListingsKey, data)
      // The marketplace filter and the new-listing form read it from the public settings.
      void qc.invalidateQueries({ queryKey: ['platform', 'settings'] })
    },
  })
}
