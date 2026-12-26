import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch, apiFetchBlob, apiFetchRaw, PASSWORD_PATH } from '../../lib/api'

export const accountSettingsSchema = z.object({
  notifyOffers: z.boolean(),
  notifyBids: z.boolean(),
  notifyDeals: z.boolean(),
  notifyMessages: z.boolean(),
  notifyMarketing: z.boolean(),
  notifyWatchlist: z.boolean(),
  notifyReports: z.boolean(),
  notifyDigest: z.boolean(),
  timezone: z.string(),
  displayCurrency: z.string(),
})
export type AccountSettings = z.infer<typeof accountSettingsSchema>

export const accountSettingsKey = ['account', 'settings'] as const

export function useAccountSettings({ enabled = true }: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: accountSettingsKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/settings', accountSettingsSchema, { signal }),
    enabled,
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
      apiFetch(PASSWORD_PATH, z.undefined(), { method: 'POST', body: input }),
  })
}

const time = z.iso.datetime({ offset: true })

// ---- data export and deletion (epic 26) -------------------------------------

export const exportQueuedSchema = z.object({ id: z.uuid(), status: z.string() })
export const exportStatusSchema = z.object({ id: z.uuid(), status: z.string() })

export function useRequestExport() {
  return useMutation({
    mutationFn: (input: { password: string }) =>
      apiFetch('/api/v1/me/export', exportQueuedSchema, { method: 'POST', body: input }),
  })
}

/** Result of asking for an export: the file once it's ready, otherwise the status. */
export type ExportOutcome = { kind: 'building'; status: string } | { kind: 'ready'; blob: Blob }

export async function fetchExport(id: string): Promise<ExportOutcome> {
  const res = await apiFetchRaw(`/api/v1/me/export/${id}`)
  if (res.status === 202) {
    const body = exportStatusSchema.parse(await res.json())
    return { kind: 'building', status: body.status }
  }
  return { kind: 'ready', blob: await res.blob() }
}

export const scheduledSchema = z.object({ scheduledFor: time })

export function useDeleteAccount() {
  return useMutation({
    mutationFn: (input: { password: string; confirm: string }) =>
      apiFetch('/api/v1/me/delete', scheduledSchema, { method: 'POST', body: input }),
  })
}

// ---- referrals (epic 24) -----------------------------------------------------

export const rewardSchema = z.object({
  id: z.uuid(),
  dealNumber: z.number().int(),
  amountCents: z.number().int(),
  currency: z.string(),
  status: z.enum(['pending', 'approved', 'paid', 'void']),
  availableAt: time,
  paidAt: time.nullable(),
  payoutReference: z.string(),
  createdAt: time,
})
export type Reward = z.infer<typeof rewardSchema>

export const referralSummarySchema = z.object({
  code: z.string(),
  link: z.string(),
  signups: z.number().int(),
  listingsReferred: z.number().int(),
  closedDeals: z.number().int(),
  rewards: z.array(rewardSchema),
  pendingCents: z.number().int(),
  approvedCents: z.number().int(),
  paidCents: z.number().int(),
  /** What is owed in each currency; the three figures above are US dollars only. */
  totals: z
    .array(z.object({ currency: z.string(), pendingCents: z.number().int(), approvedCents: z.number().int(), paidCents: z.number().int() }))
    .default([]),
  taxFormOnFile: z.boolean(),
  w9ThresholdCents: z.number().int(),
  terms: z.object({
    rewardBps: z.number().int(),
    holdDays: z.number().int(),
    exampleSaleCents: z.number().int(),
    rates: z.array(
      z.object({
        plan: z.enum(['basic', 'plus', 'premium']),
        feeBps: z.number().int(),
        exampleFeeCents: z.number().int(),
        exampleRewardCents: z.number().int(),
        exampleKeptCents: z.number().int(),
      }),
    ),
  }),
})
export type ReferralTerms = ReferralSummary['terms']
export type ReferralSummary = z.infer<typeof referralSummarySchema>

export const referralKeys = { mine: ['referrals', 'me'] as const, flagged: ['referrals', 'flagged'] as const }

export function useReferralSummary() {
  return useQuery({ queryKey: referralKeys.mine, queryFn: () => apiFetch('/api/v1/me/referrals', referralSummarySchema) })
}

export function useUploadTaxForm() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData()
      form.append('file', file)
      return apiFetch('/api/v1/me/referrals/tax-form', z.undefined(), { method: 'PUT', form })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: referralKeys.mine }),
  })
}

const flaggedSchema = z.object({
  items: z.array(
    z.object({
      id: z.uuid(),
      referrerId: z.uuid(),
      referredUserId: z.uuid(),
      status: z.string(),
      flags: z.array(z.string()),
      createdAt: time,
      referrerName: z.string(),
      referredName: z.string(),
      referredEmail: z.string(),
    }),
  ),
})
export type FlaggedReferral = z.infer<typeof flaggedSchema>['items'][number]

export function useFlaggedReferrals() {
  return useQuery({ queryKey: referralKeys.flagged, queryFn: () => apiFetch('/api/v1/admin/referrals', flaggedSchema) })
}

const adminRewardSchema = z.object({
  items: z.array(
    z.object({
      id: z.uuid(),
      referrerId: z.uuid(),
      referrerName: z.string(),
      dealNumber: z.number().int(),
      amountCents: z.number().int(),
      currency: z.string(),
      status: z.string(),
      availableAt: time,
      paidAt: time.nullable(),
      payoutReference: z.string(),
      salePriceCents: z.number().int(),
      /** The part of the price the buyer pays the seller later, 0 for none. */
      sellerNoteCents: z.number().int(),
      collectedFeeCents: z.number().int(),
    }),
  ),
})
export type AdminReward = z.infer<typeof adminRewardSchema>['items'][number]

export function useRewardsForPayout(status: 'approved' | 'paid' | 'pending') {
  return useQuery({
    queryKey: ['referrals', 'rewards', status],
    queryFn: () => apiFetch(`/api/v1/admin/referral-rewards?status=${status}`, adminRewardSchema),
  })
}

export function useReferralAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: string; action: 'clear' | 'void' }) =>
      apiFetch(`/api/v1/admin/referrals/${input.id}/${input.action}`, z.undefined(), { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['referrals'] }),
  })
}

export function usePayReward() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: string; reference: string }) =>
      apiFetch(`/api/v1/admin/referral-rewards/${input.id}/pay`, z.undefined(), {
        method: 'POST',
        body: { reference: input.reference },
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['referrals'] }),
  })
}

/** Downloads a referrer's W-9 for an admin. */
export function downloadTaxForm(userId: string): Promise<Blob> {
  return apiFetchBlob(`/api/v1/admin/referrers/${userId}/tax-form`)
}
