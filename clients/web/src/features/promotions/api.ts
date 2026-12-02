import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { listingSummarySchema, type Category } from '../marketplace/schemas'
import { billingReportSchema, studioPromotionSchema } from './schemas'

const featuredSchema = z.object({ listings: z.array(listingSummarySchema) })

/** The featured strip: the homepage's, or one category's. The server rotates it every few minutes. */
export function useFeaturedListings(category?: Category) {
  return useQuery({
    queryKey: ['listings', 'featured', category ?? ''] as const,
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/listings/featured${category ? `?category=${category}` : ''}`, featuredSchema, { signal }).then((r) => r.listings),
    staleTime: 5 * 60_000,
  })
}

export const promotionKey = (productId: string) => ['studio', 'promotion', productId] as const

export function usePromotion(productId: string) {
  return useQuery({
    queryKey: promotionKey(productId),
    queryFn: ({ signal }) => apiFetch(`/api/v1/studio/products/${productId}/promotion`, studioPromotionSchema, { signal }),
  })
}

const reportKey = ['admin', 'billing', 'report'] as const

export function useBillingReport() {
  return useQuery({
    queryKey: reportKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/billing/report', billingReportSchema, { signal }),
  })
}

export function useCompleteTask() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, note }: { id: string; note: string }) =>
      apiFetch(`/api/v1/admin/billing/tasks/${id}/complete`, z.undefined(), { method: 'POST', body: { note } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: reportKey }),
  })
}
