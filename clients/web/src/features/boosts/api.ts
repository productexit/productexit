import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { apiFetch, apiFetchBlob } from '../../lib/api'
import { adminBoostDetailSchema, adminBoostListSchema, metaAdsConnectionSchema, studioBoostSchema, type BoostTab } from './schemas'

// The key starts with 'studio', so the billing return page's invalidation of
// ['studio'] refreshes the card after a boost is paid for.
export const studioBoostKey = (productId: string) => ['studio', 'boost', productId] as const

export function useStudioBoost(productId: string) {
  return useQuery({
    queryKey: studioBoostKey(productId),
    queryFn: ({ signal }) => apiFetch(`/api/v1/studio/products/${productId}/boost`, studioBoostSchema, { signal }),
  })
}

export type BoostCopyInput = { headline: string; primaryText: string }

/** The seller's actions on the current boost; each answers with the whole card. */
export function useStudioBoostAction(productId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (action: { kind: 'approve'; creativeVersion: number } | { kind: 'cancel' } | ({ kind: 'copy' } & BoostCopyInput)) => {
      const base = `/api/v1/studio/products/${productId}/boost`
      switch (action.kind) {
        case 'approve':
          // The version reviewed: a 409 if the ad changed since.
          return apiFetch(`${base}/approve`, studioBoostSchema, { method: 'POST', body: { creativeVersion: action.creativeVersion } })
        case 'cancel':
          return apiFetch(`${base}/cancel`, studioBoostSchema, { method: 'POST' })
        case 'copy':
          return apiFetch(`${base}/copy`, studioBoostSchema, {
            method: 'PUT',
            body: { headline: action.headline, primaryText: action.primaryText },
          })
        default: {
          const exhaustive: never = action
          return exhaustive
        }
      }
    },
    onSuccess: (card) => {
      queryClient.setQueryData(studioBoostKey(productId), card)
      // Paid traffic shows in analytics, and a cancelled boost frees the listing.
      void queryClient.invalidateQueries({ queryKey: ['studio', 'analytics'] })
    },
  })
}

/**
 * Load a creative preview (it needs the bearer token, so not a plain <img src>)
 * into an object URL, released when the URL changes or the component goes.
 */
export function useBoostPreview(url: string | undefined) {
  const [state, setState] = useState<{ url: string | null; failed: boolean; for: string | undefined }>({ url: null, failed: false, for: undefined })
  useEffect(() => {
    if (!url) return
    let revoke: string | null = null
    let cancelled = false
    apiFetchBlob(url)
      .then((blob) => {
        if (cancelled) return
        revoke = URL.createObjectURL(blob)
        setState({ url: revoke, failed: false, for: url })
      })
      .catch(() => {
        if (!cancelled) setState({ url: null, failed: true, for: url })
      })
    return () => {
      cancelled = true
      if (revoke) URL.revokeObjectURL(revoke)
    }
  }, [url])
  // A stale image from the previous URL is not shown while the new one loads.
  return state.for === url ? state : { url: null, failed: false, for: url }
}

// --- Staff ---

const adminKey = ['admin', 'boosts'] as const

export function useAdminBoosts(tab: BoostTab) {
  return useQuery({
    queryKey: [...adminKey, 'list', tab],
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/boosts?tab=${tab}`, adminBoostListSchema, { signal }).then((r) => r.boosts),
  })
}

export const adminBoostKey = (id: string) => [...adminKey, 'detail', id] as const

export function useAdminBoost(id: string) {
  return useQuery({
    queryKey: adminBoostKey(id),
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/boosts/${id}`, adminBoostDetailSchema, { signal }),
  })
}

export type BoostStatsDay = { day: string; impressions: number; reach: number; clicks: number; spendCents: number }

export type AdminBoostAction =
  | { kind: 'approve'; creativeVersion: number }
  | { kind: 'request-changes'; note: string }
  | ({ kind: 'copy' } & BoostCopyInput)
  | { kind: 'reject'; reason: string }
  | { kind: 'launch'; startsAt: string | null; metaCampaignId: string }
  | { kind: 'stats'; days: BoostStatsDay[]; lifetimeReach: number | null }
  | { kind: 'stats-csv'; csv: string; lifetimeReach: number | null }
  | { kind: 'pause'; reason: 'staff' | 'platform_rejected'; note: string }
  | { kind: 'resume' }
  | { kind: 'end'; note: string }
  | { kind: 'sync' }
  | { kind: 'retry' }

function actionRequest(a: AdminBoostAction): { path: string; method: 'POST' | 'PUT'; body?: unknown } {
  switch (a.kind) {
    case 'approve':
      return { path: 'approve', method: 'POST', body: { creativeVersion: a.creativeVersion } }
    case 'request-changes':
      return { path: 'request-changes', method: 'POST', body: { note: a.note } }
    case 'copy':
      return { path: 'copy', method: 'PUT', body: { headline: a.headline, primaryText: a.primaryText } }
    case 'reject':
      return { path: 'reject', method: 'POST', body: { reason: a.reason } }
    case 'launch':
      return { path: 'launch', method: 'POST', body: { startsAt: a.startsAt, metaCampaignId: a.metaCampaignId } }
    case 'stats':
      return { path: 'stats', method: 'POST', body: { days: a.days, lifetimeReach: a.lifetimeReach } }
    case 'stats-csv':
      return { path: 'stats/csv', method: 'POST', body: { csv: a.csv, lifetimeReach: a.lifetimeReach } }
    case 'pause':
      return { path: 'pause', method: 'POST', body: { reason: a.reason, note: a.note } }
    case 'resume':
      return { path: 'resume', method: 'POST' }
    case 'end':
      return { path: 'end', method: 'POST', body: { note: a.note } }
    case 'sync':
      return { path: 'sync', method: 'POST' }
    case 'retry':
      return { path: 'retry', method: 'POST' }
    default: {
      const exhaustive: never = a
      return exhaustive
    }
  }
}

/** An admin action on one boost; each answers with the boost's page. */
export function useAdminBoostAction(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (a: AdminBoostAction) => {
      const { path, method, body } = actionRequest(a)
      return apiFetch(`/api/v1/admin/boosts/${id}/${path}`, adminBoostDetailSchema, { method, body })
    },
    onSuccess: (detail) => {
      queryClient.setQueryData(adminBoostKey(id), detail)
      void queryClient.invalidateQueries({ queryKey: [...adminKey, 'list'] })
      void queryClient.invalidateQueries({ queryKey: ['admin', 'queues'] })
      void queryClient.invalidateQueries({ queryKey: ['admin', 'billing', 'report'] })
    },
  })
}

/** The Meta Marketing API connection (admin only; the server caches the account read for five minutes). */
export function useMetaAdsConnection() {
  return useQuery({
    queryKey: ['admin', 'integrations', 'meta-ads'],
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/integrations/meta-ads', metaAdsConnectionSchema, { signal }),
  })
}
