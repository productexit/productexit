import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { categorySchema } from '../marketplace/schemas'

const cents = z.number().int()
const bps = z.number().int()

export const valuationInputsSchema = z.object({
  ttmRevenueCents: cents,
  mrrCents: cents,
  growthBps: bps,
  monthlyChurnBps: bps,
  profitMarginBps: bps,
  ageMonths: z.number().int(),
  ownerHoursPerWeek: z.number().int(),
  topCustomerShareBps: bps,
  category: z.union([categorySchema, z.literal('')]),
  revenueVerified: z.boolean(),
})
export type ValuationInputs = z.infer<typeof valuationInputsSchema>

export const valuationFactorSchema = z.object({ label: z.string(), delta: z.number() })

export const valuationResultSchema = z.object({
  version: z.string(),
  lowCents: cents,
  midCents: cents,
  highCents: cents,
  multipleRevenue: z.number(),
  multipleProfit: z.number().nullable(),
  baseMultiple: z.number(),
  factors: z.array(valuationFactorSchema),
})
export type ValuationResult = z.infer<typeof valuationResultSchema>

export const valuationResponseSchema = z.object({ result: valuationResultSchema })

export const valuationLeadSchema = z.object({
  id: z.uuid(),
  email: z.string(),
  inputs: valuationInputsSchema,
  result: valuationResultSchema,
  consentMarketing: z.boolean(),
  createdAt: z.iso.datetime({ offset: true }),
  convertedUserId: z.uuid().nullable(),
})
export type ValuationLead = z.infer<typeof valuationLeadSchema>
export const valuationLeadsResponseSchema = z.object({ leads: z.array(valuationLeadSchema), total: z.number().int() })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  inputs: true satisfies Same<ValuationInputs, Api['ValuationInputs']>,
  result: true satisfies Same<ValuationResult, Api['ValuationResult']>,
  lead: true satisfies Same<ValuationLead, Api['ValuationLead']>,
}
