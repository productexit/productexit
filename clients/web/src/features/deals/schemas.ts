import { z } from 'zod'
import type { components } from '../../lib/generated/openapi-types'

const cents = z.number().int()
const time = z.iso.datetime({ offset: true })

export const dealStatusSchema = z.enum([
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
export const agreementKindSchema = z.enum(['asset_purchase', 'ip_assignment', 'transition_services', 'non_compete_support'])
export type AgreementKind = z.infer<typeof agreementKindSchema>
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
  'inspection_started',
  'issue_raised',
  'escrow_started',
  'escrow_cancelled',
  'escrow_released',
  'escrow_refunded',
  'support',
  'dispute_resolved',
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
  kind: z.enum(['github_repo', 'domain', 'hosting', 'database', 'payment_processor', 'email_list', 'credentials', 'docs', 'social', 'other']),
  code: z.string(),
  title: z.string(),
  detail: z.string(),
  sentAt: time.nullable(),
  sellerNote: z.string(),
  confirmedAt: time.nullable(),
})
export type HandoverItem = z.infer<typeof handoverItemSchema>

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

export const dealSchema = z.object({
  id: z.uuid(),
  reference: z.string(),
  status: dealStatusSchema,
  source: z.enum(['offer', 'auction']),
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
    }),
  ),
  activity: z.array(activitySchema),
  openIssue: z.object({ reason: z.string(), openedByName: z.string(), openedAt: time }).nullable(),
  escrow: escrowSchema.nullable(),
  escrowAvailable: z.boolean(),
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
}
