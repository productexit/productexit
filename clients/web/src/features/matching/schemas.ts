import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { listingSummarySchema } from '../marketplace/schemas'

const time = z.iso.datetime({ offset: true })

export const declineReasonSchema = z.enum(['price', 'category', 'revenue', 'tech', 'not_buying', 'other'])
export type DeclineReason = z.infer<typeof declineReasonSchema>
export const declineReasons = declineReasonSchema.options

export function declineReasonLabel(reason: DeclineReason): string {
  switch (reason) {
    case 'price':
      return 'The price doesn’t work'
    case 'category':
      return 'Not a market I buy in'
    case 'revenue':
      return 'Revenue doesn’t fit'
    case 'tech':
      return 'The technology doesn’t fit'
    case 'not_buying':
      return 'I’m not buying right now'
    case 'other':
      return 'Another reason'
    default: {
      const exhaustive: never = reason
      return exhaustive
    }
  }
}

export const matchSummarySchema = z.object({
  listingId: z.uuid(),
  matched: z.number().int(),
  invitable: z.number().int(),
  invited: z.number().int(),
  remaining: z.number().int(),
  declined: z.number().int(),
  declineReasons: z.array(z.object({ reason: declineReasonSchema, count: z.number().int() })),
  earlyAccess: z.boolean(),
})
export type MatchSummary = z.infer<typeof matchSummarySchema>

export const invitationSchema = z.object({
  id: z.uuid(),
  createdAt: time,
  declinedAt: time.nullable(),
  declineReason: declineReasonSchema.nullable(),
  listing: listingSummarySchema,
})
export type Invitation = z.infer<typeof invitationSchema>

export const invitationsSchema = z.object({ invitations: z.array(invitationSchema) })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  summary: true satisfies Same<MatchSummary, Api['ListingMatchSummary']>,
  reason: true satisfies Same<DeclineReason, Api['DeclineReason']>,
}
