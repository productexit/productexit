import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useRefreshUser, useVerifyEmail } from '../features/auth/api'
import { useAuth } from '../features/auth/auth-context'
import { ApiError } from '../lib/api'

const verifyTokenKey = 'productexit.verifyEmailToken'

function readStoredToken(): string {
  try {
    return sessionStorage.getItem(verifyTokenKey) ?? ''
  } catch {
    return ''
  }
}

function storeToken(token: string): void {
  try {
    sessionStorage.setItem(verifyTokenKey, token)
  } catch {
    // Private mode: the copy kept in state still confirms this visit.
  }
}

function clearStoredToken(): void {
  try {
    sessionStorage.removeItem(verifyTokenKey)
  } catch {
    // Storage is blocked. Nothing to remove.
  }
}

export function VerifyEmailPage() {
  // Read the token once, then take it out of the address bar. A sign-in in
  // between comes back here without the query, so the token is also kept for
  // this tab.
  const [params] = useSearchParams()
  const [token] = useState(() => {
    const fromUrl = params.get('token') ?? ''
    if (fromUrl) {
      storeToken(fromUrl)
      return fromUrl
    }
    return readStoredToken()
  })
  const verify = useVerifyEmail()
  const auth = useAuth()
  const refreshUser = useRefreshUser()
  const navigate = useNavigate()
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

  // The link is single-use, so send it once, and only for the signed-in account
  // (StrictMode runs effects twice in dev).
  useEffect(() => {
    if (!token || auth.status !== 'authenticated' || started.current) return
    started.current = true
    verify.mutate(
      { token },
      {
        onSuccess: () => {
          clearStoredToken()
          void refreshUser().catch(() => undefined)
        },
        onError: (error) => {
          if (error instanceof ApiError && error.code === 'VERIFY_TOKEN_INVALID') clearStoredToken()
        },
      },
    )
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, auth.status])

  const mismatch = verify.error instanceof ApiError && verify.error.code === 'VERIFY_ACCOUNT_MISMATCH'
  const invalid = !token || (verify.error instanceof ApiError && verify.error.code === 'VERIFY_TOKEN_INVALID')

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Confirm your email</h1>
      {verify.isSuccess ? (
        <div className="mt-6 space-y-3">
          <p role="status" className="rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
            Your email is confirmed. You can now make offers, bid, message sellers and sign NDAs.
          </p>
          <Link to="/listings" className="font-semibold text-brand-700">
            Browse the marketplace
          </Link>
        </div>
      ) : auth.status === 'anonymous' && token ? (
        <div className="mt-6 space-y-3">
          <p className="text-sm text-slate-600">
            Sign in to the account that received this email. The link confirms the address only for the account you are
            signed in to.
          </p>
          <Link to="/login" state={{ from: '/verify-email' }} className="font-semibold text-brand-700">
            Sign in to confirm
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
      ) : mismatch ? (
        <div className="mt-6 space-y-3">
          <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            {verify.error instanceof ApiError ? verify.error.message : 'Sign in to the account this link was sent to.'}
          </p>
          <p className="text-sm text-slate-600">
            The link was not used. Sign in with the account that received the email, then confirm again.
          </p>
          <button
            type="button"
            className="font-semibold text-brand-700"
            onClick={() => {
              void auth.logout().then(() => navigate('/login', { state: { from: '/verify-email' } }))
            }}
          >
            Sign out and switch account
          </button>
        </div>
      ) : verify.error ? (
        <p role="alert" className="mt-6 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
          {verify.error.message}
        </p>
      ) : auth.status === 'loading' || auth.status === 'unavailable' ? (
        <p role="status" className="mt-6 text-slate-600">
          Loading…
        </p>
      ) : (
        <p role="status" className="mt-6 text-slate-600">
          Confirming…
        </p>
      )}
    </div>
  )
}
