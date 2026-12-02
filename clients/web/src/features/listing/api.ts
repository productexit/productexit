import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { visitQuery } from '../analytics/traffic'
import { listingResponseSchema, makeOfferResponseSchema } from './schemas'

/**
 * The eight hex characters that identify a listing in both address forms: the
 * full id (/listings/<uuid>) and a slug (/listings/invoicely-a1b2c3d4). Cache
 * keys use it, so a page opened by slug shares its data with the id-based
 * mutations.
 */
export function listingShortId(ref: string): string {
  const compact = ref.replaceAll('-', '')
  return /^[0-9a-f]{32}$/i.test(compact) ? compact.slice(0, 8).toLowerCase() : (ref.match(/([0-9a-f]{8})$/i)?.[1] ?? ref).toLowerCase()
}

export const listingKeys = {
  // Includes auth status: signed-in responses carry the viewer's own offer.
  // The display currency is part of the key: a converted price is a different response.
  detail: (id: string, signedIn: boolean, displayCurrency = '') =>
    ['listings', 'detail', listingShortId(id), signedIn, displayCurrency] as const,
  myOffers: ['offers', 'mine'] as const,
}

export function useListing(id: string, share = '', displayCurrency = '') {
  const { status } = useAuth()
  return useQuery({
    queryKey: listingKeys.detail(id, status === 'authenticated', displayCurrency),
    queryFn: async ({ signal }) => {
      const params = new URLSearchParams(visitQuery(listingShortId(id)))
      // A seller's early-access link carries the token that opens the page.
      if (share) params.set('share', share)
      if (displayCurrency) params.set('currency', displayCurrency)
      const query = params.size > 0 ? `?${params}` : ''
      return (await apiFetch(`/api/v1/listings/${id}${query}`, listingResponseSchema, { signal })).listing
    },
    // Wait for the session check so we don't fetch twice on load.
    enabled: status !== 'loading',
    // Keep live auctions fresh so bidders see new bids and extensions.
    refetchInterval: (query) => (query.state.data?.auction?.open ? 15_000 : false),
  })
}

/** Place a bid; the response is the refreshed listing. */
/**
 * Place a bid in the listing's currency. The response is the refreshed listing, in the same display
 * currency as the page, so it can replace the cached view directly.
 */
export function usePlaceBid(listingId: string, listingCurrency: string, displayCurrency = '') {
  const qc = useQueryClient()
  const { status } = useAuth()
  return useMutation({
    mutationFn: async (amountCents: number) => {
      const query = displayCurrency ? `?currency=${encodeURIComponent(displayCurrency)}` : ''
      return (
        await apiFetch(`/api/v1/listings/${listingId}/bids${query}`, listingResponseSchema, {
          method: 'POST',
          body: { amountCents, currency: listingCurrency },
        })
      ).listing
    },
    onSuccess: (listing) => {
      qc.setQueryData(listingKeys.detail(listingId, status === 'authenticated', displayCurrency), listing)
    },
  })
}

export function useMakeOffer(listingId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { amountCents: number; message: string; saleType?: 'asset' | 'share'; currency?: string }) =>
      apiFetch(`/api/v1/listings/${listingId}/offers`, makeOfferResponseSchema, { method: 'POST', body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['listings', 'detail', listingShortId(listingId)] })
      void qc.invalidateQueries({ queryKey: listingKeys.myOffers })
    },
  })
}

export function useWithdrawOffer() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (offerId: string) => apiFetch(`/api/v1/offers/${offerId}/withdraw`, z.undefined(), { method: 'POST' }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['listings', 'detail'] })
      void qc.invalidateQueries({ queryKey: listingKeys.myOffers })
    },
  })
}
