import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { assetTypeSchema } from '../marketplace/schemas'

const cents = z.number().int()
const time = z.iso.datetime({ offset: true })

export const dealStatusSchema = z.enum([
  'loi',
  'due_diligence',
  'awaiting_signatures',
  'awaiting_funding',
  'handover_in_progress',
  'inspection',
  'completed',
  'disputed',
  'cancelled',
  'refunded',
])
export type DealStatus = z.infer<typeof dealStatusSchema>
export const dealRoleSchema = z.enum(['buyer', 'seller', 'staff'])
export const agreementKindSchema = z.enum([
  'asset_purchase',
  'ip_assignment',
  'transition_services',
  'non_compete_support',
  'loi',
  'share_purchase',
])
export type AgreementKind = z.infer<typeof agreementKindSchema>
export const saleTypeSchema = z.enum(['asset', 'share'])
export type SaleType = z.infer<typeof saleTypeSchema>
export const handoverKindSchema = z.enum([
  'github_repo',
  'domain',
  'hosting',
  'database',
  'payment_processor',
  'email_list',
  'credentials',
  'docs',
  'social',
  'other',
  'share_transfer',
  'register_update',
  'director_resignations',
])
export type HandoverKind = z.infer<typeof handoverKindSchema>
export const activityKindSchema = z.enum([
  'message',
  'deal_opened',
  'auction_won',
  'agreement_signed',
  'agreements_complete',
  'funded',
  'item_sent',
  'item_unsent',
  'item_confirmed',
  'item_unconfirmed',
  'repo_transfer_verified',
  'inspection_started',
  'issue_raised',
  'escrow_started',
  'escrow_cancelled',
  'escrow_released',
  'escrow_refunded',
  'support',
  'dispute_resolved',
  'loi_edited',
  'loi_signed',
  'loi_executed',
  'exclusivity_proposed',
  'exclusivity_extended',
  'exclusivity_reminder',
  'proceed_requested',
  'proceed_confirmed',
  'deal_walked_away',
  'cancelled_by_staff',
  'agreements_reissued',
  'agreements_updated',
  'agreement_field_set',
])
export type ActivityKind = z.infer<typeof activityKindSchema>

export const escrowStatusSchema = z.enum(['pending', 'funded', 'released', 'refunded', 'cancelled'])
export type EscrowStatus = z.infer<typeof escrowStatusSchema>

export const escrowSchema = z.object({
  provider: z.enum(['escrow_com']),
  transactionId: z.string(),
  reference: z.string(),
  status: escrowStatusSchema,
  buyerAgreed: z.boolean(),
  sellerAgreed: z.boolean(),
  url: z.url({ protocol: /^https$/ }),
  syncedAt: time.nullable(),
  createdAt: time,
})
export type Escrow = z.infer<typeof escrowSchema>

const partySchema = z.object({ id: z.uuid(), displayName: z.string() })

export const dealSummarySchema = z.object({
  id: z.uuid(),
  reference: z.string(),
  productName: z.string(),
  role: dealRoleSchema,
  status: dealStatusSchema,
  amountCents: cents,
  currency: z.string(),
  counterpart: partySchema,
  createdAt: time,
})
export type DealSummary = z.infer<typeof dealSummarySchema>

export const handoverItemSchema = z.object({
  id: z.uuid(),
  kind: handoverKindSchema,
  code: z.string(),
  title: z.string(),
  detail: z.string(),
  sentAt: time.nullable(),
  sellerNote: z.string(),
  confirmedAt: time.nullable(),
})
export type HandoverItem = z.infer<typeof handoverItemSchema>

export const loiSchema = z.object({
  amountCents: cents,
  paymentStructure: z.literal('cash_at_close'),
  assets: z.string(),
  ddDays: z.number().int(),
  exclusivityDays: z.number().int(),
  targetClose: z.string(),
  supportDays: z.number().int(),
  conditions: z.string(),
  governingLaw: z.string(),
  buyerSignedAt: time.nullable(),
  sellerSignedAt: time.nullable(),
  buyerSignedName: z.string(),
  sellerSignedName: z.string(),
  text: z.string(),
  textVersion: z.number().int(),
  documentHash: z.string(),
})
export type LOI = z.infer<typeof loiSchema>

export const loiAmendmentSchema = z.object({
  id: z.uuid(),
  exclusivityEndsAt: time,
  body: z.string(),
  proposedBy: z.enum(['buyer', 'seller']),
  buyerSignedAt: time.nullable(),
  sellerSignedAt: time.nullable(),
  buyerSignedName: z.string(),
  sellerSignedName: z.string(),
  documentHash: z.string(),
})
export type LOIAmendment = z.infer<typeof loiAmendmentSchema>

