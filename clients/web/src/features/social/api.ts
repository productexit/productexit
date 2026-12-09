import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { apiFetch } from '../../lib/api'
import { listingPlanSchema } from '../promotions/schemas'

const time = z.iso.datetime({ offset: true })

export const socialNetworkSchema = z.enum(['facebook_page', 'x'])
export type SocialNetwork = z.infer<typeof socialNetworkSchema>

export const socialPostStatusSchema = z.enum(['pending', 'posted', 'failed', 'deleted', 'skipped'])
export type SocialPostStatus = z.infer<typeof socialPostStatusSchema>

export const adminSocialPostSchema = z.object({
  id: z.uuid(),
  listingId: z.uuid().nullable(),
  listingName: z.string(),
  listingStatus: z.string(),
  network: socialNetworkSchema,
  status: socialPostStatusSchema,
  url: z.string(),
  attempts: z.number().int(),
  lastError: z.string(),
  nextAttemptAt: time,
  postedAt: time.nullable(),
  deleteRequestedAt: time.nullable(),
  deleteReason: z.string(),
  deletedAt: time.nullable(),
  createdAt: time,
  inDoubtAt: time.nullable(),
})
export type AdminSocialPost = z.infer<typeof adminSocialPostSchema>

export const socialAdminViewSchema = z.object({
  settings: z.object({
    enabled: z.boolean(),
    networks: z.array(socialNetworkSchema),
    plans: z.array(listingPlanSchema),
  }),
  networks: z.array(z.object({ network: socialNetworkSchema, enabled: z.boolean(), configured: z.boolean() })),
  posts: z.array(adminSocialPostSchema),
})
export type SocialAdminView = z.infer<typeof socialAdminViewSchema>

const key = ['admin', 'social'] as const

export function useSocialPosts(status: SocialPostStatus | '') {
  return useQuery({
    queryKey: [...key, status],
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/social${status ? `?status=${status}` : ''}`, socialAdminViewSchema, { signal }),
  })
}

/** Retry a failed post, or take a post down (admins). */
export function useSocialAction() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: 'retry' | 'delete' }) =>
      apiFetch(`/api/v1/admin/social/${id}/${action}`, z.undefined(), { method: 'POST' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: key }),
  })
}

export function networkLabel(n: SocialNetwork): string {
  switch (n) {
    case 'facebook_page':
      return 'Facebook Page'
    case 'x':
      return 'X'
    default: {
      const exhaustive: never = n
      return exhaustive
    }
  }
}

export function statusLabel(s: SocialPostStatus, deleteRequested: boolean): string {
  switch (s) {
    case 'pending':
      return 'Waiting to post'
    case 'posted':
      return deleteRequested ? 'Being taken down' : 'Posted'
    case 'failed':
      return deleteRequested ? 'Take-down failed' : 'Failed'
    case 'deleted':
      return 'Taken down'
    case 'skipped':
      return 'Not posted'
    default: {
      const exhaustive: never = s
      return exhaustive
    }
  }
}

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const contractMatches = {
  post: true satisfies Same<AdminSocialPost, components['schemas']['AdminSocialPost']>,
  view: true satisfies Same<SocialAdminView, components['schemas']['SocialAdminView']>,
}
