import type { FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useLogin } from '../features/auth/api'

export function LoginPage() {
  const login = useLogin()
  const navigate = useNavigate()
  const location = useLocation()
  const state = location.state as { from?: string; passwordUpdated?: boolean } | null
  const from = state?.from ?? '/studio'

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    login.mutate(
      { email: String(form.get('email')), password: String(form.get('password')) },
      { onSuccess: () => navigate(from, { replace: true }) },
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
        <FormError error={login.error} />
        <SubmitButton pending={login.isPending}>Log in</SubmitButton>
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
