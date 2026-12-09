import { z } from '../../lib/zod-config'

export const listingPlanSchema = z.enum(['basic', 'plus', 'premium'])
export type ListingPlan = z.infer<typeof listingPlanSchema>

const time = z.iso.datetime({ offset: true })
const cents = z.number().int().nonnegative()

export const planOptionSchema = z.object({
  plan: listingPlanSchema,
  name: z.string(),
  productKey: z.string(),
  amountCents: cents,
  currency: z.string(),
  available: z.boolean(),
  paid: z.boolean(),
  feeBps: z.number().int(),
  homepageDays: z.number().int(),
  reviewCall: z.boolean(),
})
export type PlanOption = z.infer<typeof planOptionSchema>

export const studioPromotionSchema = z.object({
  plan: listingPlanSchema,
  plans: z.array(planOptionSchema),
  boosts: z.array(z.object({ productKey: z.string(), name: z.string(), days: z.number().int(), amountCents: cents, currency: z.string() })),
  featuredFrom: time.nullable(),
  featuredUntil: time.nullable(),
  homepageUntil: time.nullable(),
})
export type StudioPromotion = z.infer<typeof studioPromotionSchema>

export const billingReportSchema = z.object({
  products: z.array(
    z.object({
      productKey: z.string(),
      productName: z.string(),
      currency: z.string(),
      payments: z.number().int(),
      grossCents: cents,
      refundedCents: cents,
      netCents: cents,
      last30DaysCents: cents,
      activeGrants: z.number().int(),
    }),
  ),
  refundsDue: z.array(
    z.object({
      listingId: z.uuid(),
      listingName: z.string(),
      plan: listingPlanSchema,
      amountCents: cents,
      currency: z.string(),
      paymentIntent: z.string(),
      dueSince: time,
    }),
  ),
  tasks: z.array(
    z.object({
      id: z.uuid(),
      kind: z.enum(['review_call', 'boost_pause', 'boost_resume', 'boost_stop', 'boost_refund']),
      boostId: z.uuid().nullable(),
      detail: z.string(),
      listingId: z.uuid(),
      listingName: z.string(),
      sellerId: z.uuid(),
      sellerName: z.string(),
      sellerEmail: z.string(),
      status: z.enum(['open', 'done']),
      note: z.string(),
      createdAt: time,
      completedAt: time.nullable(),
    }),
  ),
})
export type BillingReport = z.infer<typeof billingReportSchema>
