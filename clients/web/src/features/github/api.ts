import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { dealKeys } from '../deals/api'
import { dealResponseSchema } from '../deals/schemas'
import { githubCallbackSchema, githubSettingsSchema, githubUrlSchema, myGitHubSchema } from './schemas'

export const githubKeys = {
  product: (productId: string) => ['studio', 'github', productId] as const,
  me: ['me', 'github'] as const,
}

const noBody = { method: 'POST' } as const

export function useGitHubSettings(productId: string) {
  return useQuery({
    queryKey: githubKeys.product(productId),
    queryFn: ({ signal }) => apiFetch(`/api/v1/studio/products/${productId}/github`, githubSettingsSchema, { signal }),
  })
}

function useSettingsMutation<V>(productId: string, run: (v: V) => Promise<unknown>) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: run,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: githubKeys.product(productId) })
      void qc.invalidateQueries({ queryKey: ['studio', 'product', productId] })
    },
  })
}

/** Ask for GitHub's install page. The caller sends the browser there. */
export function useGitHubInstallUrl(productId: string) {
  return useMutation({
    mutationFn: async () => (await apiFetch(`/api/v1/studio/products/${productId}/github/install`, githubUrlSchema, noBody)).url,
  })
}

export function useLinkRepo(productId: string) {
  return useSettingsMutation(productId, (v: { installationId: number; repoId: number }) =>
    apiFetch(`/api/v1/studio/products/${productId}/github/repos`, githubSettingsSchema, { method: 'POST', body: v }),
  )
}

export function useUnlinkRepo(productId: string) {
  return useSettingsMutation(productId, (repoId: number) =>
    apiFetch(`/api/v1/studio/products/${productId}/github/repos/${repoId}`, githubSettingsSchema, { method: 'DELETE' }),
  )
}

export function useShowRepoName(productId: string) {
  return useSettingsMutation(productId, (v: { repoId: number; showName: boolean }) =>
    apiFetch(`/api/v1/studio/products/${productId}/github/repos/${v.repoId}`, githubSettingsSchema, {
      method: 'PATCH',
      body: { showName: v.showName },
    }),
  )
}

export function useSyncGitHub(productId: string) {
  return useSettingsMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/github/sync`, githubSettingsSchema, noBody),
  )
}

/** The buyer's own linked GitHub account. */
export function useMyGitHub(enabled = true) {
  return useQuery({
    enabled,
    queryKey: githubKeys.me,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/github', myGitHubSchema, { signal }),
  })
}

export function useStartGitHubLink() {
  return useMutation({
    mutationFn: async () => (await apiFetch('/api/v1/me/github/link', githubUrlSchema, noBody)).url,
  })
}

export function useUnlinkGitHub() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => apiFetch('/api/v1/me/github', z.undefined(), { method: 'DELETE' }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: githubKeys.me }),
  })
}

export function useGitHubCallback() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: { code: string; state: string; installationId?: number }) =>
      apiFetch('/api/v1/integrations/github/callback', githubCallbackSchema, { method: 'POST', body: v }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: githubKeys.me }),
  })
}

/** Ask GitHub who owns the repository and confirm the handover item when it is the buyer's. */
export function useCheckRepoTransfer(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (itemId: string) =>
      (await apiFetch(`/api/v1/deals/${dealId}/items/${itemId}/github-check`, dealResponseSchema, noBody)).deal,
    onSuccess: (deal) => {
      qc.setQueryData(dealKeys.detail(dealId), deal)
      void qc.invalidateQueries({ queryKey: dealKeys.list })
    },
  })
}
