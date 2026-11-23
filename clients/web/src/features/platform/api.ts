import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'

export const publicSettingsSchema = z.object({
  successFeeBps: z.number().int().nonnegative(),
  auctionDurationsDays: z.array(z.number().int().positive()),
})
export type PublicSettings = z.infer<typeof publicSettingsSchema>

/** Runtime platform settings (fee rates, toggles) from platform_settings. */
export function usePublicSettings() {
  return useQuery({
    queryKey: ['platform', 'settings'],
    queryFn: ({ signal }) => apiFetch('/api/v1/settings', publicSettingsSchema, { signal }),
    staleTime: 10 * 60_000,
  })
}

/** Format basis points as a percentage: 500 → "5%", 250 → "2.5%". */
export function formatBps(bps: number, locale?: string): string {
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 2 }).format(bps / 10_000)
}
