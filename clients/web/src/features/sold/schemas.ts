import { z } from '../../lib/zod-config'
import { assetTypeSchema } from '../marketplace/schemas'

const time = z.iso.datetime({ offset: true })

export const saleVisibilitySchema = z.enum(['full', 'anonymous', 'hidden'])
export type SaleVisibility = z.infer<typeof saleVisibilitySchema>

/** A completed sale as the public sees it. Name and exact price are only set for a full sale. */
export const soldSaleSchema = z.object({
  id: z.uuid(),
  visibility: z.enum(['full', 'anonymous']),
  name: z.string().nullable(),
  priceCents: z.number().int().nullable(),
  currency: z.string(),
  assetType: assetTypeSchema,
  category: z.string(),
  categoryLabel: z.string(),
  businessModel: z.string(),
  mrrBand: z.string(),
  priceBand: z.string(),
  /** Price over annual revenue in hundredths: 320 is 3.20x. Null without revenue. */
  multipleX100: z.number().int().nullable(),
  daysToSell: z.number().int().nullable(),
  completedOn: time,
  badges: z.array(z.enum(['revenue', 'code_scan', 'domain', 'traffic'])),
})
export type SoldSale = z.infer<typeof soldSaleSchema>

export const soldCategoryStatsSchema = z.object({
  category: z.string(),
  label: z.string(),
  sampleSize: z.number().int(),
  medianMultipleX100: z.number().int().nullable(),
  medianDaysToSell: z.number().int().nullable(),
})
export type SoldCategoryStats = z.infer<typeof soldCategoryStatsSchema>

export const caseStudySchema = z.object({
  id: z.uuid(),
  dealId: z.uuid(),
  dealRef: z.string(),
  headline: z.string(),
  summary: z.string(),
  quotes: z.array(z.object({ text: z.string(), author: z.string(), role: z.string() })),
  timeline: z.array(z.object({ at: time, label: z.string() })),
  multipleX100: z.number().int().nullable(),
  publishedAt: time.nullable(),
  sale: soldSaleSchema,
  sellerConsent: z.boolean(),
  buyerConsent: z.boolean(),
})
export type CaseStudy = z.infer<typeof caseStudySchema>

export const guideSummarySchema = z.object({
  slug: z.string(),
  title: z.string(),
  description: z.string(),
  date: z.string(),
  author: z.string(),
  tags: z.array(z.string()),
})
export type GuideSummary = z.infer<typeof guideSummarySchema>

export const guideSchema = guideSummarySchema.extend({ body: z.string() })
export type Guide = z.infer<typeof guideSchema>
