import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'

export const accountSettingsSchema = z.object({
  notifyOffers: z.boolean(),
  notifyBids: z.boolean(),
  notifyDeals: z.boolean(),
  notifyMessages: z.boolean(),
  notifyMarketing: z.boolean(),
  notifyWatchlist: z.boolean(),
  notifyReports: z.boolean(),
  timezone: z.string(),
})
export type AccountSettings = z.infer<typeof accountSettingsSchema>

export const accountSettingsKey = ['account', 'settings'] as const

export function useAccountSettings() {
  return useQuery({
    queryKey: accountSettingsKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/settings', accountSettingsSchema, { signal }),
  })
}

export function useUpdateAccountSettings() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: AccountSettings) =>
      apiFetch('/api/v1/me/settings', accountSettingsSchema, { method: 'PUT', body: input }),
    onSuccess: (settings) => queryClient.setQueryData(accountSettingsKey, settings),
  })
}

export function useChangePassword() {
  return useMutation({
    mutationFn: (input: { currentPassword: string; newPassword: string }) =>
      apiFetch('/api/v1/me/password', z.undefined(), { method: 'POST', body: input }),
  })
}
