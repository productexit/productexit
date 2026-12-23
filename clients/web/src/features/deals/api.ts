import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { offerSchema } from '../studio/schemas'
import { isDocumentChanged, type DocumentSigningBody, type SigningBody } from './signing'
import { dealResponseSchema, dealsResponseSchema, type AgreementKind, type Deal } from './schemas'

export const dealKeys = {
  list: ['deals', 'list'] as const,
  detail: (id: string) => ['deals', 'detail', id] as const,
  myOffers: ['offers', 'mine'] as const,
}

export function useDeals() {
  return useQuery({
    queryKey: dealKeys.list,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/deals', dealsResponseSchema, { signal })).deals,
  })
}

export function useMyOffers() {
  return useQuery({
    queryKey: dealKeys.myOffers,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/offers', z.object({ offers: z.array(offerSchema) }), { signal })).offers,
  })
}

/** The deal room. Polls so each side sees the other's progress without reloading. */
export function useDeal(id: string) {
  return useQuery({
    queryKey: dealKeys.detail(id),
    queryFn: async ({ signal }) => (await apiFetch(`/api/v1/deals/${id}`, dealResponseSchema, { signal })).deal,
    refetchInterval: 20_000,
  })
}

export type DealAction =
  | { type: 'sign'; kind: AgreementKind; signing: DocumentSigningBody }
  | { type: 'send'; itemId: string; note?: string }
  | { type: 'unsend'; itemId: string }
  | { type: 'confirm'; itemId: string }
  | { type: 'unconfirm'; itemId: string }
  | { type: 'message'; body: string }
  | { type: 'issue'; reason: string }
  | { type: 'escrow' }
  | { type: 'escrowRefresh' }
  | { type: 'loiEdit'; amountCents: number; assets: string; ddDays: number; exclusivityDays: number; targetClose: string; supportDays: number; conditions: string; governingLaw: string; documentHash: string }
  | { type: 'loiSign'; signing: DocumentSigningBody }
  | { type: 'loiProceed' }
  | { type: 'loiConfirm' }
  | { type: 'loiWalkAway'; reason: string }
  | { type: 'exclusivity'; endsOn: string; signing: SigningBody }
  | { type: 'exclusivitySign'; signing: DocumentSigningBody }

function request(dealId: string, action: DealAction): { path: string; body?: unknown } {
  const base = `/api/v1/deals/${dealId}`
  switch (action.type) {
    case 'sign':
      return { path: `${base}/agreements/${action.kind}/sign`, body: action.signing }
    case 'send':
      return { path: `${base}/items/${action.itemId}/send`, body: { note: action.note ?? '' } }
    case 'unsend':
      return { path: `${base}/items/${action.itemId}/unsend` }
    case 'confirm':
      return { path: `${base}/items/${action.itemId}/confirm` }
    case 'unconfirm':
      return { path: `${base}/items/${action.itemId}/unconfirm` }
    case 'message':
      return { path: `${base}/messages`, body: { body: action.body } }
    case 'issue':
      return { path: `${base}/issues`, body: { reason: action.reason } }
    case 'escrow':
      return { path: `${base}/escrow` }
    case 'escrowRefresh':
      return { path: `${base}/escrow/refresh` }
    case 'loiEdit':
      return {
        path: `${base}/loi`,
        body: {
          amountCents: action.amountCents,
          assets: action.assets,
          ddDays: action.ddDays,
          exclusivityDays: action.exclusivityDays,
          targetClose: action.targetClose,
          supportDays: action.supportDays,
          conditions: action.conditions,
          governingLaw: action.governingLaw,
          documentHash: action.documentHash,
        },
      }
    case 'loiSign':
      return { path: `${base}/loi/sign`, body: action.signing }
    case 'loiProceed':
      return { path: `${base}/loi/proceed` }
    case 'loiConfirm':
      return { path: `${base}/loi/proceed/confirm` }
    case 'loiWalkAway':
      return { path: `${base}/loi/walk-away`, body: { reason: action.reason } }
    case 'exclusivity':
      return { path: `${base}/exclusivity`, body: { endsOn: action.endsOn, ...action.signing } }
    case 'exclusivitySign':
      return { path: `${base}/exclusivity/sign`, body: action.signing }
    default: {
      const exhaustive: never = action
      return exhaustive
    }
  }
}

/** Every deal-room action returns the refreshed deal. */
export function useDealAction(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (action: DealAction): Promise<Deal> => {
      const { path, body } = request(dealId, action)
      return (await apiFetch(path, dealResponseSchema, { method: 'POST', body })).deal
    },
    onSuccess: (deal) => {
      qc.setQueryData(dealKeys.detail(dealId), deal)
      void qc.invalidateQueries({ queryKey: dealKeys.list })
    },
    // Show the signer the document as it is now.
    onError: (error) => {
      if (isDocumentChanged(error)) void qc.invalidateQueries({ queryKey: dealKeys.detail(dealId) })
    },
  })
}

/** Fill in (or clear, with an empty value) a blank in the deal agreements. */
export function useSetAgreementField(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ key, value }: { key: string; value: string }): Promise<Deal> =>
      (await apiFetch(`/api/v1/deals/${dealId}/agreement-fields/${encodeURIComponent(key)}`, dealResponseSchema, {
        method: 'PUT',
        body: { value },
      })).deal,
    onSuccess: (deal) => {
      qc.setQueryData(dealKeys.detail(dealId), deal)
    },
  })
}
