import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'

/** Mirrors the server bound: USD 100,000,000.00 in cents. */
export const identityThresholdMaxCents = 10_000_000_000

export const identityThresholdSchema = z.object({
  amountCents: z.number().int(),
  currency: z.literal('USD'),
  label: z.string(),
})
export type IdentityThreshold = z.infer<typeof identityThresholdSchema>

/** Turns whole-dollar text into cents. Returns an error message for anything the server would refuse. */
export function parseThresholdDollars(value: string): { cents: number } | { error: string } {
  const text = value.trim().replaceAll(',', '')
  if (!/^\d+$/.test(text)) return { error: 'Enter a whole number of dollars, or 0 to turn the check off.' }
  const cents = Number(text) * 100
  if (!Number.isSafeInteger(cents) || cents > identityThresholdMaxCents) {
    return { error: 'That amount is too large. The most is $100,000,000.' }
  }
  return { cents }
}

export function useIdentityThreshold() {
  return useQuery({
    queryKey: ['admin', 'identity-threshold'] as const,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/settings/identity-threshold', identityThresholdSchema, { signal }),
  })
}

export function useSetIdentityThreshold() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (amountCents: number) =>
      apiFetch('/api/v1/admin/settings/identity-threshold', identityThresholdSchema, { method: 'PUT', body: { amountCents } }),
    onSuccess: (data) => qc.setQueryData(['admin', 'identity-threshold'], data),
  })
}
