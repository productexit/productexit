import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { invitationsSchema, matchSummarySchema, type DeclineReason } from './schemas'

export const matchesKey = (productId: string) => ['studio', 'matches', productId] as const
export const invitationsKey = ['me', 'invitations'] as const

export function useListingMatches(productId: string) {
  return useQuery({
    queryKey: matchesKey(productId),
    queryFn: ({ signal }) => apiFetch(`/api/v1/studio/products/${productId}/matches`, matchSummarySchema, { signal }),
  })
}

export function useInviteBuyers(productId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (count: number) =>
      apiFetch(`/api/v1/studio/products/${productId}/invitations`, matchSummarySchema, { method: 'POST', body: { count } }),
    onSuccess: (summary) => queryClient.setQueryData(matchesKey(productId), summary),
  })
}

export function useInvitations() {
  return useQuery({
    queryKey: invitationsKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/invitations', invitationsSchema, { signal }).then((r) => r.invitations),
  })
}

export function useDeclineInvitation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { id: string; reason: DeclineReason }) =>
      apiFetch(`/api/v1/me/invitations/${input.id}/decline`, z.undefined(), { method: 'POST', body: { reason: input.reason } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: invitationsKey }),
  })
}
