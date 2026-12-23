import { billingModelSchema, listingTypeSchema, stageSchema } from '../marketplace/schemas'
import { assetTypeLabel, categoryLabel } from '../marketplace/labels'
import { emptyFilters, type MarketplaceFilters } from '../marketplace/filters'
import type { SavedQuery } from './api'
import { currencySymbol } from '../../lib/format'

/** Marketplace filters in the shape the saved-search API stores (the listings API's own names). */
export function toSavedQuery(f: MarketplaceFilters): SavedQuery {
  const q: SavedQuery = {}
  if (f.q) q.q = f.q
  if (f.categories.length) q.category = f.categories
  if (f.assetTypes.length) q.assetType = f.assetTypes
  if (f.billingModels.length) q.billingModel = f.billingModels
  if (f.stage) q.stage = f.stage
  if (f.listingType) q.listingType = f.listingType
  if (f.techStack.length) q.techStack = f.techStack
  if (f.minPrice) q.minPriceCents = f.minPrice * 100
  if (f.maxPrice) q.maxPriceCents = f.maxPrice * 100
  // The limits mean nothing without the currency they were typed in.
  if (f.currency && (f.minPrice || f.maxPrice)) q.currency = f.currency
  if (f.revenueVerified) q.revenueVerified = true
  if (f.codeScanPassed) q.codeScanPassed = true
  if (f.maxChurn !== null) q.maxChurnBps = Math.round(f.maxChurn * 100)
  if (f.minNrr !== null) q.minNrrBps = Math.round(f.minNrr * 100)
  if (f.minGrowth !== null) q.minGrowthBps = Math.round(f.minGrowth * 100)
  if (f.minMargin !== null) q.minMarginBps = Math.round(f.minMargin * 100)
  return q
}

/** The marketplace filters a saved search stands for, so it can be opened again. */
export function fromSavedQuery(q: SavedQuery): MarketplaceFilters {
  const stage = stageSchema.safeParse(q.stage)
  const listingType = listingTypeSchema.safeParse(q.listingType)
  return {
    ...emptyFilters,
    q: q.q ?? '',
    assetTypes: q.assetType ?? [],
    categories: q.category ?? [],
    billingModels: (q.billingModel ?? []).flatMap((b) => {
      const parsed = billingModelSchema.safeParse(b)
      return parsed.success ? [parsed.data] : []
    }),
    stage: stage.success ? stage.data : null,
    listingType: listingType.success ? listingType.data : null,
    minPrice: q.minPriceCents ? Math.round(q.minPriceCents / 100) : null,
    maxPrice: q.maxPriceCents ? Math.round(q.maxPriceCents / 100) : null,
    currency: q.currency ?? null,
    revenueVerified: q.revenueVerified ?? false,
    codeScanPassed: q.codeScanPassed ?? false,
    maxChurn: q.maxChurnBps === undefined ? null : q.maxChurnBps / 100,
    minNrr: q.minNrrBps === undefined ? null : q.minNrrBps / 100,
    minGrowth: q.minGrowthBps === undefined ? null : q.minGrowthBps / 100,
    minMargin: q.minMarginBps === undefined ? null : q.minMarginBps / 100,
    techStack: q.techStack ?? [],
  }
}


/** A readable default name: "Developer tools · $10k–$50k · Verified revenue". */
export function defaultSearchName(f: MarketplaceFilters): string {
  const symbol = currencySymbol(f.currency || 'USD')
  const short = (n: number) => symbol + (n >= 1000 ? `${Math.round(n / 1000)}k` : n)
  const parts: string[] = []
  if (f.q) parts.push(`“${f.q}”`)
  if (f.assetTypes.length) parts.push(f.assetTypes.map(assetTypeLabel).join(', '))
  if (f.categories.length) parts.push(f.categories.map(categoryLabel).join(', '))
  if (f.stage) parts.push(f.stage === 'pre_revenue' ? 'Pre-revenue' : 'Post-revenue')
  if (f.minPrice && f.maxPrice) parts.push(`${short(f.minPrice)}–${short(f.maxPrice)}`)
  else if (f.minPrice) parts.push(`over ${short(f.minPrice)}`)
  else if (f.maxPrice) parts.push(`under ${short(f.maxPrice)}`)
  if (f.revenueVerified) parts.push('Verified revenue')
  if (f.techStack.length) parts.push(f.techStack.join(', '))
  const name = parts.join(' · ')
  return (name || 'All listings').slice(0, 100)
}
