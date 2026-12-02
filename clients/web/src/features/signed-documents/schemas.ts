import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'

const time = z.iso.datetime({ offset: true })

export const signedDocumentSchema = z.object({
  id: z.uuid(),
  kind: z.enum(['deal_agreement', 'loi_amendment', 'nda', 'seller_note', 'earnout']),
  agreementKind: z.string(),
  title: z.string(),
  reference: z.string(),
  dealId: z.uuid().nullable(),
  ndaSignatureId: z.uuid().nullable(),
  listingId: z.uuid(),
  role: z.enum(['buyer', 'seller']),
  status: z.enum(['preparing', 'ready']),
  signedAt: time,
  generatedAt: time.nullable(),
  auditRecorded: z.boolean(),
  filename: z.string(),
  sizeBytes: z.number().int(),
  sha256: z.string(),
})
export type SignedDocument = z.infer<typeof signedDocumentSchema>

export const signedDocumentsResponseSchema = z.object({ documents: z.array(signedDocumentSchema) })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  document: true satisfies Same<SignedDocument, Api['ExecutedDocument']>,
}
