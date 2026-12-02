import { useMutation, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { offerRefSchema } from '../listing/schemas'
import { acceptOfferResponseSchema } from '../studio/schemas'

export type CounterInput = {
  amountCents: number
  inspectionDays: number | null
  supportDays: number | null
  message: string
  termsNote: string
  expiresInDays: number | null
}

const counterResponse = z.object({ offer: offerRefSchema })

/** Refresh everything that shows an offer: listing pages, Studio lists, the buyer's offers and deals. */
function useRefreshOffers() {
  const qc = useQueryClient()
  return () => {
    void qc.invalidateQueries({ queryKey: ['listings', 'detail'] })
    void qc.invalidateQueries({ queryKey: ['offers'] })
    void qc.invalidateQueries({ queryKey: ['studio'] })
    void qc.invalidateQueries({ queryKey: ['deals'] })
  }
}

/** Counter a pending offer: the seller counters a buyer, the buyer counters back. */
export function useCounterOffer(offerId: string) {
  const refresh = useRefreshOffers()
  return useMutation({
    mutationFn: (input: CounterInput) =>
      apiFetch(`/api/v1/offers/${offerId}/counter`, counterResponse, { method: 'POST', body: input }),
    onSuccess: refresh,
  })
}

/** Counter the high bidder of an auction that ended without a sale. */
export function useCounterHighBid(productId: string) {
  const refresh = useRefreshOffers()
  return useMutation({
    mutationFn: (input: CounterInput) =>
      apiFetch(`/api/v1/studio/products/${productId}/listing/counter-high-bid`, counterResponse, { method: 'POST', body: input }),
    onSuccess: refresh,
  })
}

/** The buyer's answers to a seller's counter-offer. Accepting needs no signature: the seller signs in the deal room. */
export function useBuyerResponse(offerId: string) {
  const refresh = useRefreshOffers()
  const accept = useMutation({
    mutationFn: async () =>
      (await apiFetch(`/api/v1/offers/${offerId}/accept`, acceptOfferResponseSchema, { method: 'POST', body: { signedName: '' } })).dealId,
    onSuccess: refresh,
  })
  const decline = useMutation({
    mutationFn: () => apiFetch(`/api/v1/offers/${offerId}/decline`, z.undefined(), { method: 'POST' }),
    onSuccess: refresh,
  })
  const withdraw = useMutation({
    mutationFn: () => apiFetch(`/api/v1/offers/${offerId}/withdraw`, z.undefined(), { method: 'POST' }),
    onSuccess: refresh,
  })
  return { accept, decline, withdraw }
}
