import { useQuery } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { apiFetch } from '../../lib/api'
import type { BackgroundCheckStatus } from '../../lib/schemas'

export const publicSettingsSchema = z.object({
  successFeeBps: z.number().int().nonnegative(),
  /** The shortest inspection a counter-offer can ask for (longer for a channel). */
  minInspectionDays: z.number().int().positive().default(7),
  auctionDurationsDays: z.array(z.number().int().positive()),
  loiThresholdCents: z.number().int().nonnegative(),
  /** The letter-of-intent limit in each listing currency; 0 means every offer opens one. */
  loiThresholds: z.record(z.string(), z.number().int().nonnegative()),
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
  backgroundChecks: z.boolean().default(false),
  /** Sellers can approve access on Stripe's page (Connect OAuth). When false they paste a read-only key. */
  stripeConnect: z.boolean().default(false),
  /** YouTube channels can be listed. */
  channelListingsEnabled: z.boolean().default(false),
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

/**
 * Whether to show background checks to this person: once Checkr is set up and
 * the check is on sale, or when they already have one under way or on file.
 */
export function useShowBackgroundChecks(status: BackgroundCheckStatus | undefined): boolean {
  const offered = usePublicSettings().data?.backgroundChecks ?? false
  return offered || (status !== undefined && status !== 'none')
}

/** Whether sellers connect Stripe on Stripe's own page. When false (also until the settings load) they paste a read-only key instead. */
export function useStripeConnectOffered(): boolean {
  return usePublicSettings().data?.stripeConnect ?? false
}

/** Format basis points as a percentage: 500 → "5%", 250 → "2.5%". */
export function formatBps(bps: number, locale?: string): string {
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 2 }).format(bps / 10_000)
}
