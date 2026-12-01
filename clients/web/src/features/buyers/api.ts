import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import type { Category, BillingModel } from '../marketplace/schemas'
import {
  adminProofResponseSchema,
  adminProofsResponseSchema,
  buyerProfileResponseSchema,
  type AdminProof,
  type BuyerType,
} from './schemas'

export const buyerProfileKey = ['me', 'buyer-profile'] as const

export type BuyerProfileUpdate = {
  buyerType: Exclude<BuyerType, ''>
  companyName: string
  about: string
  budgetMinCents: number | null
  budgetMaxCents: number | null
  currency: 'USD'
  categories: Category[]
  businessModels: BillingModel[]
  minMrrCents: number | null
  maxMrrCents: number | null
  acquisitionsCount: number | null
  linkedinUrl: string
  websiteUrl: string
  openToInvitations: boolean
}

export function useBuyerProfile(enabled = true) {
  return useQuery({
    queryKey: buyerProfileKey,
    enabled,
    queryFn: async () => (await apiFetch('/api/v1/me/buyer-profile', buyerProfileResponseSchema)).profile,
  })
}

export function useSaveBuyerProfile() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: BuyerProfileUpdate) =>
      apiFetch('/api/v1/me/buyer-profile', buyerProfileResponseSchema, { method: 'PUT', body: input }),
    onSuccess: (res) => queryClient.setQueryData(buyerProfileKey, res.profile),
  })
}

export function useUploadProof() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (form: FormData) =>
      apiFetch('/api/v1/me/proof-of-funds', buyerProfileResponseSchema, { method: 'POST', form }),
    onSuccess: (res) => queryClient.setQueryData(buyerProfileKey, res.profile),
  })
}

export function useAdminProofs(status: string) {
  return useQuery({
    queryKey: ['admin', 'proof-of-funds', status],
    queryFn: async () => {
      const query = status ? `?status=${encodeURIComponent(status)}` : ''
      return (await apiFetch(`/api/v1/admin/proof-of-funds${query}`, adminProofsResponseSchema)).proofs
    },
  })
}

export function useReviewProof() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: string; decision: 'verified' | 'rejected'; tier?: string; reason?: string }) =>
      apiFetch(`/api/v1/admin/proof-of-funds/${input.id}/review`, adminProofResponseSchema, {
        method: 'POST',
        body: { decision: input.decision, tier: input.tier, reason: input.reason },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin', 'proof-of-funds'] }),
  })
}

export type { AdminProof }
