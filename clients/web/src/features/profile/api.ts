import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { userResponseSchema, userSchema, type User } from '../../lib/schemas'
import { publicBuyerSchema } from '../buyers/schemas'
import { reviewSchema, trackRecordSchema } from '../reviews/schemas'
import { authKeys } from '../auth/api'
import { useAuth } from '../auth/auth-context'

export const publicProfileSchema = z.object({
  id: z.uuid(),
  displayName: z.string(),
  firstName: z.string(),
  lastName: z.string(),
  headline: z.string(),
  about: z.string(),
  expertise: z.array(z.string()),
  avatarUrl: z.string(),
  backgroundClear: z.boolean(),
  identityVerified: z.boolean(),
  memberSince: z.iso.datetime({ offset: true }),
  buyer: publicBuyerSchema.nullable(),
  track: trackRecordSchema,
  reviews: z.array(reviewSchema),
})
export type PublicProfile = z.infer<typeof publicProfileSchema>

const profileResponseSchema = z.object({ profile: publicProfileSchema })
const backgroundCheckResponseSchema = z.object({
  user: userSchema,
  invitationUrl: z.string(),
})

export const backgroundCheckOfferSchema = z.object({
  available: z.boolean(),
  paymentRequired: z.boolean(),
  paid: z.boolean(),
  forSale: z.boolean(),
  productKey: z.string(),
  amountCents: z.number().int(),
  currency: z.string(),
})
export type BackgroundCheckOffer = z.infer<typeof backgroundCheckOfferSchema>

export const backgroundCheckOfferKey = ['me', 'background-check'] as const

const identityVerificationResponseSchema = z.object({
  user: userSchema,
  verificationUrl: z.string(),
})

export type ProfileInput = {
  firstName: string
  lastName: string
  email: string
  /** Required only when the email changes. */
  currentPassword?: string
  about: string
  expertise: string[]
}

export function profileName(person: { firstName: string; lastName: string; displayName: string }): string {
  const full = `${person.firstName} ${person.lastName}`.trim()
  return full || person.displayName
}

/** Checkr hosts the apply flow. Only open links on their domains. */
export function isCheckrURL(raw: string): boolean {
  try {
    const url = new URL(raw)
    const host = url.hostname.toLowerCase()
    return (
      url.protocol === 'https:' &&
      (host === 'checkr.com' ||
        host === 'checkr-staging.com' ||
        host.endsWith('.checkr.com') ||
        host.endsWith('.checkr-staging.com'))
    )
  } catch {
    return false
  }
}

/** Stripe hosts the identity flow. Only open links on its domain. */
export function isStripeVerifyURL(raw: string): boolean {
  try {
    const url = new URL(raw)
    const host = url.hostname.toLowerCase()
    return url.protocol === 'https:' && (host === 'verify.stripe.com' || host.endsWith('.stripe.com'))
  } catch {
    return false
  }
}

export function usePublicProfile(userId: string) {
  return useQuery({
    queryKey: ['profile', userId],
    queryFn: async () => (await apiFetch(`/api/v1/profiles/${userId}`, profileResponseSchema)).profile,
  })
}

function useStoreUser() {
  const { setUser } = useAuth()
  const queryClient = useQueryClient()
  return (user: User) => {
    setUser(user)
    queryClient.setQueryData(authKeys.me, user)
  }
}

export function useUpdateProfile() {
  const store = useStoreUser()
  return useMutation({
    mutationFn: (input: ProfileInput) => apiFetch('/api/v1/me', userResponseSchema, { method: 'PATCH', body: input }),
    onSuccess: (res) => store(res.user),
  })
}

export function useUploadAvatar() {
  const store = useStoreUser()
  return useMutation({
    mutationFn: (form: FormData) => apiFetch('/api/v1/me/avatar', userResponseSchema, { method: 'POST', form }),
    onSuccess: (res) => store(res.user),
  })
}

/** Whether the next background check must be paid for first, and its price. */
export function useBackgroundCheckOffer() {
  return useQuery({
    queryKey: backgroundCheckOfferKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/background-check', backgroundCheckOfferSchema, { signal }),
  })
}

export function useStartBackgroundCheck() {
  const store = useStoreUser()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { workState: string; workCity: string }) =>
      apiFetch('/api/v1/me/background-check', backgroundCheckResponseSchema, { method: 'POST', body: input }),
    onSuccess: (res) => store(res.user),
    onSettled: () => queryClient.invalidateQueries({ queryKey: backgroundCheckOfferKey }),
  })
}

export function useStartIdentityVerification() {
  const store = useStoreUser()
  return useMutation({
    mutationFn: () =>
      apiFetch('/api/v1/me/identity-verification', identityVerificationResponseSchema, { method: 'POST' }),
    onSuccess: (res) => store(res.user),
  })
}

export function useRefreshIdentityVerification() {
  const store = useStoreUser()
  return useMutation({
    mutationFn: () => apiFetch('/api/v1/me/identity-verification/refresh', userResponseSchema, { method: 'POST' }),
    onSuccess: (res) => store(res.user),
  })
}
