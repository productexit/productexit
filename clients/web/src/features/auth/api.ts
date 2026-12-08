import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { sessionSchema, userResponseSchema } from '../../lib/schemas'
import { mfaChallengeSchema, type MfaChallenge } from '../security/api'
import { useAuth } from './auth-context'

export type LoginInput = { email: string; password: string; turnstileToken?: string }
export type SignupInput = LoginInput & {
  displayName: string
  acceptedTermsVersion: number
  acceptedPrivacyVersion: number
  country: string
  eligibilityAttested: boolean
  /** From a /r/<code> link (features/referrals/referral-code.ts). */
  referralCode?: string
}

export const authKeys = {
  me: ['auth', 'me'] as const,
}

export function logoutRequest() {
  return apiFetch('/api/v1/auth/logout', z.undefined(), { method: 'POST' })
}

/** A login either signs in, or answers with a challenge when two-factor is on. */
export type LoginResult = { kind: 'session' } | { kind: 'mfa'; challenge: MfaChallenge }

export function useLogin() {
  const { setSession } = useAuth()
  return useMutation({
    mutationFn: async (input: LoginInput): Promise<LoginResult> => {
      const res = await apiFetch('/api/v1/auth/login', z.union([sessionSchema, mfaChallengeSchema]), {
        method: 'POST',
        body: input,
      })
      if ('mfaRequired' in res) return { kind: 'mfa', challenge: res }
      setSession(res)
      return { kind: 'session' }
    },
  })
}

export function useSignup() {
  const { setSession } = useAuth()
  return useMutation({
    mutationFn: (input: SignupInput) =>
      apiFetch('/api/v1/auth/signup', sessionSchema, { method: 'POST', body: input }),
    onSuccess: setSession,
  })
}

export function useRequestPasswordReset() {
  return useMutation({
    mutationFn: (input: { email: string }) =>
      apiFetch('/api/v1/auth/password-reset', z.object({ status: z.string() }), { method: 'POST', body: input }),
  })
}

export function useConfirmPasswordReset() {
  return useMutation({
    mutationFn: (input: { token: string; password: string }) =>
      apiFetch('/api/v1/auth/password-reset/confirm', z.undefined(), { method: 'POST', body: input }),
  })
}

export function useVerifyEmail() {
  return useMutation({
    mutationFn: (input: { token: string }) =>
      apiFetch('/api/v1/auth/verify-email', z.object({ status: z.string() }), { method: 'POST', body: input }),
  })
}

export function useResendVerification() {
  return useMutation({
    mutationFn: () =>
      apiFetch('/api/v1/me/verify-email/resend', z.object({ status: z.string() }), { method: 'POST' }),
  })
}

/** Re-read the signed-in user, e.g. after they confirm their email in this tab. */
export function useRefreshUser() {
  const { setUser } = useAuth()
  const queryClient = useQueryClient()
  return async () => {
    const { user } = await apiFetch('/api/v1/me', userResponseSchema)
    setUser(user)
    queryClient.setQueryData(authKeys.me, user)
  }
}

export function useMe() {
  const { status } = useAuth()
  return useQuery({
    queryKey: authKeys.me,
    queryFn: async () => (await apiFetch('/api/v1/me', userResponseSchema)).user,
    enabled: status === 'authenticated',
  })
}
