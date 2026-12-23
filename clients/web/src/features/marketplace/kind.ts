import type { MarketplaceFilters } from './filters'
import { assetTypes } from './labels'
import type { AssetType, ListingSort } from './schemas'

/** The marketplace's tabs. Software is every asset type but a channel. */
export type ListingKind = 'all' | 'software' | 'channel'

export const listingKinds: readonly ListingKind[] = ['all', 'software', 'channel']

export const softwareTypes: readonly AssetType[] = assetTypes.filter((t) => t !== 'social_channel')

export function kindLabel(kind: ListingKind): string {
  switch (kind) {
    case 'all':
      return 'Everything'
    case 'software':
      return 'Software'
    case 'channel':
      return 'YouTube channels'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

export function typesOfKind(kind: ListingKind): AssetType[] {
  switch (kind) {
    case 'all':
      return []
    case 'software':
      return [...softwareTypes]
    case 'channel':
      return ['social_channel']
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

/** The tab a set of asset types belongs to: a mix of software and channels is Everything. */
export function kindOf(types: readonly AssetType[]): ListingKind {
  if (types.length === 0) return 'all'
  if (!types.includes('social_channel')) return 'software'
  return types.length === 1 ? 'channel' : 'all'
}

/** Whether every software type is chosen, which is the Software tab with no type picked. */
export function isAllSoftware(types: readonly AssetType[]): boolean {
  return kindOf(types) === 'software' && softwareTypes.every((t) => types.includes(t))
}

/** Sorts that compare SaaS figures, which a channel doesn't have. */
const saasSorts: readonly ListingSort[] = ['mrr_desc', 'profit_desc', 'growth_desc']

export function sortSuits(kind: ListingKind, sort: ListingSort): boolean {
  return kind !== 'channel' || !saasSorts.includes(sort)
}

/** Switch tabs. Filters that can never match a channel are dropped with it, or the tab would look empty. */
export function withKind(filters: MarketplaceFilters, kind: ListingKind): MarketplaceFilters {
  const next = { ...filters, assetTypes: typesOfKind(kind) }
  if (kind !== 'channel') return next
  return {
    ...next,
    billingModels: [],
    techStack: [],
    revenueVerified: false,
    codeScanPassed: false,
    maxChurn: null,
    minNrr: null,
    minGrowth: null,
    minMargin: null,
    sort: sortSuits(kind, filters.sort) ? filters.sort : 'newest',
  }
}
