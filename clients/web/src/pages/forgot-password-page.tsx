import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useRequestPasswordReset } from '../features/auth/api'

export function ForgotPasswordPage() {
  const request = useRequestPasswordReset()

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    request.mutate({ email: String(form.get('email')) })
  }

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Reset your password</h1>
      {request.isSuccess ? (
        <p role="status" className="mt-6 rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
          If an account exists for that email, we've sent a link to reset the password. It expires in an hour.
        </p>
      ) : (
        <>
          <p className="mt-2 text-slate-600">Enter your email and we'll send you a link to choose a new password.</p>
          <form onSubmit={onSubmit} className="mt-8 space-y-4">
            <Field label="Email" name="email" type="email" autoComplete="email" required />
            <FormError error={request.error} />
            <SubmitButton pending={request.isPending}>Send reset link</SubmitButton>
          </form>
        </>
      )}
      <p className="mt-6 text-sm text-slate-600">
        <Link to="/login" className="font-semibold text-brand-700">
          Back to log in
        </Link>
      </p>
    </div>
  )
}