export const activitySchema = z.object({
  id: z.string(),
  type: z.enum(['message', 'event']),
  kind: activityKindSchema,
  actorName: z.string().nullable(),
  body: z.string(),
  data: z.record(z.string(), z.unknown()),
  createdAt: time,
})
export type Activity = z.infer<typeof activitySchema>

export const agreementBlankSchema = z.object({
  text: z.string(),
  /** party: the parties fill it (fieldKey names the field; without one, on the letter of intent). counsel: needs a lawyer. system: deal data. */
  class: z.enum(['party', 'counsel', 'system']),
  fieldKey: z.string().optional(),
})
export type AgreementBlank = z.infer<typeof agreementBlankSchema>

export const agreementFieldSchema = z.object({
  key: z.string(),
  label: z.string(),
  filler: z.enum(['buyer', 'seller', 'either']),
  multiline: z.boolean(),
  value: z.string(),
  enteredByRole: z.enum(['buyer', 'seller']).nullable(),
  enteredByName: z.string().nullable(),
  updatedAt: time.nullable(),
  agreements: z.array(agreementKindSchema),
  locked: z.boolean(),
})
export type AgreementField = z.infer<typeof agreementFieldSchema>

export const dealSchema = z.object({
  id: z.uuid(),
  assetType: assetTypeSchema,
  reference: z.string(),
  status: dealStatusSchema,
  source: z.enum(['offer', 'auction']),
  saleType: saleTypeSchema,
  /** The part paid through escrow when there is a seller note; null means the whole price. */
  upfrontCents: cents.nullable(),
  viewerRole: dealRoleSchema,
  listingId: z.uuid(),
  productName: z.string(),
  buyer: partySchema,
  seller: partySchema,
  amountCents: cents,
  askingPriceCents: cents,
  currency: z.string(),
  feeBps: z.number().int(),
  feeCents: cents,
  escrowHeldCents: cents,
  inspectionDays: z.number().int(),
  supportDays: z.number().int(),
  nonCompeteMonths: z.number().int(),
  createdAt: time,
  agreementsSignedAt: time.nullable(),
  fundedAt: time.nullable(),
  inspectionStartedAt: time.nullable(),
  inspectionEndsAt: time.nullable(),
  completedAt: time.nullable(),
  items: z.array(handoverItemSchema),
  agreements: z.array(
    z.object({
      kind: agreementKindSchema,
      body: z.string(),
      buyerSignedAt: time.nullable(),
      sellerSignedAt: time.nullable(),
      buyerSignedName: z.string(),
      sellerSignedName: z.string(),
      /** Names the version of body; a signature sends it back. */
      documentHash: z.string(),
      /** [BRACKETED] blanks still in the text. */
      blanks: z.array(agreementBlankSchema),
    }),
  ),
  /** Blanks in the agreements the parties fill in before signing. */
  agreementFields: z.array(agreementFieldSchema),
  /** A document with blanks left can't be signed (production). */
  blanksBlockSigning: z.boolean(),
  activity: z.array(activitySchema),
  openIssue: z.object({ reason: z.string(), openedByName: z.string(), openedAt: time }).nullable(),
  escrow: escrowSchema.nullable(),
  escrowAvailable: z.boolean(),
  usesLoi: z.boolean(),
  loi: loiSchema.nullable(),
  ddEndsAt: time.nullable(),
  exclusivityEndsAt: time.nullable(),
  proceedRequestedAt: time.nullable(),
  openAmendment: loiAmendmentSchema.nullable(),
  saleVisibility: z.enum(['full', 'anonymous', 'hidden']),
  saleVisibilityAnswered: z.boolean(),
  saleIdentityConfidential: z.boolean(),
  caseStudyConsent: z.object({ mine: z.boolean(), theirs: z.boolean() }),
})
export type Deal = z.infer<typeof dealSchema>

export const dealResponseSchema = z.object({ deal: dealSchema })
export const dealsResponseSchema = z.object({ deals: z.array(dealSummarySchema) })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  summary: true satisfies Same<DealSummary, Api['DealSummary']>,
  deal: true satisfies Same<Deal, Api['Deal']>,
  item: true satisfies Same<HandoverItem, Api['HandoverItem']>,
  status: true satisfies Same<DealStatus, Api['DealStatus']>,
  activityKind: true satisfies Same<ActivityKind, Api['ActivityKind']>,
  escrow: true satisfies Same<Escrow, Api['Escrow']>,
  agreementKind: true satisfies Same<AgreementKind, Api['AgreementKind']>,
  handoverKind: true satisfies Same<HandoverKind, Api['HandoverKind']>,
  saleType: true satisfies Same<SaleType, Api['SaleType']>,
  loi: true satisfies Same<LOI, Api['LOI']>,
  amendment: true satisfies Same<LOIAmendment, Api['LOIAmendment']>,
  agreementField: true satisfies Same<AgreementField, Api['AgreementField']>,
  agreementBlank: true satisfies Same<AgreementBlank, Api['AgreementBlank']>,
}
