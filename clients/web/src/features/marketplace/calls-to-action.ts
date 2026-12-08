import type { EmptyStateAction } from '../../components/empty-state'
import { useAuth } from '../auth/auth-context'
import { usePublicSettings } from '../platform/api'
import { hasActiveFilters, type MarketplaceFilters } from './filters'

/** Where "List your product" goes: the new-listing form, through signup for a visitor. */
export function useSellAction(label = 'List your product'): EmptyStateAction {
  const auth = useAuth()
  return { to: auth.status === 'authenticated' ? '/studio/listings/new' : '/signup?next=/studio/listings/new', label }
}

export const valuationAction: EmptyStateAction = { to: '/valuation', label: 'Value your business' }

/**
 * How a buyer hears about new listings without an account: the weekly digest,
 * or the waitlist while platform_settings.waitlist_mode is on (the homepage is
 * the waitlist form then). `source` tags the digest signup.
 */
export function useBuyerUpdatesAction(source: string): EmptyStateAction {
  const waitlist = usePublicSettings().data?.waitlistMode ?? false
  return waitlist ? { to: '/', label: 'Join the waitlist' } : { to: `/newsletter?source=${source}`, label: 'Get the weekly digest' }
}

export type ListingsEmptyKind = 'results' | 'no_match' | 'no_supply'

/**
 * Which empty state the listings grid shows. With no filters and no listings
 * the marketplace itself is empty, so the page says what's coming instead of
 * "0 listings"; with filters it's a search that matched nothing.
 */
export function listingsEmptyKind(filters: MarketplaceFilters, count: number): ListingsEmptyKind {
  if (count > 0) return 'results'
  return hasActiveFilters({ ...filters, currency: null }) ? 'no_match' : 'no_supply'
}
