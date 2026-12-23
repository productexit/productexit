import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch, apiFetchBlob } from '../../lib/api'

const time = z.iso.datetime({ offset: true })

// ---- valuation report (epic 23.1) --------------------------------------------

const reportSchema = z.object({
  id: z.uuid(),
  productId: z.uuid(),
  createdAt: time,
  payload: z.object({
    modelVersion: z.string(),
    revenueVerified: z.boolean(),
    lowCents: z.number().int(),
    midCents: z.number().int(),
    highCents: z.number().int(),
    multipleRevenue: z.number(),
    factors: z.array(z.object({ label: z.string(), delta: z.number() })),
    sensitivity: z.object({
      growthBps: z.array(z.number().int()),
      churnBps: z.array(z.number().int()),
      midCents: z.array(z.array(z.number().int())),
    }),
    comparables: z.array(
      z.object({ category: z.string(), stage: z.string(), priceCents: z.number().int(), currency: z.string(), completedOn: time }),
    ),
    recommendations: z.array(z.string()),
    disclaimer: z.string(),
  }),
})
export type ValuationReport = z.infer<typeof reportSchema>

export function useValuationReport(productId: string) {
  return useQuery({
    queryKey: ['valuation-report', productId],
    queryFn: () => apiFetch(`/api/v1/studio/products/${productId}/valuation-report`, reportSchema),
    retry: false,
  })
}

// ---- managed sales (epic 23.3) -------------------------------------------------

export function useManagedThreshold() {
  return useQuery({
    queryKey: ['managed-sale', 'threshold'],
    queryFn: () => apiFetch('/api/v1/managed-sale/threshold', z.object({ minCents: z.number().int(), minByCurrency: z.record(z.string(), z.number().int()) })),
    staleTime: 60 * 60 * 1000,
  })
}

export function useManagedLead(productId: string) {
  return useMutation({
    mutationFn: (message: string) =>
      apiFetch(`/api/v1/studio/products/${productId}/managed-sale-lead`, z.undefined(), { method: 'POST', body: { message } }),
  })
}

export const managedLeadSchema = z.object({
  id: z.uuid(),
  listingId: z.string(),
  productName: z.string(),
  sellerName: z.string(),
  sellerEmail: z.string(),
  askingPriceCents: z.number().int(),
  /** The listing's; empty once the listing is gone. */
  currency: z.string(),
  message: z.string(),
  status: z.enum(['new', 'contacted', 'won', 'closed']),
  createdAt: time,
})
export type ManagedLead = z.infer<typeof managedLeadSchema>

export function useManagedLeads(status: string) {
  return useQuery({
    queryKey: ['admin', 'leads', status],
    queryFn: () => apiFetch(`/api/v1/admin/leads${status ? `?status=${status}` : ''}`, z.object({ items: z.array(managedLeadSchema) })),
  })
}

export function useSetLeadStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: string; status: ManagedLead['status'] }) =>
      apiFetch(`/api/v1/admin/leads/${input.id}/status`, z.undefined(), { method: 'POST', body: { status: input.status } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'leads'] }),
  })
}

export function useManagedTerms() {
  return useMutation({
    mutationFn: (input: { listingId: string; feeBps: number | null; brokerId: string | null }) =>
      apiFetch(`/api/v1/admin/listings/${input.listingId}/managed-terms`, z.undefined(), {
        method: 'PUT',
        body: { feeBps: input.feeBps, brokerId: input.brokerId },
      }),
  })
}

const brokerViewSchema = z.object({
  listingId: z.uuid(),
  listing: z.object({
    productName: z.string(),
    category: z.string(),
    stage: z.string(),
    status: z.string(),
    askingPriceCents: z.number().int(),
    currency: z.string(),
    sellerName: z.string(),
    tagline: z.string(),
  }),
  studio: z.object({
    name: z.string(),
    tagline: z.string(),
    stage: z.string(),
    mrrCents: z.number().int().nullable(),
    revenueVerified: z.boolean(),
    readiness: z.array(z.object({ key: z.string(), done: z.boolean(), detail: z.string(), optional: z.boolean() })),
    listing: z
      .object({ status: z.string(), listingType: z.string(), askingPriceCents: z.number().int(), currentBidCents: z.number().int().nullable(), bidCount: z.number().int() })
      .nullable(),
    offers: z.array(z.object({}).passthrough()),
  }),
  inquiries: z.array(
    z.object({
      conversationId: z.string(),
      buyerName: z.string(),
      lastMessageAt: time,
      messages: z.array(z.object({ senderName: z.string(), body: z.string(), createdAt: time })),
    }),
  ),
})
export type BrokerView = z.infer<typeof brokerViewSchema>

