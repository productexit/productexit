import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useRefreshUser, useVerifyEmail } from '../features/auth/api'
import { useAuth } from '../features/auth/auth-context'
import { ApiError } from '../lib/api'

export function VerifyEmailPage() {
  // Read the token once, then take it out of the address bar.
  const [params] = useSearchParams()
  const [token] = useState(() => params.get('token') ?? '')
  const verify = useVerifyEmail()
  const auth = useAuth()
  const refreshUser = useRefreshUser()
  const started = useRef(false)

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

  // The link is single-use, so send it once (StrictMode runs effects twice in dev).
  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    verify.mutate({ token }, { onSuccess: () => void refreshUser().catch(() => undefined) })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  const invalid = !token || (verify.error instanceof ApiError && verify.error.code === 'VERIFY_TOKEN_INVALID')

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Confirm your email</h1>
      {verify.isSuccess ? (
        <div className="mt-6 space-y-3">
          <p role="status" className="rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
            Your email is confirmed. You can now make offers, bid, message sellers and sign NDAs.
          </p>
          <Link to="/" className="font-semibold text-brand-700">
            Browse the marketplace
          </Link>
        </div>
      ) : invalid ? (
        <div className="mt-6 space-y-3">
          <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            This confirmation link is invalid or has expired.
          </p>
          <p className="text-sm text-slate-600">
            {auth.status === 'authenticated'
              ? 'Use "Resend" in the banner at the top of any page to get a new link.'
              : 'Sign in, then use "Resend" in the banner at the top of any page to get a new link.'}
          </p>
          {auth.status !== 'authenticated' && (
            <Link to="/login" className="font-semibold text-brand-700">
              Sign in
            </Link>
          )}
        </div>
      ) : verify.error ? (
        <p role="alert" className="mt-6 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          {verify.error.message}
        </p>
      ) : (
        <p role="status" className="mt-6 text-slate-600">
          Confirming…
        </p>
      )}
    </div>
  )
}
