import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { listingResponseSchema, makeOfferResponseSchema } from './schemas'

export const listingKeys = {
  // Includes auth status: signed-in responses carry the viewer's own offer.
  detail: (id: string, signedIn: boolean) => ['listings', 'detail', id, signedIn] as const,
  myOffers: ['offers', 'mine'] as const,
}

export function useListing(id: string) {
  const { status } = useAuth()
  return useQuery({
    queryKey: listingKeys.detail(id, status === 'authenticated'),
    queryFn: async ({ signal }) => (await apiFetch(`/api/v1/listings/${id}`, listingResponseSchema, { signal })).listing,
    // Wait for the session check so we don't fetch twice on load.
    enabled: status !== 'loading',
    // Keep live auctions fresh so bidders see new bids and extensions.
    refetchInterval: (query) => (query.state.data?.auction?.open ? 15_000 : false),
  })
}

/** Place a bid; the response is the refreshed listing. */
export function usePlaceBid(listingId: string) {
  const qc = useQueryClient()
  const { status } = useAuth()
  return useMutation({
    mutationFn: async (amountCents: number) =>
      (await apiFetch(`/api/v1/listings/${listingId}/bids`, listingResponseSchema, { method: 'POST', body: { amountCents } }))
        .listing,
    onSuccess: (listing) => {
      qc.setQueryData(listingKeys.detail(listingId, status === 'authenticated'), listing)
      void qc.invalidateQueries({ queryKey: ['listings', 'search'] })
    },
  })
}

export function useMakeOffer(listingId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { amountCents: number; message: string }) =>
      apiFetch(`/api/v1/listings/${listingId}/offers`, makeOfferResponseSchema, { method: 'POST', body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['listings', 'detail', listingId] })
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
