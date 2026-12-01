import type { FormEvent } from 'react'
import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useLogin } from '../features/auth/api'
import { useTurnstileSiteKey } from '../features/platform/api'
import type { MfaChallenge } from '../features/security/api'
import { MfaChallengeForm } from '../features/security/mfa-challenge'
import { Turnstile } from '../features/security/turnstile'

export function LoginPage() {
  const login = useLogin()
  const navigate = useNavigate()
  const location = useLocation()
  const state = location.state as { from?: string; passwordUpdated?: boolean } | null
  const from = state?.from ?? '/studio'
  const [challenge, setChallenge] = useState<MfaChallenge | null>(null)
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const siteKey = useTurnstileSiteKey()

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    login.mutate(
      {
        email: String(form.get('email')),
        password: String(form.get('password')),
        ...(turnstileToken ? { turnstileToken } : {}),
      },
      {
        onSuccess: (result) => {
          if (result.kind === 'mfa') setChallenge(result.challenge)
          else navigate(from, { replace: true })
        },
        onError: () => {
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  if (challenge) {
    return (
      <div className="mx-auto max-w-md px-6 py-16">
        <h1 className="text-3xl font-bold">Two-factor check</h1>
        <MfaChallengeForm challenge={challenge} onDone={() => navigate(from, { replace: true })} />
      </div>
    )
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Log in</h1>
      {state?.passwordUpdated && (
        <p role="status" className="mt-4 rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
          Password updated. Log in with your new password.
        </p>
      )}
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field label="Password" name="password" type="password" autoComplete="current-password" required />
        <p className="text-right text-sm">
          <Link to="/forgot-password" className="font-semibold text-brand-700">
            Forgot password?
          </Link>
        </p>
        <Turnstile key={turnstileKey} action="login" onToken={setTurnstileToken} />
        <FormError error={login.error} />
        <SubmitButton pending={login.isPending} disabled={siteKey !== '' && turnstileToken === ''}>Log in</SubmitButton>
      </form>
      <p className="mt-6 text-sm text-slate-600">
        New here?{' '}
        <Link to="/signup" className="font-semibold text-brand-700">
          Create an account
        </Link>
      </p>
    </div>
  )
}
