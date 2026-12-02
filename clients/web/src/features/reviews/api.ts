import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { dealReviewResponseSchema, reportedReviewSchema, reviewSchema } from './schemas'

export const reviewKeys = {
  deal: (dealId: string) => ['deals', 'review', dealId] as const,
}

const reviewPageSchema = z.object({
  reviews: z.array(reviewSchema),
  nextCursor: z.string().nullable(),
})

/** Further pages of a profile's reviews. Starts only when `enabled`, so the profile's own first page is not fetched twice. */
export function useProfileReviewPages(userId: string, enabled: boolean) {
  return useInfiniteQuery({
    queryKey: ['profile', userId, 'reviews'],
    enabled,
    initialPageParam: '',
    queryFn: async ({ pageParam, signal }) => {
      const query = new URLSearchParams({ limit: '50' })
      if (pageParam) query.set('cursor', pageParam)
      return apiFetch(`/api/v1/profiles/${userId}/reviews?${query.toString()}`, reviewPageSchema, { signal })
    },
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  })
}

export type ReviewInput = {
  rating: number
  accuracy: number | null
  communication: number
  handover: number | null
  body: string
}

export function useDealReview(dealId: string, enabled: boolean) {
  return useQuery({
    queryKey: reviewKeys.deal(dealId),
    enabled,
    queryFn: async ({ signal }) => (await apiFetch(`/api/v1/deals/${dealId}/review`, dealReviewResponseSchema, { signal })).review,
  })
}

/** Writing or answering a review changes the deal panel and anyone's profile. */
function useRefreshReviews(dealId?: string) {
  const queryClient = useQueryClient()
  return () => {
    if (dealId) void queryClient.invalidateQueries({ queryKey: reviewKeys.deal(dealId) })
    void queryClient.invalidateQueries({ queryKey: ['profile'] })
  }
}

export function useSubmitReview(dealId: string) {
  const refresh = useRefreshReviews(dealId)
  return useMutation({
    mutationFn: (input: ReviewInput) => apiFetch(`/api/v1/deals/${dealId}/review`, dealReviewResponseSchema, { method: 'POST', body: input }),
    onSuccess: refresh,
  })
}

export function useReplyToReview(dealId?: string) {
  const refresh = useRefreshReviews(dealId)
  return useMutation({
    mutationFn: (input: { reviewId: string; body: string }) =>
      apiFetch(`/api/v1/reviews/${input.reviewId}/reply`, z.object({ review: reviewSchema }), { method: 'POST', body: { body: input.body } }),
    onSuccess: refresh,
  })
}

export function useReportReview() {
  return useMutation({
    mutationFn: (input: { reviewId: string; reason: string }) =>
      apiFetch(`/api/v1/reviews/${input.reviewId}/report`, z.undefined(), { method: 'POST', body: { reason: input.reason } }),
  })
}

export function useReportedReviews(status: 'open' | 'closed') {
  return useQuery({
    queryKey: ['admin', 'review-reports', status],
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/admin/review-reports?status=${status}`, z.object({ reviews: z.array(reportedReviewSchema) }), { signal })).reviews,
  })
}

export type ReviewDecision =
  | { reviewId: string; action: 'hide'; reason: string }
  | { reviewId: string; action: 'unhide' }
  | { reviewId: string; action: 'dismiss' }

export function useDecideReview() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (d: ReviewDecision) => {
      switch (d.action) {
        case 'hide':
          return apiFetch(`/api/v1/admin/reviews/${d.reviewId}/hide`, z.undefined(), { method: 'POST', body: { reason: d.reason } })
        case 'unhide':
          return apiFetch(`/api/v1/admin/reviews/${d.reviewId}/unhide`, z.undefined(), { method: 'POST' })
        case 'dismiss':
          return apiFetch(`/api/v1/admin/reviews/${d.reviewId}/dismiss-reports`, z.undefined(), { method: 'POST' })
        default: {
          const never: never = d
          return never
        }
      }
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'review-reports'] })
      void queryClient.invalidateQueries({ queryKey: ['admin', 'queues'] })
      void queryClient.invalidateQueries({ queryKey: ['profile'] })
    },
  })
}
