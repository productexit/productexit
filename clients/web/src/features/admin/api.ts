import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'
import { platformRoleSchema, type PlatformRole } from '../../lib/schemas'

export const adminUserSchema = z.object({
  id: z.uuid(),
  email: z.email(),
  displayName: z.string(),
  platformRole: platformRoleSchema,
  createdAt: z.iso.datetime({ offset: true }),
})
export type AdminUser = z.infer<typeof adminUserSchema>

export const adminUserListSchema = z.object({
  users: z.array(adminUserSchema),
  total: z.number().int().nonnegative(),
})
export type AdminUserList = z.infer<typeof adminUserListSchema>

const adminUserResponseSchema = z.object({ user: adminUserSchema })

export const adminUsersKey = ['admin', 'users'] as const

export function useAdminUsers(query: string) {
  const params = new URLSearchParams({ limit: '50' })
  if (query) params.set('q', query)
  return useQuery({
    queryKey: [...adminUsersKey, query],
    queryFn: ({ signal }) => apiFetch(`/api/v1/admin/users?${params}`, adminUserListSchema, { signal }),
  })
}

export function useSetPlatformRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { userId: string; platformRole: PlatformRole }) =>
      apiFetch(`/api/v1/admin/users/${input.userId}`, adminUserResponseSchema, {
        method: 'PATCH',
        body: { platformRole: input.platformRole },
      }).then((body) => body.user),
    onMutate: async (input) => {
      await queryClient.cancelQueries({ queryKey: adminUsersKey })
      const previous = queryClient.getQueriesData<AdminUserList>({ queryKey: adminUsersKey })
      queryClient.setQueriesData<AdminUserList>({ queryKey: adminUsersKey }, (current) => {
        if (!current) return current
        return {
          ...current,
          users: current.users.map((user) =>
            user.id === input.userId ? { ...user, platformRole: input.platformRole } : user,
          ),
        }
      })
      return { previous }
    },
    onError: (_error, _input, context) => {
      for (const [key, data] of context?.previous ?? []) {
        queryClient.setQueryData(key, data)
      }
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: adminUsersKey })
    },
  })
}
