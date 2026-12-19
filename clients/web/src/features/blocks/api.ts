import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import type { components } from '../../lib/generated/openapi-types'
import { z } from '../../lib/zod-config'
import { useAuth } from '../auth/auth-context'
import { messageKeys } from '../messages/api'

const blocksKey = ['blocks'] as const

export const blockedPersonSchema = z.object({
  userId: z.uuid(),
  displayName: z.string(),
  avatarUrl: z.string(),
  createdAt: z.iso.datetime({ offset: true }),
})
export type BlockedPerson = z.infer<typeof blockedPersonSchema>

/** The people the signed-in user has blocked. Never who has blocked them. */
export function useBlocks() {
  const { status } = useAuth()
  return useQuery({
    queryKey: blocksKey,
    enabled: status === 'authenticated',
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/me/blocks', z.object({ blocks: z.array(blockedPersonSchema) }), { signal })).blocks,
  })
}

/** Blocks or unblocks someone. It settles once the lists and threads that show it are up to date. */
export function useSetBlocked() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ userId, blocked }: { userId: string; blocked: boolean }) =>
      apiFetch(`/api/v1/me/blocks/${userId}`, z.undefined(), { method: blocked ? 'PUT' : 'DELETE' }),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: blocksKey }),
        qc.invalidateQueries({ queryKey: messageKeys.all }),
      ]),
  })
}

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const contractMatches = {
  person: true satisfies Same<BlockedPerson, components['schemas']['BlockedPerson']>,
}
