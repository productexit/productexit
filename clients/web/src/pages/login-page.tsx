import type { FormEvent } from 'react'
import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useLogin } from '../features/auth/api'
import { useTurnstileSiteKey } from '../features/platform/api'
import type { MfaChallenge } from '../features/security/api'
import { MfaChallengeForm } from '../features/security/mfa-challenge'
import { Turnstile } from '../features/security/turnstile'
import { longDateTime } from '../lib/format'

/** The code form is gone, and focus with it: move it to the result. */
function focusOnMount(el: HTMLElement | null) {
  el?.focus()
}

export function LoginPage() {
  const login = useLogin()
  const navigate = useNavigate()
  const location = useLocation()
  const state = location.state as { from?: string; passwordUpdated?: boolean; deletionScheduledFor?: string } | null
  const from = state?.from ?? '/studio'
  const [challenge, setChallenge] = useState<MfaChallenge | null>(null)
  const [resetDone, setResetDone] = useState(false)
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
        <MfaChallengeForm
          challenge={challenge}
          onDone={() => navigate(from, { replace: true })}
          onReset={() => { setResetDone(true); setChallenge(null) }}
        />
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
      {state?.deletionScheduledFor && (
        <p ref={focusOnMount} tabIndex={-1} role="status" className="mt-4 rounded-md bg-slate-100 px-3 py-2 text-sm text-slate-800">
          Your account will be deleted on {longDateTime(state.deletionScheduledFor)}. We've signed you out. Log in before then to cancel it.
        </p>
      )}
      {resetDone && (
        <p ref={focusOnMount} tabIndex={-1} role="status" className="mt-4 rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
          Two-factor is off now. Log in again with your password, then turn it back on in your security settings.
        </p>
      )}
      {!resetDone && new URLSearchParams(location.search).get('identity') === 'returned' && (
        <p role="status" className="mt-4 rounded-md bg-slate-100 px-3 py-2 text-sm text-slate-800">
          Thanks. Log in with your password to finish. If it still asks for a code, choose “Verify your identity instead” once more.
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
        <Link to={state?.from ? `/signup?next=${encodeURIComponent(state.from)}` : '/signup'} className="font-semibold text-brand-700">
          Create an account
        </Link>
      </p>
    </div>
  )
}
