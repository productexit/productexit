import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { listingPlanSchema } from '../promotions/schemas'

export const categorySchema = z.enum([
  'agriculture',
  'construction',
  'developer_tools',
  'ecommerce',
  'education',
  'energy',
  'finance',
  'food_and_beverage',
  'government',
  'healthcare',
  'hospitality',
  'human_resources',
  'insurance',
  'legal',
  'logistics',
  'manufacturing',
  'marketing',
  'media',
  'nonprofit',
  'productivity',
  'professional_services',
  'real_estate',
  'retail',
  'security',
  'other',
])
export type Category = z.infer<typeof categorySchema>

export const billingModelSchema = z.enum(['subscription', 'usage_based', 'seat_based'])
export type BillingModel = z.infer<typeof billingModelSchema>

export const stageSchema = z.enum(['pre_revenue', 'post_revenue'])
export type Stage = z.infer<typeof stageSchema>

export const listingSortSchema = z.enum(['newest', 'price_asc', 'price_desc', 'mrr_desc', 'ending_soon', 'profit_desc', 'growth_desc'])
export type ListingSort = z.infer<typeof listingSortSchema>

const cents = z.number().int().nonnegative()

export const listingTypeSchema = z.enum(['fixed_price', 'auction'])
export type ListingType = z.infer<typeof listingTypeSchema>

export const auctionSummarySchema = z.object({
  startingBidCents: cents,
  currentBidCents: cents.nullable(),
  bidCount: z.number().int().nonnegative(),
  endsAt: z.iso.datetime({ offset: true }).nullable(),
  reserveMet: z.boolean(),
})
export type AuctionSummary = z.infer<typeof auctionSummarySchema>

export const listingSummarySchema = z.object({
  id: z.uuid(),
  path: z.string(),
  name: z.string(),
  logoUrl: z.string(),
  tagline: z.string(),
  category: categorySchema,
  billingModel: billingModelSchema,
  stage: stageSchema,
  techStack: z.array(z.string()),
  listingType: listingTypeSchema,
  askingPriceCents: cents,
  auction: auctionSummarySchema.nullable(),
  currency: z.string().length(3),
  /** The price in the viewer's currency, approximate. Only when the search named a currency. */
  displayPriceCents: z.number().int().nullable().optional(),
  displayCurrency: z.string().optional(),
  publishedAt: z.iso.datetime({ offset: true }),
  ageMonths: z.number().int().nonnegative(),
  mrrCents: cents.nullable(),
  payingCustomers: z.number().int().nonnegative().nullable(),
  traction: z.array(z.object({ label: z.string(), value: z.number().int() })),
  revenueVerified: z.boolean(),
  codeScanPassed: z.boolean(),
  /** The seller has no verifiable domain (extension, app, API). Cards show a badge. */
  domainUnverified: z.boolean(),
  ndaRequired: z.boolean(),
  status: z.string(),
  earlyAccess: z.boolean(),
  plan: listingPlanSchema,
  /** True only in the featured strip. */
  featured: z.boolean(),
})
export type ListingSummary = z.infer<typeof listingSummarySchema>

export const listingPageSchema = z.object({
  listings: z.array(listingSummarySchema),
  total: z.number().int().nonnegative(),
  limit: z.number().int().positive(),
  offset: z.number().int().nonnegative(),
})
export type ListingPage = z.infer<typeof listingPageSchema>

export const listingFacetsSchema = z.object({
  techStacks: z.array(z.object({ name: z.string(), count: z.number().int() })),
})
export type ListingFacets = z.infer<typeof listingFacetsSchema>

// Compile-time drift guard: these fail typecheck if the Zod schemas and the
// OpenAPI contract (server/api/openapi.yaml) disagree.
type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  listing: true satisfies Same<ListingSummary, Api['ListingSummary']>,
  page: true satisfies Same<ListingPage, Api['ListingPage']>,
  facets: true satisfies Same<ListingFacets, Api['ListingFacets']>,
  sort: true satisfies Same<ListingSort, Api['ListingSort']>,
}

export const categoryPageSchema = z.object({
  category: categorySchema,
  label: z.string(),
  intro: z.string(),
  listings: z.number().int().nonnegative(),
})
export type CategoryPage = z.infer<typeof categoryPageSchema>
export const categoryResponseSchema = z.object({ category: categoryPageSchema })
