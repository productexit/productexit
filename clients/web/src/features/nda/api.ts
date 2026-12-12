import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { apiFetch, apiFetchBlob } from '../../lib/api'
import { useDisplayCurrency } from '../currency/use-display-currency'
import { useAuth } from '../auth/auth-context'
import { listingKeys } from '../listing/api'
import { listingResponseSchema } from '../listing/schemas'
import {
  ndaAgreementResponseSchema,
  ndaSignatureResponseSchema,
  ndaSignaturesResponseSchema,
  ndaTemplateResponseSchema,
} from './schemas'
import { isDocumentChanged, type DocumentSigningBody } from '../deals/signing'

export const ndaKeys = {
  template: ['nda', 'template'] as const,
  agreement: (listingId: string) => ['nda', 'agreement', listingId] as const,
  seller: ['studio', 'ndas'] as const,
}

/** The built-in NDA with placeholders, for sellers choosing it. */
export function useNdaTemplate(enabled: boolean) {
  return useQuery({
    queryKey: ndaKeys.template,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/nda/template', ndaTemplateResponseSchema, { signal })).text,
    enabled,
    staleTime: Infinity,
  })
}

/** The NDA a buyer is asked to sign on a listing. */
export function useNdaAgreement(listingId: string, enabled: boolean) {
  return useQuery({
    queryKey: ndaKeys.agreement(listingId),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/listings/${listingId}/nda`, ndaAgreementResponseSchema, { signal })).agreement,
    enabled,
  })
}

/** Sign; the response is the refreshed listing. */
export function useSignNda(listingId: string) {
  const qc = useQueryClient()
  const { status } = useAuth()
  // The response is in the page's display currency, so it replaces the same cached view.
  const displayCurrency = useDisplayCurrency() ?? ''
  const query = displayCurrency ? `?currency=${encodeURIComponent(displayCurrency)}` : ''
  return useMutation({
    mutationFn: async (signing: DocumentSigningBody) =>
      (
        await apiFetch(`/api/v1/listings/${listingId}/nda/sign${query}`, listingResponseSchema, {
          method: 'POST',
          body: signing,
        })
      ).listing,
    onSuccess: (listing) => {
      qc.setQueryData(listingKeys.detail(listingId, status === 'authenticated', displayCurrency), listing)
    },
    // Show the buyer the NDA as it is now.
    onError: (error) => {
      if (isDocumentChanged(error)) void qc.invalidateQueries({ queryKey: ndaKeys.agreement(listingId) })
    },
  })
}

/** NDAs signed on the seller's listings, pending first. */
export function useSellerNdas() {
  return useQuery({
    queryKey: ndaKeys.seller,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/studio/ndas', ndaSignaturesResponseSchema, { signal })).ndas,
  })
}

export function useDecideNda() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, approve }: { id: string; approve: boolean }) =>
      (await apiFetch(`/api/v1/studio/ndas/${id}/${approve ? 'approve' : 'decline'}`, ndaSignatureResponseSchema, { method: 'POST' })).nda,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ndaKeys.seller })
      void qc.invalidateQueries({ queryKey: ['studio', 'product'] })
    },
  })
}

/** Load an authenticated file into an object URL, and release it when no longer needed. */
export function useBlobUrl(path: string, enabled: boolean) {
  const [state, setState] = useState<{ url: string | null; failed: boolean }>({ url: null, failed: false })
  useEffect(() => {
    if (!enabled) return
    let revoke: string | null = null
    let cancelled = false
    apiFetchBlob(path)
      .then((blob) => {
        if (cancelled) return
        revoke = URL.createObjectURL(blob)
        setState({ url: revoke, failed: false })
      })
      .catch(() => {
        if (!cancelled) setState({ url: null, failed: true })
      })
    return () => {
      cancelled = true
      if (revoke) URL.revokeObjectURL(revoke)
    }
  }, [path, enabled])
  return state
}

/** Save an authenticated file to disk. */
export async function downloadFile(path: string, filename: string): Promise<void> {
  const url = URL.createObjectURL(await apiFetchBlob(path))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
