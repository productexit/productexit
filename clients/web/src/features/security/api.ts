import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { sessionSchema, type Session } from '../../lib/schemas'
import { useAuth } from '../auth/auth-context'

const time = z.iso.datetime({ offset: true })

export const mfaStatusSchema = z.object({
  enabled: z.boolean(),
  enabledAt: time.nullish(),
  recoveryCodesLeft: z.number().int(),
  stepUpFresh: z.boolean(),
  adminMustEnableMfa: z.boolean(),
})
export type MfaStatus = z.infer<typeof mfaStatusSchema>

export const mfaSetupSchema = z.object({
  secret: z.string(),
  otpauthUrl: z.string(),
  qrPngBase64: z.string(),
  issuer: z.string(),
  accountName: z.string(),
})
export type MfaSetup = z.infer<typeof mfaSetupSchema>

const recoveryCodesSchema = z.object({ recoveryCodes: z.array(z.string()) })

/** The login answer when a second factor is still needed. It grants no access. */
export const mfaChallengeSchema = z.object({
  mfaRequired: z.literal(true),
  mfaToken: z.string(),
  mfaExpiresAt: time,
  /** Support asked for two-factor to be reset, and an identity check can finish it. */
  mfaResetPending: z.boolean().optional(),
})
export type MfaChallenge = z.infer<typeof mfaChallengeSchema>

export const mfaKeys = {
  status: ['mfa', 'status'] as const,
}

export type SecondFactor = { code?: string; recoveryCode?: string }

export function useMfaStatus() {
  return useQuery({
    queryKey: mfaKeys.status,
    queryFn: () => apiFetch('/api/v1/me/mfa', mfaStatusSchema),
  })
}

export function useStartMfaSetup() {
  return useMutation({
    mutationFn: (input: { password: string }) =>
      apiFetch('/api/v1/me/mfa/setup', mfaSetupSchema, { method: 'POST', body: input }),
  })
}

export function useConfirmMfaSetup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { code: string }) =>
      apiFetch('/api/v1/me/mfa/confirm', recoveryCodesSchema, { method: 'POST', body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: mfaKeys.status }),
  })
}

export function useDisableMfa() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: SecondFactor) =>
      apiFetch('/api/v1/me/mfa/disable', z.undefined(), { method: 'POST', body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: mfaKeys.status }),
  })
}

export function useRegenerateRecoveryCodes() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: SecondFactor) =>
      apiFetch('/api/v1/me/mfa/recovery-codes', recoveryCodesSchema, { method: 'POST', body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: mfaKeys.status }),
  })
}

export function useVerifyStepUp() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: SecondFactor) =>
      apiFetch('/api/v1/me/mfa/step-up', z.undefined(), { method: 'POST', body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: mfaKeys.status }),
  })
}

/** Starts, or finishes, the identity check of a two-factor reset for someone who can't give a code. */
export function useResetIdentity() {
  return useMutation({
    mutationFn: (mfaToken: string) =>
      apiFetch('/api/v1/auth/login/mfa/reset-identity', z.object({ url: z.string(), done: z.boolean() }), { method: 'POST', body: { mfaToken } }),
  })
}

/** Finishes a login that answered mfaRequired. Signs the person in on success. */
export function useCompleteMfaLogin() {
  const { setSession } = useAuth()
  return useMutation({
    mutationFn: (input: { mfaToken: string } & SecondFactor) =>
      apiFetch('/api/v1/auth/login/mfa', sessionSchema, { method: 'POST', body: input }),
    onSuccess: (session: Session) => setSession(session),
  })
}
