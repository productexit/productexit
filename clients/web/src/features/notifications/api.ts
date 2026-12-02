import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'

const dateTime = z.iso.datetime({ offset: true })

export const notificationSchema = z.object({
  id: z.uuid(),
  kind: z.string(),
  title: z.string(),
  body: z.string(),
  link: z.string(),
  readAt: dateTime.nullable(),
  createdAt: dateTime,
})
export type AppNotification = z.infer<typeof notificationSchema>

const notificationPageSchema = z.object({
  notifications: z.array(notificationSchema),
  nextCursor: z.string(),
})

export const notificationKeys = {
  unread: ['notifications', 'unread'] as const,
  recent: ['notifications', 'recent'] as const,
}

/** Unread notifications: the bell's badge. Polls while signed in, like the messages badge. */
export function useUnreadNotifications() {
  const { status } = useAuth()
  return useQuery({
    queryKey: notificationKeys.unread,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/notifications/unread-count', z.object({ count: z.number().int() }), { signal })).count,
    enabled: status === 'authenticated',
    refetchInterval: 30_000,
  })
}

/** The 20 newest notifications, loaded when the bell is open. */
export function useRecentNotifications(enabled: boolean) {
  return useQuery({
    queryKey: notificationKeys.recent,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/notifications?limit=20', notificationPageSchema, { signal })).notifications,
    enabled,
  })
}

export function useMarkNotificationsRead() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { ids: string[] } | { all: true }) =>
      apiFetch('/api/v1/me/notifications/read', z.undefined(), { method: 'POST', body: input }),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ['notifications'] }),
  })
}
