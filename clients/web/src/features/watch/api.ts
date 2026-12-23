import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { listingSummarySchema } from '../marketplace/schemas'
import { assetTypeSchema, categorySchema } from '../marketplace/schemas'

const watchlistKey = ['watchlist'] as const
const savedKey = ['saved-searches'] as const

/** The signed-in user's watched listings, in any status. */
export function useWatchlist() {
  const { status } = useAuth()
  return useQuery({
    queryKey: watchlistKey,
    enabled: status === 'authenticated',
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/me/watchlist', z.object({ listings: z.array(listingSummarySchema) }), { signal }).then((b) => b.listings),
  })
}

/** The ids on the watchlist, for hearts on cards and listing pages. */
export function useWatchedIds(): Set<string> {
  const list = useWatchlist()
  return new Set(list.data?.map((l) => l.id) ?? [])
}

export function useToggleWatch() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ listingId, watch }: { listingId: string; watch: boolean }) =>
      apiFetch(`/api/v1/listings/${listingId}/watch`, z.undefined(), { method: watch ? 'PUT' : 'DELETE' }),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: watchlistKey })
      void queryClient.invalidateQueries({ queryKey: ['listings', 'detail'] })
    },
  })
}

// ---- saved searches ----

export const alertFrequencySchema = z.enum(['instant', 'daily', 'weekly', 'off'])
export type AlertFrequency = z.infer<typeof alertFrequencySchema>

export const frequencyLabel: Record<AlertFrequency, string> = {
  instant: 'Instantly (Pro)',
  daily: 'Daily digest',
  weekly: 'Weekly digest',
  off: 'No alerts',
}

export const savedQuerySchema = z.object({
  q: z.string().optional(),
  category: z.array(categorySchema).optional(),
  billingModel: z.array(z.string()).optional(),
  assetType: z.array(assetTypeSchema).optional(),
  stage: z.string().optional(),
  listingType: z.string().optional(),
  techStack: z.array(z.string()).optional(),
  minPriceCents: z.number().int().optional(),
  maxPriceCents: z.number().int().optional(),
  /** What the price limits are in. */
  currency: z.string().optional(),
  revenueVerified: z.boolean().optional(),
  codeScanPassed: z.boolean().optional(),
  maxChurnBps: z.number().int().optional(),
  minNrrBps: z.number().int().optional(),
  minGrowthBps: z.number().int().optional(),
  minMarginBps: z.number().int().optional(),
})
export type SavedQuery = z.infer<typeof savedQuerySchema>

export const savedSearchSchema = z.object({
  id: z.uuid(),
  name: z.string(),
  query: savedQuerySchema,
  alertFrequency: alertFrequencySchema,
  lastAlertedAt: z.iso.datetime({ offset: true }).nullable(),
  createdAt: z.iso.datetime({ offset: true }),
  paused: z.boolean(),
})
export type SavedSearch = z.infer<typeof savedSearchSchema>

export function useSavedSearches() {
  const { status } = useAuth()
  return useQuery({
    queryKey: savedKey,
    enabled: status === 'authenticated',
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/me/saved-searches', z.object({ searches: z.array(savedSearchSchema) }), { signal }).then((b) => b.searches),
  })
}

export function useSaveSearch() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { name: string; query: SavedQuery; alertFrequency: AlertFrequency }) =>
      apiFetch('/api/v1/me/saved-searches', z.object({ search: savedSearchSchema }), { method: 'POST', body: input }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: savedKey }),
  })
}

export function useUpdateSavedSearch() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...patch }: { id: string; name?: string; alertFrequency?: AlertFrequency; query?: SavedQuery }) =>
      apiFetch(`/api/v1/me/saved-searches/${id}`, z.object({ search: savedSearchSchema }), { method: 'PATCH', body: patch }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: savedKey }),
  })
}

export function useDeleteSavedSearch() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => apiFetch(`/api/v1/me/saved-searches/${id}`, z.undefined(), { method: 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: savedKey }),
  })
}
