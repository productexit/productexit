import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'

const time = z.iso.datetime({ offset: true }).nullable()

export const structureSchema = z.object({
  saleType: z.enum(['asset', 'share']),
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
      channels: z.array(z.string()),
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

export const structureKey = (dealId: string) => ['deal-structure', dealId] as const

export function useDealStructure(dealId: string) {
  return useQuery({
    queryKey: structureKey(dealId),
    queryFn: () => apiFetch(`/api/v1/deals/${dealId}/structure`, structureSchema),
  })
}

/** A mutation on a deal's shape. Refreshes the structure and the deal on success. */
export function useStructureMutation<TInput>(dealId: string, run: (input: TInput) => { path: string; method: 'PUT' | 'POST'; body?: unknown }) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: TInput) => {
      const { path, method, body } = run(input)
      return apiFetch(path, z.undefined(), { method, body })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: structureKey(dealId) })
      void qc.invalidateQueries({ queryKey: ['deal', dealId] })
    },
  })
}
