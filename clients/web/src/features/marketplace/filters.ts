import { assetTypeSchema, billingModelSchema, categorySchema, listingSortSchema, listingTypeSchema, stageSchema } from './schemas'
import { moneyTextToCents } from '../../lib/format'
import type { AssetType, BillingModel, Category, ListingSort, ListingType, Stage } from './schemas'

/**
 * Marketplace filters. They live in the page URL (shareable, back-button
 * friendly). Prices are whole dollars in the URL and converted to cents for
 * the API.
 */
export type MarketplaceFilters = {
  q: string
  /** What is being sold. */
  assetTypes: AssetType[]
  categories: Category[]
  billingModels: BillingModel[]
  stage: Stage | null
  listingType: ListingType | null
  minPrice: number | null
  maxPrice: number | null
  revenueVerified: boolean
  codeScanPassed: boolean
  /** The currency prices are shown in and price bounds are typed in. Null means the page default. */
  currency: string | null
  /** SaaS metric filters, in percent. Listings that hide their financials never match. */
  maxChurn: number | null
  minNrr: number | null
  minGrowth: number | null
  minMargin: number | null
  techStack: string[]
  sort: ListingSort
}

export const emptyFilters: MarketplaceFilters = {
  q: '',
  assetTypes: [],
  categories: [],
  billingModels: [],
  stage: null,
  listingType: null,
  minPrice: null,
  maxPrice: null,
  revenueVerified: false,
  codeScanPassed: false,
  currency: null,
  maxChurn: null,
  minNrr: null,
  minGrowth: null,
  minMargin: null,
  techStack: [],
  sort: 'newest',
}

/** Largest whole-dollar price accepted, so cents stay a safe integer. */
export const maxPriceDollars = 1_000_000_000

const uniq = <T>(values: T[]): T[] => [...new Set(values)]

function validValues<T>(values: string[], schema: { safeParse: (v: unknown) => { success: true; data: T } | { success: false } }): T[] {
  const out: T[] = []
  for (const v of values) {
    const parsed = schema.safeParse(v)
    if (parsed.success) out.push(parsed.data)
  }
  return uniq(out)
}

/** A typed or linked price in whole units ("$12,500", "1500.50"); anything it can't read for certain is dropped. */
export function parseDollars(value: string | null): number | null {
  if (value === null) return null
  const cents = moneyTextToCents(value.replace(/\.\s*$/, ''))
  if (cents === null) return null
  const n = Math.round(cents / 100)
  return n <= maxPriceDollars ? n : null
}

/** An ISO currency code such as "EUR"; anything else is dropped. */
export function parseCurrency(value: string | null): string | null {
  return value !== null && /^[A-Z]{3}$/.test(value) ? value : null
}

/** A percentage such as "2.5" or "-5"; anything else is dropped. */
export function parsePercent(value: string | null): number | null {
  if (value === null || value.trim() === '') return null
  const n = Number(value)
  return Number.isFinite(n) && Math.abs(n) <= 100_000 ? n : null
}

/** Read filters from URL search params, dropping anything invalid. */
export function readFilters(params: URLSearchParams): MarketplaceFilters {
  const stage = stageSchema.safeParse(params.get('stage'))
  const sort = listingSortSchema.safeParse(params.get('sort'))
  const listingType = listingTypeSchema.safeParse(params.get('format'))
  return {
    q: params.get('q')?.trim() ?? '',
    assetTypes: validValues(params.getAll('type'), assetTypeSchema),
    categories: validValues(params.getAll('category'), categorySchema),
    billingModels: validValues(params.getAll('billing'), billingModelSchema),
    stage: stage.success ? stage.data : null,
    listingType: listingType.success ? listingType.data : null,
    minPrice: parseDollars(params.get('min')),
    maxPrice: parseDollars(params.get('max')),
    revenueVerified: params.get('revenueVerified') === '1',
    codeScanPassed: params.get('codeScan') === '1',
    currency: parseCurrency(params.get('cur')),
    maxChurn: parsePercent(params.get('maxChurn')),
    minNrr: parsePercent(params.get('minNrr')),
    minGrowth: parsePercent(params.get('minGrowth')),
    minMargin: parsePercent(params.get('minMargin')),
    techStack: uniq(params.getAll('stack').filter((s) => s.trim() !== '')),
    sort: sort.success ? sort.data : 'newest',
  }
}

/** Write filters to URL search params, omitting defaults. */
export function writeFilters(f: MarketplaceFilters): URLSearchParams {
  const params = new URLSearchParams()
  if (f.q) params.set('q', f.q)
  for (const t of f.assetTypes) params.append('type', t)
  for (const c of f.categories) params.append('category', c)
  for (const b of f.billingModels) params.append('billing', b)
  if (f.stage) params.set('stage', f.stage)
  if (f.listingType) params.set('format', f.listingType)
  if (f.minPrice !== null) params.set('min', String(f.minPrice))
  if (f.maxPrice !== null) params.set('max', String(f.maxPrice))
  if (f.revenueVerified) params.set('revenueVerified', '1')
  if (f.codeScanPassed) params.set('codeScan', '1')
  if (f.currency) params.set('cur', f.currency)
  if (f.maxChurn !== null) params.set('maxChurn', String(f.maxChurn))
  if (f.minNrr !== null) params.set('minNrr', String(f.minNrr))
  if (f.minGrowth !== null) params.set('minGrowth', String(f.minGrowth))
  if (f.minMargin !== null) params.set('minMargin', String(f.minMargin))
  for (const s of f.techStack) params.append('stack', s)
  if (f.sort !== 'newest') params.set('sort', f.sort)
  return params
}

/** Build the GET /api/v1/listings query string (without offset). */
export function toApiQuery(f: MarketplaceFilters, limit: number): string {
  const params = new URLSearchParams()
  if (f.q) params.set('q', f.q)
  for (const t of f.assetTypes) params.append('assetType', t)
  for (const c of f.categories) params.append('category', c)
  for (const b of f.billingModels) params.append('billingModel', b)
  if (f.stage) params.set('stage', f.stage)
  if (f.listingType) params.set('listingType', f.listingType)
  if (f.minPrice !== null && f.minPrice > 0) params.set('minPriceCents', String(f.minPrice * 100))
  if (f.maxPrice !== null && f.maxPrice > 0) params.set('maxPriceCents', String(f.maxPrice * 100))
  if (f.revenueVerified) params.set('revenueVerified', 'true')
  if (f.codeScanPassed) params.set('codeScanPassed', 'true')
  if (f.currency) params.set('currency', f.currency)
  if (f.maxChurn !== null) params.set('maxChurn', String(f.maxChurn))
  if (f.minNrr !== null) params.set('minNrr', String(f.minNrr))
  if (f.minGrowth !== null) params.set('minGrowth', String(f.minGrowth))
  if (f.minMargin !== null) params.set('minMargin', String(f.minMargin))
  for (const s of f.techStack) params.append('techStack', s)
  params.set('sort', f.sort)
  params.set('limit', String(limit))
  return params.toString()
}

/** Whether anything narrows the list. The order and the display currency don't. */
export function hasActiveFilters(f: MarketplaceFilters): boolean {
  return writeFilters({ ...f, sort: 'newest', currency: null }).size > 0
}

export function toggle<T>(values: readonly T[], value: T): T[] {
  return values.includes(value) ? values.filter((v) => v !== value) : [...values, value]
}
