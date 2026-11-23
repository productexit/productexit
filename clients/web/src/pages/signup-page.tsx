import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useSignup } from '../features/auth/api'

export function SignupPage() {
  const signup = useSignup()
  const navigate = useNavigate()

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    signup.mutate(
      {
        displayName: String(form.get('displayName')),
        email: String(form.get('email')),
        password: String(form.get('password')),
      },
      { onSuccess: () => navigate('/profile', { replace: true }) },
    )
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Create your account</h1>
      <p className="mt-2 text-slate-600">One account for buying and selling.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Display name" name="displayName" autoComplete="nickname" maxLength={80} required />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field label="Password" name="password" type="password" autoComplete="new-password" minLength={12} required />
        <FormError error={signup.error} />
        <SubmitButton pending={signup.isPending}>Create account</SubmitButton>
      </form>
      <p className="mt-6 text-sm text-slate-600">
        Already have an account?{' '}
        <Link to="/login" className="font-semibold text-brand-700">
          Log in
        </Link>
      </p>
    </div>
  )
}
