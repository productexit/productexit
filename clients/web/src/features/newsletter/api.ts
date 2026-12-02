import { useMutation } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'

export function useSubscribeNewsletter() {
  return useMutation({
    mutationFn: (input: { email: string; source: string; turnstileToken?: string }) =>
      // Accepted whether or not the address was already subscribed.
      apiFetch('/api/v1/newsletter', z.object({ status: z.string() }), { method: 'POST', body: input }),
  })
}

export function useConfirmNewsletter() {
  return useMutation({
    mutationFn: (token: string) => apiFetch('/api/v1/newsletter/confirm', z.undefined(), { method: 'POST', body: { token } }),
  })
}
