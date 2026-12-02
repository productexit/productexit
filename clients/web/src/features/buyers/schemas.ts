import { z } from '../../lib/zod-config'
import type { components } from '../../lib/generated/openapi-types'
import { billingModelSchema, categorySchema } from '../marketplace/schemas'

const cents = z.number().int()
const time = z.iso.datetime({ offset: true })

export const buyerTypeSchema = z.enum(['', 'individual', 'company', 'fund', 'search_fund'])
export type BuyerType = z.infer<typeof buyerTypeSchema>

export const proofTierSchema = z.enum(['', 'under_50k', '50k_250k', '250k_1m', '1m_plus'])
export type ProofTier = z.infer<typeof proofTierSchema>

export const proofStatusSchema = z.enum(['none', 'pending', 'verified', 'rejected', 'expired'])
export type ProofStatus = z.infer<typeof proofStatusSchema>

export const proofStateSchema = z.object({
  status: proofStatusSchema,
  tier: proofTierSchema,
  rejectionReason: z.string(),
  expiresAt: time.nullable(),
  pending: z.boolean(),
})
export type ProofState = z.infer<typeof proofStateSchema>

export const buyerProfileSchema = z.object({
  saved: z.boolean(),
  buyerType: buyerTypeSchema,
  companyName: z.string(),
  about: z.string(),
  budgetMinCents: cents.nullable(),
  budgetMaxCents: cents.nullable(),
  currency: z.literal('USD'),
  categories: z.array(categorySchema),
  businessModels: z.array(billingModelSchema),
  minMrrCents: cents.nullable(),
  maxMrrCents: cents.nullable(),
  acquisitionsCount: z.number().int().nullable(),
  linkedinUrl: z.string(),
  websiteUrl: z.string(),
  updatedAt: time.nullable(),
  completeness: z.number().int(),
  offerCount: z.number().int(),
  proof: proofStateSchema,
  openToInvitations: z.boolean(),
})
export type BuyerProfile = z.infer<typeof buyerProfileSchema>

export const publicBuyerSchema = z.object({
  buyerType: buyerTypeSchema,
  companyName: z.string(),
  about: z.string(),
  budgetMinCents: cents.nullable(),
  budgetMaxCents: cents.nullable(),
  currency: z.string(),
  categories: z.array(categorySchema),
  businessModels: z.array(billingModelSchema),
  minMrrCents: cents.nullable(),
  maxMrrCents: cents.nullable(),
  acquisitionsCount: z.number().int().nullable(),
  linkedinUrl: z.string(),
  websiteUrl: z.string(),
  proofOfFunds: z.boolean(),
  proofTier: proofTierSchema,
})
export type PublicBuyer = z.infer<typeof publicBuyerSchema>

export const buyerSummarySchema = z.object({
  id: z.uuid(),
  displayName: z.string(),
  avatarUrl: z.string(),
  buyerType: buyerTypeSchema,
  budgetMinCents: cents.nullable(),
  budgetMaxCents: cents.nullable(),
  currency: z.string(),
  identityVerified: z.boolean(),
  backgroundClear: z.boolean(),
  proofOfFunds: z.boolean(),
  proofTier: proofTierSchema,
  memberSince: time,
  acquisitions: z.number().int(),
  responseRateBps: z.number().int().nullable(),
  ratingAverage: z.number().nullable(),
  ratingCount: z.number().int(),
  proBuyer: z.boolean(),
})
export type BuyerSummary = z.infer<typeof buyerSummarySchema>

export const listingBuyerRequirementsSchema = z.object({
  requireIdentity: z.boolean(),
  requireProofOfFunds: z.boolean(),
  proofTier: proofTierSchema,
})
export type ListingBuyerRequirements = z.infer<typeof listingBuyerRequirementsSchema>

export const adminProofSchema = z.object({
  id: z.uuid(),
  userId: z.uuid(),
  displayName: z.string(),
  email: z.string(),
  method: z.enum(['document', 'plaid']),
  status: z.enum(['pending', 'verified', 'rejected', 'expired']),
  tier: proofTierSchema,
  rejectionReason: z.string(),
  filename: z.string(),
  hasDocument: z.boolean(),
  createdAt: time,
  reviewedAt: time.nullable(),
  expiresAt: time.nullable(),
})
export type AdminProof = z.infer<typeof adminProofSchema>

export const buyerProfileResponseSchema = z.object({ profile: buyerProfileSchema })
export const adminProofsResponseSchema = z.object({ proofs: z.array(adminProofSchema) })
export const adminProofResponseSchema = z.object({ proof: adminProofSchema })

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Api = components['schemas']
export const contractMatches = {
  profile: true satisfies Same<BuyerProfile, Api['BuyerProfile']>,
  publicBuyer: true satisfies Same<PublicBuyer, Api['PublicBuyer']>,
  summary: true satisfies Same<BuyerSummary, Api['BuyerSummary']>,
  requirements: true satisfies Same<ListingBuyerRequirements, Api['ListingBuyerRequirements']>,
  proof: true satisfies Same<ProofState, Api['ProofState']>,
  adminProof: true satisfies Same<AdminProof, Api['AdminProof']>,
}
