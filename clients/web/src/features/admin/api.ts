import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { keepWhileSorting, type Sort } from './sort'
import { platformRoleSchema, type PlatformRole } from '../../lib/schemas'

const dateTime = z.iso.datetime({ offset: true })

export const kycStatusSchema = z.enum(['unverified', 'pending', 'verified', 'rejected'])

export const adminUserSchema = z.object({
  id: z.uuid(),
  email: z.email(),
  displayName: z.string(),
  platformRole: platformRoleSchema,
  kycStatus: kycStatusSchema,
  suspendedAt: dateTime.nullable(),
  suspensionReason: z.string(),
  createdAt: dateTime,
})
export type AdminUser = z.infer<typeof adminUserSchema>

export const adminUserListSchema = z.object({
  users: z.array(adminUserSchema),
  total: z.number().int().nonnegative(),
})
export type AdminUserList = z.infer<typeof adminUserListSchema>

const auditEntrySchema = z.object({
  id: z.number(),
  action: z.string(),
  actorName: z.string(),
  data: z.record(z.string(), z.unknown()),
  createdAt: dateTime,
})
export type AdminAuditEntry = z.infer<typeof auditEntrySchema>

const adminUserDetailSchema = adminUserSchema.extend({
  firstName: z.string(),
  lastName: z.string(),
  backgroundCheckStatus: z.string(),
  identityVerifiedAt: dateTime.nullable(),
  lastSignInAt: dateTime.nullable(),
  listingCount: z.number(),
  offersMade: z.number(),
  dealsAsBuyer: z.number(),
  dealsAsSeller: z.number(),
  activity: z.array(auditEntrySchema),
  emailSuppressedAt: dateTime.nullable(),
  emailSuppressedReason: z.enum(['hard_bounce', 'complaint']).nullable(),
  referralRewardBps: z.number().int().nullable(),
  referralDefaultBps: z.number().int(),
  successFeeWaived: z.boolean(),
  successFeeBps: z.number().int(),
})
export type AdminUserDetail = z.infer<typeof adminUserDetailSchema>

const adminUserResponseSchema = z.object({ user: adminUserSchema })
const adminUserDetailResponseSchema = z.object({ user: adminUserDetailSchema })

const suspensionResultSchema = z.object({
  user: adminUserSchema,
  emailSent: z.boolean(),
  emailError: z.string(),
})
export type SuspensionResult = z.infer<typeof suspensionResultSchema>

export const adminUsersKey = ['admin', 'users'] as const
const adminUserKey = (id: string) => ['admin', 'user', id] as const

export type UserFilters = { query: string; role: PlatformRole | ''; status: 'active' | 'suspended' | '' }

export const userSortColumns = ['name', 'email', 'joined', 'identity', 'status'] as const
export type UserSort = Sort<(typeof userSortColumns)[number]>

const usersPerPage = 50

export function useAdminUsers(filters: UserFilters, sort: UserSort | null = null) {
  const params = new URLSearchParams({ limit: String(usersPerPage) })
  if (filters.query) params.set('q', filters.query)
  if (filters.role) params.set('role', filters.role)
  if (filters.status) params.set('status', filters.status)
  if (sort) {
    params.set('sort', sort.column)
    params.set('order', sort.order)
  }
  return useInfiniteQuery({
    queryKey: [...adminUsersKey, filters, sort],
    placeholderData: keepWhileSorting(filters),
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => apiFetch(`/api/v1/admin/users?${params}&offset=${pageParam}`, adminUserListSchema, { signal }),
    getNextPageParam: (last, pages) => {
      const loaded = pages.length * usersPerPage
      return last.users.length > 0 && loaded < last.total && loaded <= 10_000 ? loaded : undefined
    },
  })
}

