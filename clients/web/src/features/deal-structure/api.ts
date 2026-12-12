import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import type { components } from '../../lib/generated/openapi-types'
import { dealKeys } from '../deals/api'
import { saleTypeSchema } from '../deals/schemas'
import { isDocumentChanged } from '../deals/signing'

const time = z.iso.datetime({ offset: true }).nullable()

export const structureSchema = z.object({
  saleType: saleTypeSchema,
  disclosure: z.object({ jurisdiction: z.string(), confirmedAt: z.string() }).nullable(),
  sellerNote: z
    .object({
      principalCents: z.number().int(),
      rateBps: z.number().int(),
      termMonths: z.number().int(),
      frequency: z.enum(['monthly', 'quarterly']),
      status: z.enum(['proposed', 'accepted']),
      upfrontCents: z.number().int(),
      deferredFeeCents: z.number().int(),
      acceptedName: z.string(),
      acceptedAt: z.string(),
      buyerSignedName: z.string(),
      buyerSignedAt: z.string(),
      documentText: z.string(),
      documentHash: z.string(),
    })
    .nullable(),
  installments: z.array(
    z.object({
      id: z.uuid(),
      seq: z.number().int(),
      dueOn: z.string(),
      principalCents: z.number().int(),
      interestCents: z.number().int(),
      amountCents: z.number().int(),
      buyerConfirmedAt: time,
      sellerConfirmedAt: time,
      paidAt: time,
    }),
  ),
  earnout: z
    .object({
      kind: z.enum(['revenue_share', 'mrr_target']),
      percentBps: z.number().int().nullable(),
      targetMrrCents: z.number().int().nullable(),
      amountCents: z.number().int().nullable(),
      months: z.number().int(),
      intervalMonths: z.number().int(),
      status: z.enum(['proposed', 'accepted']),
      acceptedAt: time,
      acceptedName: z.string(),
      documentText: z.string(),
      documentHash: z.string(),
    })
    .nullable(),
  measurements: z.array(
    z.object({
      id: z.uuid(),
      seq: z.number().int(),
      measureOn: z.string(),
      status: z.enum(['due', 'measured']),
      mrrCents: z.number().int().nullable(),
      trailingRevenueCents: z.number().int().nullable(),
      achieved: z.boolean().nullable(),
      paymentCents: z.number().int().nullable(),
      buyerConfirmedAt: time,
      sellerConfirmedAt: time,
      paidAt: time,
    }),
  ),
  transitionPlan: z
    .object({
      hoursPerWeek: z.number(),
      durationWeeks: z.number().int(),
      channels: z.array(z.enum(['email', 'call', 'video', 'chat'])),
      tasks: z.array(z.string()),
      hoursAgreed: z.number(),
      hoursUsed: z.number(),
      hoursLogged: z.number(),
    })
    .nullable(),
  supportSessions: z.array(
    z.object({ id: z.uuid(), hours: z.number(), sessionOn: z.string(), notes: z.string(), buyerConfirmedAt: time }),
  ),
})
export type DealStructure = z.infer<typeof structureSchema>

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const contractMatches = {
  structure: true satisfies Same<DealStructure, components['schemas']['DealStructure']>,
}

export const structureKey = (dealId: string) => ['deal-structure', dealId] as const

export function useDealStructure(dealId: string) {
  return useQuery({
    queryKey: structureKey(dealId),
    queryFn: () => apiFetch(`/api/v1/deals/${dealId}/structure`, structureSchema),
  })
}

/** A mutation on a deal's shape. Refreshes the structure and the deal on success, and when a document to sign has changed. */
export function useStructureMutation<TInput>(dealId: string, run: (input: TInput) => { path: string; method: 'PUT' | 'POST'; body?: unknown }) {
  const qc = useQueryClient()
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: structureKey(dealId) })
    void qc.invalidateQueries({ queryKey: dealKeys.detail(dealId) })
  }
  return useMutation({
    mutationFn: (input: TInput) => {
      const { path, method, body } = run(input)
      // Most answer 204; logging a support session answers 201 with its id.
      return apiFetch(path, z.unknown(), { method, body })
    },
    onSuccess: refresh,
    onError: (error) => {
      if (isDocumentChanged(error)) refresh()
    },
  })
}
