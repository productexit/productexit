import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'

const time = z.iso.datetime({ offset: true })

export const legalKindSchema = z.enum(['terms', 'privacy', 'fees', 'acceptable_use', 'cookies'])
export type LegalKind = z.infer<typeof legalKindSchema>

/** A kind as it appears in a URL: /legal/acceptable-use. */
export const legalSlug = (kind: LegalKind) => (kind === 'acceptable_use' ? 'acceptable-use' : kind)

const legalSummarySchema = z.object({ kind: legalKindSchema, title: z.string(), version: z.number().int(), effectiveAt: time })
export type LegalSummary = z.infer<typeof legalSummarySchema>

const versionRefSchema = z.object({
  id: z.uuid(),
  version: z.number().int(),
  effectiveAt: time,
  publishedAt: time.nullable(),
  requiresReacceptance: z.boolean(),
})
export type LegalVersionRef = z.infer<typeof versionRefSchema>

const legalDocumentSchema = versionRefSchema.extend({
  kind: legalKindSchema,
  title: z.string(),
  body: z.string(),
  versions: z.array(versionRefSchema),
  current: z.boolean(),
  upcoming: versionRefSchema.nullable(),
})
export type LegalDocument = z.infer<typeof legalDocumentSchema>

const adminLegalSchema = versionRefSchema.extend({
  kind: legalKindSchema,
  title: z.string(),
  body: z.string(),
  renderedBody: z.string(),
  draft: z.boolean(),
})
export type AdminLegalDocument = z.infer<typeof adminLegalSchema>

const pendingSchema = z.object({ id: z.uuid(), kind: legalKindSchema, title: z.string(), version: z.number().int(), effectiveAt: time })
export type PendingLegal = z.infer<typeof pendingSchema>

/** The version in force of every document: the footer links and the signup checkbox. */
export function useLegalList() {
  return useQuery({
    queryKey: ['legal', 'list'],
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/legal', z.object({ documents: z.array(legalSummarySchema) }), { signal }).then((b) => b.documents),
    staleTime: 10 * 60_000,
  })
}

export function useLegalDocument(kind: string, version: number | null) {
  const path = version === null ? `/api/v1/legal/${kind}` : `/api/v1/legal/${kind}/versions/${version}`
  return useQuery({
    queryKey: ['legal', 'document', kind, version],
    queryFn: ({ signal }) => apiFetch(path, z.object({ document: legalDocumentSchema }), { signal }).then((b) => b.document),
  })
}

const pendingKey = ['legal', 'pending'] as const

/** Documents the signed-in user must accept before market actions. */
export function usePendingLegal() {
  const { status } = useAuth()
  return useQuery({
    queryKey: pendingKey,
    enabled: status === 'authenticated',
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/me/legal/pending', z.object({ pending: z.array(pendingSchema) }), { signal }).then((b) => b.pending),
  })
}

export function useAcceptLegal() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (documentIds: string[]) =>
      apiFetch('/api/v1/me/legal/accept', z.undefined(), { method: 'POST', body: { documentIds } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: pendingKey }),
  })
}

export function useRefreshPendingLegal() {
  const queryClient = useQueryClient()
  return () => void queryClient.invalidateQueries({ queryKey: pendingKey })
}

// Admin

const adminKey = ['admin', 'legal'] as const

export function useAdminLegal() {
  return useQuery({
    queryKey: adminKey,
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/admin/legal', z.object({ documents: z.array(adminLegalSchema) }), { signal }).then((b) => b.documents),
  })
}

export function useSaveLegalDraft() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { kind: LegalKind; body: string; effectiveAt: string; requiresReacceptance: boolean }) =>
      apiFetch('/api/v1/admin/legal', z.object({ document: adminLegalSchema }), { method: 'PUT', body: input }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: adminKey }),
  })
}

export function usePublishLegal() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      apiFetch(`/api/v1/admin/legal/${id}/publish`, z.object({ document: adminLegalSchema }), { method: 'POST' }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminKey })
      void queryClient.invalidateQueries({ queryKey: ['legal'] })
    },
  })
}

export function useDiscardLegalDraft() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => apiFetch(`/api/v1/admin/legal/${id}`, z.undefined(), { method: 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: adminKey }),
  })
}
