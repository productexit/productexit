import type { ListingDetail } from './schemas'

/** A year at the listing's current monthly revenue, or null when it has none or keeps it hidden. */
export function annualRevenueCents(listing: ListingDetail): number | null {
  const monthly = listing.assetType === 'social_channel' ? (listing.channel?.monthlyRevenueCents ?? null) : listing.metrics.mrrCents
  return monthly !== null && monthly > 0 ? monthly * 12 : null
}
