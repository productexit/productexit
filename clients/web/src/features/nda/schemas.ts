import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { buyerSummarySchema } from '../buyers/schemas'

const time = z.iso.datetime({ offset: true })

export const NDA_SECTIONS = ['identity', 'seller', 'description', 'financials', 'traction', 'media', 'tech'] as const
export const ndaSectionSchema = z.enum(NDA_SECTIONS)
export type NDASection = z.infer<typeof ndaSectionSchema>

export const ndaModeSchema = z.enum(['none', 'builtin', 'custom'])
export type NDAMode = z.infer<typeof ndaModeSchema>

const ndaKindSchema = z.enum(['builtin', 'custom'])

export const listingNdaSchema = z.object({
  kind: ndaKindSchema,
  hidden: z.array(ndaSectionSchema),
  unlocked: z.boolean(),
  status: z.enum(['none', 'pending', 'approved', 'declined']),
})
export type ListingNDA = z.infer<typeof listingNdaSchema>

export const studioNdaSchema = z.object({
  mode: ndaModeSchema,
  hidden: z.array(ndaSectionSchema),
  documentName: z.string(),
  pendingCount: z.number().int(),
  /** The blank check of the custom NDA: empty when none is uploaded. */
  documentCheck: z.enum(['', 'unchecked', 'clear', 'blanks', 'unreadable']),
  documentBlanks: z.array(z.string()),
  documentBlanksConfirmed: z.boolean(),
})
export type StudioNDA = z.infer<typeof studioNdaSchema>

export const ndaAgreementSchema = z.object({
  kind: ndaKindSchema,
  text: z.string(),
  documentName: z.string(),
  sellerName: z.string(),
  documentHash: z.string(),
})
export type NDAAgreement = z.infer<typeof ndaAgreementSchema>

export const ndaSignatureSchema = z.object({
  id: z.uuid(),
  productId: z.uuid(),
  productName: z.string(),
  listingId: z.uuid(),
  kind: ndaKindSchema,
  documentName: z.string(),
  agreementText: z.string(),
  signedName: z.string(),
  status: z.enum(['pending', 'approved', 'declined']),
  signedAt: time,
  decidedAt: time.nullable(),
  signer: z.object({
    id: z.uuid(),
    displayName: z.string(),
    headline: z.string(),
    about: z.string(),
    expertise: z.array(z.string()),
    avatarUrl: z.string(),
    memberSince: time,
    identityVerified: z.boolean(),
    backgroundClear: z.boolean(),
    productsBought: z.number().int(),
  }),
  buyer: buyerSummarySchema,
})
export type NDASignature = z.infer<typeof ndaSignatureSchema>

export const ndaTemplateResponseSchema = z.object({ text: z.string() })
export const ndaAgreementResponseSchema = z.object({ agreement: ndaAgreementSchema })
export const ndaSignaturesResponseSchema = z.object({ ndas: z.array(ndaSignatureSchema) })
export const ndaSignatureResponseSchema = z.object({ nda: ndaSignatureSchema })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  listingNda: true satisfies Same<ListingNDA, Api['ListingNDA']>,
  studioNda: true satisfies Same<StudioNDA, Api['StudioNDA']>,
  agreement: true satisfies Same<NDAAgreement, Api['NDAAgreement']>,
  signature: true satisfies Same<NDASignature, Api['NDASignature']>,
}