export function useAdminUser(id: string) {
  return useQuery({
    queryKey: adminUserKey(id),
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/users/${id}`, adminUserDetailResponseSchema, { signal }).then((body) => body.user),
  })
}

function useRefreshAdminUsers() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['admin', 'users'] })
    void queryClient.invalidateQueries({ queryKey: ['admin', 'user'] })
  }
}

export function useSetPlatformRole() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: (input: { userId: string; platformRole: PlatformRole }) =>
      apiFetch(`/api/v1/admin/users/${input.userId}`, adminUserResponseSchema, {
        method: 'PATCH',
        body: { platformRole: input.platformRole },
      }).then((body) => body.user),
    onSettled: refresh,
  })
}

export function useSuspendUser() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: (input: { userId: string; reason: string }) =>
      apiFetch(`/api/v1/admin/users/${input.userId}/suspend`, suspensionResultSchema, {
        method: 'POST',
        body: { reason: input.reason },
      }),
    onSuccess: refresh,
  })
}

export function useReinstateUser() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: (userId: string) =>
      apiFetch(`/api/v1/admin/users/${userId}/reinstate`, suspensionResultSchema, { method: 'POST' }),
    onSuccess: refresh,
  })
}

export function useClearEmailSuppression() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: (userId: string) =>
      apiFetch(`/api/v1/admin/users/${userId}/email-suppression/clear`, adminUserDetailResponseSchema, {
        method: 'POST',
      }).then((body) => body.user),
    onSuccess: refresh,
  })
}

/** Sets one referrer's negotiated share of the success fee; null returns them to the platform rate. */
export function useSetReferralReward() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: ({ userId, rewardBps }: { userId: string; rewardBps: number | null }) =>
      apiFetch(`/api/v1/admin/users/${userId}/referral-reward`, adminUserDetailResponseSchema, {
        method: 'PUT',
        body: { rewardBps },
      }).then((body) => body.user),
    onSuccess: refresh,
  })
}

/** Waives (or restores) the success fee on deals opened on this seller's listings from now on. */
export function useSetSuccessFeeWaiver() {
  const refresh = useRefreshAdminUsers()
  return useMutation({
    mutationFn: ({ userId, waived }: { userId: string; waived: boolean }) =>
      apiFetch(`/api/v1/admin/users/${userId}/success-fee-waiver`, adminUserDetailResponseSchema, {
        method: 'PUT',
        body: { waived },
      }).then((body) => body.user),
    onSuccess: refresh,
  })
}

// Integrations

const integrationSettingSchema = z.object({
  key: z.string(),
  label: z.string(),
  help: z.string(),
  secret: z.boolean(),
  source: z.enum(['database', 'environment', 'unset']),
  set: z.boolean(),
  value: z.string(),
  hint: z.string(),
})
export type IntegrationSetting = z.infer<typeof integrationSettingSchema>

const integrationListSchema = z.object({
  groups: z.array(
    z.object({
      id: z.string(),
      label: z.string(),
      help: z.string(),
      settings: z.array(integrationSettingSchema),
    }),
  ),
  storageKeyDedicated: z.boolean(),
})
export type IntegrationList = z.infer<typeof integrationListSchema>

const integrationsKey = ['admin', 'integrations'] as const

export function useIntegrations() {
  return useQuery({
    queryKey: integrationsKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/integrations', integrationListSchema, { signal }),
  })
}

export function useSaveIntegrations() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (values: Record<string, string>) =>
      apiFetch('/api/v1/admin/integrations', integrationListSchema, { method: 'PUT', body: { values } }),
    onSuccess: (list) => {
      queryClient.setQueryData(integrationsKey, list)
      // The Meta connection status depends on these values (the server's
      // account cache is keyed by the credentials, so it reads afresh).
      void queryClient.invalidateQueries({ queryKey: [...integrationsKey, 'meta-ads'] })
    },
  })
}

// Email templates

const emailTemplateSchema = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  variables: z.array(z.object({ name: z.string(), help: z.string() })),
  subject: z.string(),
  body: z.string(),
  defaultSubject: z.string(),
  defaultBody: z.string(),
  customized: z.boolean(),
  updatedAt: dateTime.nullable(),
})
export type EmailTemplate = z.infer<typeof emailTemplateSchema>

const emailTemplateListSchema = z.object({
  templates: z.array(emailTemplateSchema),
  emailConfigured: z.boolean(),
})

const emailPreviewSchema = z.object({ subject: z.string(), body: z.string() })
const testEmailSchema = z.object({ sentTo: z.string() })

const templatesKey = ['admin', 'email-templates'] as const

export function useEmailTemplates() {
  return useQuery({
    queryKey: templatesKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/email-templates', emailTemplateListSchema, { signal }),
  })
}

export function useSaveEmailTemplate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { key: string; subject: string; body: string }) =>
      apiFetch(`/api/v1/admin/email-templates/${input.key}`, emailTemplateSchema, {
        method: 'PUT',
        body: { subject: input.subject, body: input.body },
      }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: templatesKey }),
  })
}

export function useResetEmailTemplate() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (key: string) =>
      apiFetch(`/api/v1/admin/email-templates/${key}`, emailTemplateSchema, { method: 'DELETE' }),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: templatesKey }),
  })
}

export function usePreviewEmailTemplate() {
  return useMutation({
    mutationFn: (input: { key: string; subject: string; body: string }) =>
      apiFetch(`/api/v1/admin/email-templates/${input.key}/preview`, emailPreviewSchema, {
        method: 'POST',
        body: { subject: input.subject, body: input.body },
      }),
  })
}

export function useSendTestEmail() {
  return useMutation({
    mutationFn: (input: { key: string; subject: string; body: string }) =>
      apiFetch(`/api/v1/admin/email-templates/${input.key}/test`, testEmailSchema, {
        method: 'POST',
        body: { subject: input.subject, body: input.body },
      }),
  })
}

// Email deliveries

const emailDeliverySchema = z.object({
  id: z.uuid(),
  templateKey: z.string(),
  recipient: z.string(),
  status: z.enum(['pending', 'sent', 'failed', 'skipped']),
  attempts: z.number().int(),
  lastError: z.string(),
  sendAfter: dateTime,
  sentAt: dateTime.nullable(),
  createdAt: dateTime,
})
export type EmailDelivery = z.infer<typeof emailDeliverySchema>

const emailDeliveryListSchema = z.object({ deliveries: z.array(emailDeliverySchema) })

/** The newest outbox rows, optionally for one template. */
export function useEmailDeliveries(template: string) {
  const params = new URLSearchParams()
  if (template) params.set('template', template)
  return useQuery({
    queryKey: ['admin', 'email-deliveries', template],
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/email-deliveries?${params}`, emailDeliveryListSchema, { signal }).then((b) => b.deliveries),
    refetchInterval: 15_000,
  })
}

const emailRequeueSchema = z.object({ requeued: z.number().int() })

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
