import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch, apiFetchBlob } from '../../lib/api'

export type WaitlistRole = 'buyer' | 'seller' | 'both'

export function useJoinWaitlist() {
  return useMutation({
    mutationFn: (input: { email: string; role: WaitlistRole; source: string; turnstileToken?: string }) =>
      // Accepted whether or not the address was already on the list.
      apiFetch('/api/v1/waitlist', z.object({ status: z.string() }), { method: 'POST', body: input }),
  })
}

const waitlistStatusSchema = z.object({ enabled: z.boolean(), count: z.number().int().nonnegative() })

export function useWaitlistStatus() {
  return useQuery({
    queryKey: ['admin', 'waitlist'],
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/waitlist', waitlistStatusSchema, { signal }),
  })
}

export function useSetWaitlistMode() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (enabled: boolean) =>
      apiFetch('/api/v1/admin/waitlist', waitlistStatusSchema, { method: 'PUT', body: { enabled } }),
    onSuccess: async (data) => {
      qc.setQueryData(['admin', 'waitlist'], data)
      await qc.invalidateQueries({ queryKey: ['platform', 'settings'] })
    },
  })
}

export function useExportWaitlist() {
  return useMutation({
    mutationFn: async () => {
      const blob = await apiFetchBlob('/api/v1/admin/waitlist/export.csv')
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'waitlist.csv'
      a.click()
      URL.revokeObjectURL(url)
    },
  })
}