export function useBrokerView(listingId: string) {
  return useQuery({
    queryKey: ['admin', 'managed', listingId],
    queryFn: () => apiFetch(`/api/v1/admin/managed-listings/${listingId}`, brokerViewSchema),
    retry: false,
  })
}

// ---- assisted due diligence (epic 23.2) -----------------------------------------

export const ddReviewSchema = z.object({
  id: z.string(),
  dealId: z.string(),
  status: z.enum(['requested', 'in_progress', 'delivered', 'cancelled']),
  sellerConsentedAt: time.nullable(),
  assigneeName: z.string(),
  deliveredAt: time.nullable(),
  hasDeliverable: z.boolean(),
  createdAt: time,
})
export type DDReview = z.infer<typeof ddReviewSchema>

export function useDDReview(dealId: string) {
  return useQuery({
    queryKey: ['dd-review', dealId],
    queryFn: () => apiFetch(`/api/v1/deals/${dealId}/dd-review`, z.object({ review: ddReviewSchema.nullable() })),
  })
}

export function useRequestDDReview(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (notes: string) =>
      apiFetch(`/api/v1/deals/${dealId}/dd-review`, ddReviewSchema, { method: 'POST', body: { notes } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['dd-review', dealId] }),
  })
}

export function useDDReviewAction(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { action: 'consent' } | { action: 'cancel'; requestId: string }) =>
      input.action === 'consent'
        ? apiFetch(`/api/v1/deals/${dealId}/dd-review/consent`, ddReviewSchema, { method: 'POST' })
        : apiFetch(`/api/v1/service-requests/${input.requestId}/cancel`, z.undefined(), { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['dd-review', dealId] }),
  })
}

export function downloadDeliverable(requestId: string): Promise<Blob> {
  return apiFetchBlob(`/api/v1/service-requests/${requestId}/deliverable`)
}

const serviceRequestSchema = z.object({
  items: z.array(
    z.object({
      id: z.uuid(),
      status: z.enum(['requested', 'in_progress', 'delivered', 'cancelled']),
      assigneeId: z.uuid().nullable(),
      sellerConsentedAt: time.nullable(),
      createdAt: time,
      notes: z.string(),
      buyerName: z.string(),
      assigneeName: z.string(),
      dealNumber: z.number().int(),
    }),
  ),
})
export type ServiceRequest = z.infer<typeof serviceRequestSchema>['items'][number]

export function useServiceRequests(status: string) {
  return useQuery({
    queryKey: ['admin', 'service-requests', status],
    queryFn: () => apiFetch(`/api/v1/admin/service-requests${status ? `?status=${status}` : ''}`, serviceRequestSchema),
  })
}

export function useAssignServiceRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { requestId: string; assigneeId: string }) =>
      apiFetch(`/api/v1/admin/service-requests/${input.requestId}/assign`, z.undefined(), {
        method: 'POST',
        body: { assigneeId: input.assigneeId },
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'service-requests'] }),
  })
}

/** Staff cancel for the buyer. A review nobody started gives the purchase back. */
export function useCancelServiceRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (requestId: string) => apiFetch(`/api/v1/admin/service-requests/${requestId}/cancel`, z.undefined(), { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'service-requests'] }),
  })
}

export function useDeliverReview() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { requestId: string; file: File }) => {
      const form = new FormData()
      form.append('file', input.file)
      return apiFetch(`/api/v1/service-requests/${input.requestId}/deliverable`, z.undefined(), { method: 'POST', form })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'service-requests'] }),
  })
}

const reviewerActivitySchema = z.object({
  items: z.array(z.object({ reviewer: z.string(), file: z.string(), action: z.enum(['view', 'download']), createdAt: time })),
})

/** The seller's log of what assigned reviewers opened (epic 23.2). */
export function useReviewerActivity(productId: string) {
  return useQuery({
    queryKey: ['reviewer-activity', productId],
    queryFn: () => apiFetch(`/api/v1/studio/products/${productId}/reviewer-activity`, reviewerActivitySchema),
  })
}
