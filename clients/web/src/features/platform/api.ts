import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { apiFetch } from '../../lib/api'

export const publicSettingsSchema = z.object({
  successFeeBps: z.number().int().nonnegative(),
  auctionDurationsDays: z.array(z.number().int().positive()),
  loiThresholdCents: z.number().int().nonnegative(),
  earlyAccessHours: z.number().int().nonnegative(),
  freeSavedSearchLimit: z.number().int().nonnegative(),
  freeWatchlistLimit: z.number().int().nonnegative(),
  supportedCurrencies: z.array(z.string()),
  fxRatesAsOf: z.string(),
  waitlistMode: z.boolean(),
  turnstileSiteKey: z.string().default(''),
  escrowFeePayer: z.enum(['buyer', 'seller', 'split']),
  publishRequiresKyc: z.boolean().default(false),
  listingReviewMode: z.enum(['off', 'first_listing', 'all']).default('off'),
})
export type PublicSettings = z.infer<typeof publicSettingsSchema>

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  settings: true satisfies Same<PublicSettings, Api['PublicSettings']>,
}

/** Runtime platform settings (fee rates, toggles) from platform_settings. */
export function usePublicSettings() {
  return useQuery({
    queryKey: ['platform', 'settings'],
    queryFn: ({ signal }) => apiFetch('/api/v1/settings', publicSettingsSchema, { signal }),
    staleTime: 10 * 60_000,
  })
}

/** Public Cloudflare Turnstile site key. Empty when the widget is off. */
export function useTurnstileSiteKey(): string {
  return usePublicSettings().data?.turnstileSiteKey ?? ''
}

/** Format basis points as a percentage: 500 → "5%", 250 → "2.5%". */
export function formatBps(bps: number, locale?: string): string {
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 2 }).format(bps / 10_000)
}
