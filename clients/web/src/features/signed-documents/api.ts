import { useQuery } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import { signedDocumentsResponseSchema, type SignedDocument } from './schemas'

// PDFs are made in the background, so look again while one is on its way.
const whilePreparing = (documents: SignedDocument[] | undefined) =>
  documents?.some((d) => d.status === 'preparing') ? 15_000 : false

function useSignedDocumentsAt(path: string, enabled: boolean) {
  return useQuery({
    queryKey: ['signed-documents', path],
    enabled,
    queryFn: async ({ signal }) => (await apiFetch(path, signedDocumentsResponseSchema, { signal })).documents,
    refetchInterval: (query) => whilePreparing(query.state.data),
  })
}

/** Every signed document the signed-in user is a party to. */
export function useMySignedDocuments(enabled = true) {
  return useSignedDocumentsAt('/api/v1/me/signed-documents', enabled)
}

/** The signed documents of one deal, for its parties. */
export function useDealSignedDocuments(dealId: string, enabled = true) {
  return useSignedDocumentsAt(`/api/v1/deals/${dealId}/signed-documents`, enabled)
}
