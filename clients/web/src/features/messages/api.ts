import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch, apiFetchBlob } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { conversationSchema, conversationSummarySchema, sentMessageSchema, type ReportReason } from './schemas'

export const messageKeys = {
  all: ['messages'] as const,
  inbox: ['messages', 'inbox'] as const,
  unread: ['messages', 'unread'] as const,
  thread: (id: string) => ['messages', 'thread', id] as const,
}

/** Unread conversations: the notification badge. Polls while signed in. */
export function useUnreadCount() {
  const { status } = useAuth()
  return useQuery({
    queryKey: messageKeys.unread,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/conversations/unread', z.object({ count: z.number().int() }), { signal })).count,
    enabled: status === 'authenticated',
    refetchInterval: 30_000,
  })
}

export function useInbox() {
  return useQuery({
    queryKey: messageKeys.inbox,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/conversations', z.object({ conversations: z.array(conversationSummarySchema) }), { signal }))
        .conversations,
    refetchInterval: 20_000,
  })
}

export function useConversation(id: string | undefined) {
  return useQuery({
    queryKey: messageKeys.thread(id ?? ''),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/conversations/${id}`, z.object({ conversation: conversationSchema }), { signal })).conversation,
    enabled: Boolean(id),
    refetchInterval: 10_000,
  })
}

/** The multipart body for a message: markdown `body` plus any number of `files`. */
export function messageForm(body: string, files: File[]): FormData {
  const form = new FormData()
  form.set('body', body)
  for (const f of files) form.append('files', f)
  return form
}

type Draft = { body: string; files: File[] }

/** Message a listing's seller. Starts a thread, or continues the caller's existing one. */
export function useInquire(listingId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ body, files }: Draft) =>
      apiFetch(`/api/v1/listings/${listingId}/conversations`, sentMessageSchema, { method: 'POST', form: messageForm(body, files) }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: messageKeys.all }),
  })
}

export function useReply(conversationId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ body, files }: Draft) =>
      apiFetch(`/api/v1/conversations/${conversationId}/messages`, sentMessageSchema, {
        method: 'POST',
        form: messageForm(body, files),
      }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: messageKeys.all }),
  })
}

export function useMarkRead() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (conversationId: string) =>
      apiFetch(`/api/v1/conversations/${conversationId}/read`, z.undefined(), { method: 'POST' }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: messageKeys.inbox })
      void qc.invalidateQueries({ queryKey: messageKeys.unread })
    },
  })
}

export function useLikeMessage(conversationId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ messageId, liked }: { messageId: string; liked: boolean }) =>
      apiFetch(`/api/v1/messages/${messageId}/like`, z.undefined(), { method: liked ? 'PUT' : 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: messageKeys.thread(conversationId) }),
  })
}

export function useReportMessage(conversationId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ messageId, reason, details }: { messageId: string; reason: ReportReason; details: string }) =>
      apiFetch(`/api/v1/messages/${messageId}/report`, z.undefined(), { method: 'POST', body: { reason, details } }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: messageKeys.thread(conversationId) }),
  })
}

/** Fetch an attachment with the access token (an <img src> can't send it). */
export function fetchAttachment(id: string): Promise<Blob> {
  return apiFetchBlob(`/api/v1/attachments/${id}`)
}
