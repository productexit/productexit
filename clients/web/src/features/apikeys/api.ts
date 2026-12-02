import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { apiFetch } from '../../lib/api'

const time = z.iso.datetime({ offset: true })

export const apiKeySchema = z.object({
  id: z.uuid(),
  name: z.string(),
  owner: z.string(),
  prefix: z.string(),
  scopes: z.array(z.string()),
  rateLimit: z.number().int(),
  createdAt: time,
  lastUsedAt: time.nullable(),
  revokedAt: time.nullable(),
})
export type ApiKey = z.infer<typeof apiKeySchema>

const listSchema = z.object({ keys: z.array(apiKeySchema) })
const issuedSchema = z.object({ key: apiKeySchema, secret: z.string() })

const key = ['admin', 'api-keys'] as const

export function useApiKeys() {
  return useQuery({
    queryKey: key,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/api-keys', listSchema, { signal }).then((r) => r.keys),
  })
}

export function useCreateApiKey() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { name: string; owner: string; rateLimit: number }) =>
      apiFetch('/api/v1/admin/api-keys', issuedSchema, { method: 'POST', body: input }),
    // The secret stays in this mutation's result only, never in the query cache.
    gcTime: 0,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: key }),
  })
}

export function useRevokeApiKey() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => apiFetch(`/api/v1/admin/api-keys/${id}/revoke`, z.undefined(), { method: 'POST' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: key }),
  })
}

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
export const contractMatches = { key: true satisfies Same<ApiKey, components['schemas']['ApiKey']> }
