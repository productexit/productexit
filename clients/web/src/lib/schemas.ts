import { z } from './zod-config'

export const platformRoleSchema = z.enum(['user', 'support', 'admin'])
export type PlatformRole = z.infer<typeof platformRoleSchema>
export const kycStatusSchema = z.enum(['unverified', 'pending', 'verified', 'rejected'])
export const backgroundCheckStatusSchema = z.enum([
  'none',
  'pending',
  'clear',
  'consider',
  'suspended',
  'expired',
  'canceled',
])
export type BackgroundCheckStatus = z.infer<typeof backgroundCheckStatusSchema>
export type KYCStatus = z.infer<typeof kycStatusSchema>

export const userSchema = z.object({
  id: z.uuid(),
  email: z.email(),
  displayName: z.string(),
  platformRole: platformRoleSchema,
  kycStatus: kycStatusSchema,
  createdAt: z.iso.datetime({ offset: true }),
  firstName: z.string(),
  lastName: z.string(),
  about: z.string(),
  expertise: z.array(z.string()),
  avatarUrl: z.string(),
  backgroundCheckStatus: backgroundCheckStatusSchema,
  checkrInvitationUrl: z.string(),
  checkrInvitationExpiresAt: z.iso.datetime({ offset: true }).nullable(),
  identityError: z.string(),
  identityVerifiedAt: z.iso.datetime({ offset: true }).nullable(),
  emailVerified: z.boolean(),
  residenceCountry: z.string(),
  eligibilityAttestedAt: z.iso.datetime({ offset: true }).nullable(),
})
export type User = z.infer<typeof userSchema>

export const sessionSchema = z.object({
  user: userSchema,
  accessToken: z.string(),
  accessTokenExpiresAt: z.iso.datetime({ offset: true }),
})
export type Session = z.infer<typeof sessionSchema>

export const userResponseSchema = z.object({ user: userSchema })

export const apiErrorSchema = z.object({
  error: z.object({ code: z.string(), message: z.string(), missing: z.array(z.string()).optional() }),
})
