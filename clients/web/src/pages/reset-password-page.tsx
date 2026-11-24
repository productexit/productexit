import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { Field, FormError, SubmitButton } from '../components/form'
import { useConfirmPasswordReset } from '../features/auth/api'
import { ApiError } from '../lib/api'

export function ResetPasswordPage() {
  // Read the token once, then take it out of the address bar.
  const [params] = useSearchParams()
  const [token] = useState(() => params.get('token') ?? '')
  const confirm = useConfirmPasswordReset()
  const navigate = useNavigate()
  const [mismatch, setMismatch] = useState(false)

  useEffect(() => {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }, [])

  // Backstop for hosts that don't send the Referrer-Policy header.
  useEffect(() => {
    const meta = document.createElement('meta')
    meta.name = 'referrer'
    meta.content = 'no-referrer'
    document.head.appendChild(meta)
    return () => meta.remove()
  }, [])

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const password = String(form.get('password'))
    if (password !== String(form.get('confirm'))) {
      setMismatch(true)
      return
    }
    setMismatch(false)
    confirm.mutate(
      { token, password },
      { onSuccess: () => navigate('/login', { replace: true, state: { passwordUpdated: true } }) },
    )
  }

  const invalid = !token || (confirm.error instanceof ApiError && confirm.error.code === 'RESET_TOKEN_INVALID')

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Choose a new password</h1>
      {invalid ? (
        <div className="mt-6 space-y-3">
          <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            This reset link is invalid or has expired.
          </p>
          <Link to="/forgot-password" className="font-semibold text-brand-700">
            Send me a new link
          </Link>
        </div>
      ) : (
        <form onSubmit={onSubmit} className="mt-8 space-y-4">
          <Field label="New password" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={256} required />
          <Field label="Confirm new password" name="confirm" type="password" autoComplete="new-password" minLength={12} maxLength={256} required />
          {mismatch && (
            <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
              The passwords don't match.
            </p>
          )}
          <FormError error={confirm.error} />
          <SubmitButton pending={confirm.isPending}>Update password</SubmitButton>
        </form>
      )}
    </div>
  )
}
