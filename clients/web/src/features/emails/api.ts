import { useEffect, useState } from 'react'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import {
  emailDeliveryListSchema,
  emailDesignViewSchema,
  emailImageSchema,
  emailPreviewSchema,
  emailRequeueSchema,
  emailTemplateListSchema,
  emailTemplateSchema,
  testEmailSchema,
  type Block,
  type EmailDesign,
  type EmailPreview,
  type EmailTemplate,
} from './schemas'

const templatesKey = ['admin', 'email-templates'] as const
const designKey = ['admin', 'email-design'] as const
type TemplateList = z.infer<typeof emailTemplateListSchema>

export type EmailEdit = { key: string; subject: string; blocks: Block[] }

/** The server makes the text version from the blocks, so `body` is only there because older clients send it. */
const editBody = ({ subject, blocks }: EmailEdit) => ({ subject, body: '', blocks })

export function useEmailTemplates() {
  return useQuery({
    queryKey: templatesKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/email-templates', emailTemplateListSchema, { signal }),
  })
}

function useStoreTemplate() {
  const queryClient = useQueryClient()
  return (saved: EmailTemplate) => {
    queryClient.setQueryData<TemplateList>(templatesKey, (list) => list && { ...list, templates: list.templates.map((t) => (t.key === saved.key ? saved : t)) })
    void queryClient.invalidateQueries({ queryKey: [...designKey, 'preview'] })
  }
}

export function useSaveEmailTemplate() {
  const store = useStoreTemplate()
  return useMutation({
    mutationFn: (edit: EmailEdit) => apiFetch(`/api/v1/admin/email-templates/${edit.key}`, emailTemplateSchema, { method: 'PUT', body: editBody(edit) }),
    onSuccess: store,
  })
}

export function useResetEmailTemplate() {
  const store = useStoreTemplate()
  return useMutation({
    mutationFn: (key: string) => apiFetch(`/api/v1/admin/email-templates/${key}`, emailTemplateSchema, { method: 'DELETE' }),
    onSuccess: store,
  })
}

export function useSendTestEmail() {
  return useMutation({
    mutationFn: (edit: EmailEdit) => apiFetch(`/api/v1/admin/email-templates/${edit.key}/test`, testEmailSchema, { method: 'POST', body: editBody(edit) }),
  })
}

/** The value once it has stopped changing for `ms`. */
function useSettled<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), ms)
    return () => clearTimeout(timer)
  }, [value, ms])
  return settled
}

export type Preview = { data: EmailPreview | undefined; error: Error | null; updating: boolean }

/**
 * A preview of unsaved edits, drawn by the server a moment after typing stops.
 * Each version has its own cache key, so a slow older answer can't replace a
 * newer one, and the last good one stays while an edit isn't valid.
 */
function usePreview(queryKey: readonly unknown[], path: string, input: unknown): Preview {
  const body = JSON.stringify(input)
  const settled = useSettled(body, 400)
  const query = useQuery({
    queryKey: [...queryKey, path, settled],
    queryFn: ({ signal }) => apiFetch(path, emailPreviewSchema, { method: 'POST', body: JSON.parse(settled) as unknown, signal }),
    placeholderData: keepPreviousData,
    retry: false,
    gcTime: 60_000,
    refetchOnWindowFocus: false,
  })
  const [last, setLast] = useState<EmailPreview>()
  if (query.data && !query.isPlaceholderData && query.data !== last) setLast(query.data)
  return { data: query.data ?? last, error: query.error, updating: query.isFetching || settled !== body }
}

export function useTemplatePreview(edit: EmailEdit): Preview {
  return usePreview([...templatesKey, 'preview'], `/api/v1/admin/email-templates/${edit.key}/preview`, editBody(edit))
}

export function useDesignPreview(design: EmailDesign, key: string): Preview {
  return usePreview([...designKey, 'preview'], '/api/v1/admin/email-design/preview', { design, key })
}

export function useEmailDesign() {
  return useQuery({ queryKey: designKey, queryFn: ({ signal }) => apiFetch('/api/v1/admin/email-design', emailDesignViewSchema, { signal }) })
}

export function useSaveEmailDesign() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (design: EmailDesign) => apiFetch('/api/v1/admin/email-design', emailDesignViewSchema, { method: 'PUT', body: { design } }),
    onSuccess: (view) => {
      queryClient.setQueryData(designKey, view)
      void queryClient.invalidateQueries({ queryKey: [...templatesKey, 'preview'] })
    },
  })
}

export function useResetEmailDesign() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => apiFetch('/api/v1/admin/email-design', emailDesignViewSchema, { method: 'DELETE' }),
    onSuccess: (view) => {
      queryClient.setQueryData(designKey, view)
      void queryClient.invalidateQueries({ queryKey: [...templatesKey, 'preview'] })
    },
  })
}

export function useSendDesignTest() {
  return useMutation({
    mutationFn: (input: { design: EmailDesign; key: string }) => apiFetch('/api/v1/admin/email-design/test', testEmailSchema, { method: 'POST', body: input }),
  })
}

export function useUploadEmailImage() {
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData()
      form.append('file', file)
      return apiFetch('/api/v1/admin/email-images', emailImageSchema, { method: 'POST', form }).then((r) => r.url)
    },
  })
}

/** The newest outbox rows, optionally for one template. */
export function useEmailDeliveries(template: string) {
  const params = new URLSearchParams()
  if (template) params.set('template', template)
  return useQuery({
    queryKey: ['admin', 'email-deliveries', template],
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/email-deliveries?${params}`, emailDeliveryListSchema, { signal }).then((b) => b.deliveries),
    refetchInterval: 15_000,
  })
}

/**
 * Puts failed outbox emails back in the queue: one or more ids, or every
 * failed email of one template. Only the last seven days' emails move.
 */
export function useRequeueEmails() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { ids: string[] } | { template: string }) =>
      apiFetch('/api/v1/admin/email-deliveries/requeue', emailRequeueSchema, { method: 'POST', body: input }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['admin', 'email-deliveries'] }),
  })
}
