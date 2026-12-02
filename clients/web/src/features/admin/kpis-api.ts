import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'

const count = z.object({ status: z.string(), count: z.number().int() })
const money = z.object({ currency: z.string(), count: z.number().int(), amountCents: z.number().int() })

export const kpiWindowSchema = z.enum(['7d', '30d', '90d'])
export type KpiWindow = z.infer<typeof kpiWindowSchema>

export const adminKpisSchema = z.object({
  window: kpiWindowSchema,
  since: z.iso.datetime({ offset: true }),
  generatedAt: z.iso.datetime({ offset: true }),
  users: z.object({ signups: z.number().int(), total: z.number().int(), verified: z.number().int() }),
  listingsByStatus: z.array(count),
  dealsByStatus: z.array(count),
  gmv: z.array(money),
  escrowSecured: z.array(money),
  billingRevenue: z.array(money),
  successFees: z.array(money),
  outbox: z.object({ failed: z.number().int(), pending: z.number().int(), oldestPendingSeconds: z.number().int().nullable() }),
  queues: z.object({
    pendingReview: z.number().int(),
    openFlags: z.number().int(),
    openDisputes: z.number().int(),
    openReports: z.number().int(),
    openReviewReports: z.number().int(),
  }),
})
export type AdminKpis = z.infer<typeof adminKpisSchema>
export type KpiMoney = z.infer<typeof money>

export function useAdminKpis(window: KpiWindow) {
  return useQuery({
    queryKey: ['admin', 'kpis', window],
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/kpis?window=${window}`, adminKpisSchema, { signal }),
  })
}
