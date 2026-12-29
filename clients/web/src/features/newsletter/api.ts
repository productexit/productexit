import { useMutation, useQuery } from '@tanstack/react-query'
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

const newsletterOverviewSchema = z.object({
  nextIssueRecipients: z.number().int().nonnegative(),
  lastIssue: z.object({ week: z.string(), recipients: z.number().int().nonnegative() }).nullable(),
  sources: z.array(
    z.object({
      source: z.string(),
      active: z.number().int().nonnegative(),
      waiting: z.number().int().nonnegative(),
      unsubscribed: z.number().int().nonnegative(),
    }),
  ),
})

export function useNewsletterOverview() {
  return useQuery({
    queryKey: ['admin', 'newsletter'] as const,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/newsletter', newsletterOverviewSchema, { signal }),
  })
}
