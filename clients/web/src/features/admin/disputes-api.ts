import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { dealSchema } from '../deals/schemas'
import { signedDocumentSchema } from '../signed-documents/schemas'

const time = z.iso.datetime({ offset: true })
const party = z.object({ id: z.uuid(), displayName: z.string() })

export const adminDisputeRowSchema = z.object({
  id: z.uuid(),
  dealId: z.uuid(),
  dealReference: z.string(),
  listingId: z.uuid(),
  listingName: z.string(),
  buyer: party,
  seller: party,
  amountCents: z.number().int(),
  currency: z.string(),
  dealStatus: z.string(),
  statusBeforeDispute: z.string().nullable(),
  reason: z.string(),
  openedByName: z.string(),
  status: z.enum(['open', 'resolved']),
  outcome: z.enum(['resume', 'cancel', 'refer_to_escrow']).nullable(),
  resolutionNote: z.string(),
  createdAt: time,
  resolvedAt: time.nullable(),
  escrowStatus: z.string().nullable(),
})
export type AdminDisputeRow = z.infer<typeof adminDisputeRowSchema>

const disputePageSchema = z.object({ disputes: z.array(adminDisputeRowSchema), nextCursor: z.string() })
const partyCheckSchema = z.object({ id: z.uuid(), displayName: z.string(), kycStatus: z.string(), backgroundCheckStatus: z.string() })
export const disputeNoteSchema = z.object({
  id: z.number().int(),
  authorName: z.string(),
  body: z.string(),
  visibility: z.enum(['internal', 'parties']),
  createdAt: time,
})

const adminDisputeDetailSchema = adminDisputeRowSchema.extend({
  deal: dealSchema,
  notes: z.array(disputeNoteSchema),
  buyerCheck: partyCheckSchema,
  sellerCheck: partyCheckSchema,
  canResolve: z.boolean(),
  funded: z.boolean(),
  documents: z.array(signedDocumentSchema),
})
export type AdminDisputeDetail = z.infer<typeof adminDisputeDetailSchema>

export const reportedMessageSchema = z.object({
  messageId: z.uuid(),
  conversationId: z.uuid(),
  listingName: z.string(),
  body: z.string(),
  removed: z.boolean(),
  sentAt: time,
  sender: party,
  senderSuspended: z.boolean(),
  status: z.enum(['open', 'closed']),
  reports: z.array(z.object({ reporterName: z.string(), reason: z.string(), details: z.string(), createdAt: time })),
  context: z.array(z.object({ id: z.uuid(), senderName: z.string(), body: z.string(), sentAt: time, reported: z.boolean() })),
})
export type ReportedMessage = z.infer<typeof reportedMessageSchema>

export function useAdminDisputes(status: '' | 'open' | 'resolved') {
  return useInfiniteQuery({
    queryKey: ['admin', 'disputes', status],
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) => {
      const params = new URLSearchParams()
      if (status) params.set('status', status)
      if (pageParam) params.set('cursor', pageParam)
      return apiFetch(`/api/v1/admin/disputes?${params}`, disputePageSchema, { signal })
    },
    getNextPageParam: (last) => last.nextCursor || undefined,
  })
}

export function useAdminDispute(id: string) {
  return useQuery({
    queryKey: ['admin', 'dispute', id],
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/disputes/${id}`, z.object({ dispute: adminDisputeDetailSchema }), { signal }).then((b) => b.dispute),
  })
}

function useRefreshDisputes() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['admin', 'disputes'] })
    void queryClient.invalidateQueries({ queryKey: ['admin', 'dispute'] })
    void queryClient.invalidateQueries({ queryKey: ['admin', 'queues'] })
  }
}

export function useDisputeActions(disputeId: string) {
  const refresh = useRefreshDisputes()
  return {
    addNote: useMutation({
      mutationFn: (input: { body: string; visibility: 'internal' | 'parties' }) =>
        apiFetch(`/api/v1/admin/disputes/${disputeId}/notes`, z.undefined(), { method: 'POST', body: input }),
      onSuccess: refresh,
    }),
    resolve: useMutation({
      mutationFn: (input: { outcome: 'resume' | 'cancel' | 'refer_to_escrow'; note: string }) =>
        apiFetch(`/api/v1/admin/disputes/${disputeId}/resolve`, z.undefined(), { method: 'POST', body: input }),
      onSuccess: refresh,
    }),
  }
}

export function useReportedMessages(status: 'open' | 'closed') {
  return useQuery({
    queryKey: ['admin', 'message-reports', status],
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/message-reports?status=${status}`, z.object({ reports: z.array(reportedMessageSchema) }), { signal }).then(
        (b) => b.reports,
      ),
  })
}

export function useResolveReport() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { messageId: string; action: 'dismiss' | 'remove_message' | 'suspend_sender'; reason: string }) =>
      apiFetch(`/api/v1/admin/message-reports/${input.messageId}/resolve`, z.undefined(), {
        method: 'POST',
        body: { action: input.action, reason: input.reason },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'message-reports'] })
      void queryClient.invalidateQueries({ queryKey: ['admin', 'queues'] })
    },
  })
}
