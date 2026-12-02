import { useInfiniteQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'

import { apiFetch } from '../../lib/api'

const dateTime = z.iso.datetime({ offset: true })

export const auditEntrySchema = z.object({
  id: z.number().int(),
  actorId: z.uuid().nullable(),
  actorName: z.string(),
  action: z.string(),
  entity: z.string(),
  entityId: z.string(),
  data: z.record(z.string(), z.unknown()),
  createdAt: dateTime,
})
export type AuditEntry = z.infer<typeof auditEntrySchema>

const auditPageSchema = z.object({
  entries: z.array(auditEntrySchema),
  nextCursor: z.string(),
})

export type AuditFilters = {
  actorId: string
  action: string
  entity: string
  entityId: string
  /** Calendar day (YYYY-MM-DD) or an RFC3339 instant. The day starts at local midnight. */
  from: string
  /** Calendar day (YYYY-MM-DD) or an RFC3339 instant. The day is included through local midnight. */
  to: string
}

/** Turns a calendar day into the API's from (inclusive) or to (exclusive) bound. */
function auditBound(value: string, end: boolean): string {
  if (!value) return ''
  if (value.includes('T')) return value
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) return value
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  const local = end ? new Date(year, month - 1, day + 1) : new Date(year, month - 1, day)
  return local.toISOString()
}

export function useAuditLog(filters: AuditFilters) {
  return useInfiniteQuery({
    queryKey: ['admin', 'audit', filters],
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) => {
      const params = new URLSearchParams({ limit: '50' })
      if (filters.actorId) params.set('actorId', filters.actorId)
      if (filters.action) params.set('action', filters.action)
      if (filters.entity) params.set('entity', filters.entity)
      if (filters.entityId) params.set('entityId', filters.entityId)
      const from = auditBound(filters.from, false)
      const to = auditBound(filters.to, true)
      if (from) params.set('from', from)
      if (to) params.set('to', to)
      if (pageParam) params.set('cursor', pageParam)
      return apiFetch(`/api/v1/admin/audit?${params}`, auditPageSchema, { signal })
    },
    getNextPageParam: (last) => last.nextCursor || undefined,
  })
}
