import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'

const kindSchema = z.enum(['weekly_digest', 'listing_weekly_report'])
export type WeeklyEmailKind = z.infer<typeof kindSchema>

const weeklyEmailSchema = z.object({
  kind: kindSchema,
  enabled: z.boolean(),
  weekday: z.number().int().min(0).max(6),
  hour: z.number().int().min(0).max(23),
  recipients: z.number().int().nonnegative(),
})
export type WeeklyEmail = z.infer<typeof weeklyEmailSchema>

const scheduledEmailSchema = z.object({
  id: z.uuid(),
  kind: kindSchema,
  sendAt: z.string(),
  status: z.enum(['scheduled', 'sent', 'missed', 'cancelled']),
  recipients: z.number().int().nonnegative(),
  note: z.string(),
  finishedAt: z.string().nullable(),
})
export type ScheduledEmail = z.infer<typeof scheduledEmailSchema>

const weeklyEmailsSchema = z.object({ emails: z.array(weeklyEmailSchema), sends: z.array(scheduledEmailSchema) })

const path = '/api/v1/admin/weekly-emails'
const queryKey = ['admin', 'weekly-emails'] as const

export function useWeeklyEmails() {
  return useQuery({ queryKey, queryFn: ({ signal }) => apiFetch(path, weeklyEmailsSchema, { signal }) })
}

export function useSetWeeklySchedule(kind: WeeklyEmailKind) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { enabled: boolean; weekday: number; hour: number }) =>
      apiFetch(`${path}/${kind}/schedule`, weeklyEmailsSchema, { method: 'PUT', body }),
    onSuccess: (data) => client.setQueryData(queryKey, data),
  })
}

export function useScheduleEmail(kind: WeeklyEmailKind) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (sendAt: string) => apiFetch(`${path}/${kind}/sends`, scheduledEmailSchema, { method: 'POST', body: { sendAt } }),
    onSuccess: () => client.invalidateQueries({ queryKey }),
  })
}

export function useCancelScheduledEmail() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => apiFetch(`${path}/sends/${id}`, z.undefined(), { method: 'DELETE' }),
    // Also after a refusal: it has gone out meanwhile.
    onSettled: () => client.invalidateQueries({ queryKey }),
  })
}

export function useTestWeeklyEmail(kind: WeeklyEmailKind) {
  return useMutation({
    mutationFn: () => apiFetch(`${path}/${kind}/test`, z.object({ sentTo: z.string(), sample: z.boolean() }), { method: 'POST' }),
  })
}
