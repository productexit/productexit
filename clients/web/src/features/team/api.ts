import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import type { BillingProduct } from '../billing/api'

const time = z.iso.datetime({ offset: true })

export const teamRoleSchema = z.enum(['none', 'owner', 'member'])
export type TeamRole = z.infer<typeof teamRoleSchema>

export const teamMemberSchema = z.object({
  userId: z.uuid(),
  displayName: z.string(),
  joinedAt: time,
  active: z.boolean(),
})
export type TeamMember = z.infer<typeof teamMemberSchema>

export const teamInviteSchema = z.object({
  id: z.uuid(),
  email: z.string(),
  createdAt: time,
  expiresAt: time,
})
export type TeamInvite = z.infer<typeof teamInviteSchema>

export const teamStateSchema = z.object({
  role: teamRoleSchema,
  proActive: z.boolean(),
  seats: z.number().int(),
  used: z.number().int(),
  members: z.array(teamMemberSchema),
  invites: z.array(teamInviteSchema),
  ownerName: z.string(),
  active: z.boolean(),
  joinedAt: time.nullable(),
})
export type TeamState = z.infer<typeof teamStateSchema>

const teamResponseSchema = z.object({ team: teamStateSchema })

export const teamKey = ['me', 'team'] as const

/** The signed-in user's team on the Pro buyer membership. */
export function useMyTeam() {
  return useQuery({
    queryKey: teamKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/team', teamResponseSchema, { signal }).then((r) => r.team),
  })
}

/** Team changes can change who is a Pro buyer, so everything is refetched. */
function useTeamMutation<TInput>(fn: (input: TInput) => Promise<unknown>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => queryClient.invalidateQueries(),
  })
}

export function useInviteToTeam() {
  return useTeamMutation((email: string) =>
    apiFetch('/api/v1/me/team/invites', z.object({ invite: teamInviteSchema }), { method: 'POST', body: { email } }),
  )
}

export function useRevokeTeamInvite() {
  return useTeamMutation((inviteId: string) =>
    apiFetch(`/api/v1/me/team/invites/${inviteId}`, z.undefined(), { method: 'DELETE' }),
  )
}

export function useRemoveTeamMember() {
  return useTeamMutation((userId: string) =>
    apiFetch(`/api/v1/me/team/members/${userId}`, z.undefined(), { method: 'DELETE' }),
  )
}

export function useLeaveTeam() {
  return useTeamMutation(() => apiFetch('/api/v1/me/team/leave', z.undefined(), { method: 'POST' }))
}

export function useAcceptTeamInvite() {
  return useTeamMutation((token: string) =>
    apiFetch('/api/v1/team-invites/accept', teamResponseSchema, { method: 'POST', body: { token } }).then((r) => r.team),
  )
}

/** The right a seat add-on grants; catalog entries name it in metadata.grants. */
export const BUYER_PRO_SEAT = 'buyer_pro_seat'

/** How many seats a catalog entry gives (metadata.seats, default 1). */
export function seatsOf(metadata: Record<string, unknown>): number {
  const n = metadata.seats
  return typeof n === 'number' && Number.isInteger(n) && n > 0 ? n : 1
}

/**
 * Seat add-ons that can be bought now: active, priced in Stripe (synced) and
 * granting buyer_pro_seat under metadata.grants or their own key, as the server
 * finds them. Anything else must not be offered.
 */
export function seatAddOnsOnSale(catalog: readonly BillingProduct[]): BillingProduct[] {
  return catalog.filter((p) => {
    const grants = typeof p.metadata.grants === 'string' && p.metadata.grants !== '' ? p.metadata.grants : p.key
    return p.active && p.synced && grants === BUYER_PRO_SEAT && p.metadata.subject !== 'listing'
  })
}
