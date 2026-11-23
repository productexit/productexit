import { useMutation, useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { apiFetch } from '../../lib/api'
import { sessionSchema, userResponseSchema } from '../../lib/schemas'
import { useAuth } from './auth-context'

export type LoginInput = { email: string; password: string }
export type SignupInput = LoginInput & { displayName: string }

export const authKeys = {
  me: ['auth', 'me'] as const,
}

export function logoutRequest() {
  return apiFetch('/api/v1/auth/logout', z.undefined(), { method: 'POST' })
}

export function useLogin() {
  const { setSession } = useAuth()
  return useMutation({
    mutationFn: (input: LoginInput) =>
      apiFetch('/api/v1/auth/login', sessionSchema, { method: 'POST', body: input }),
    onSuccess: setSession,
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

export function useMe() {
  const { status } = useAuth()
  return useQuery({
    queryKey: authKeys.me,
    queryFn: async () => (await apiFetch('/api/v1/me', userResponseSchema)).user,
    enabled: status === 'authenticated',
  })
}
