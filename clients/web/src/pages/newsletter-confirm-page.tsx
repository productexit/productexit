import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useConfirmNewsletter } from '../features/newsletter/api'
import { ApiError } from '../lib/api'

export function NewsletterConfirmPage() {
  // Read the token once, then take it out of the address bar.
  const [params] = useSearchParams()
  const [token] = useState(() => params.get('token') ?? '')
  const confirm = useConfirmNewsletter()
  const started = useRef(false)

  useEffect(() => {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }, [])

  // The link is single-use, so send it once (StrictMode runs effects twice in dev).
  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    confirm.mutate(token)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  const invalid = !token || (confirm.error instanceof ApiError && confirm.error.code === 'NEWSLETTER_TOKEN_INVALID')

  return (
    <div className="mx-auto max-w-md px-6 py-16">
      <h1 className="text-3xl font-bold">Weekly digest</h1>
      {confirm.isSuccess ? (
        <div className="mt-6 space-y-3">
          <p role="status" className="rounded-md bg-green-50 px-3 py-2 text-sm text-green-800">
            You’re subscribed. The next digest arrives on Monday.
          </p>
          <Link to="/listings" className="font-semibold text-brand-700">Browse the marketplace</Link>
        </div>
      ) : invalid ? (
        <div className="mt-6 space-y-3">
          <p role="alert" className="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            This confirmation link is invalid or has expired.
          </p>
          <Link to="/newsletter" className="font-semibold text-brand-700">Sign up again</Link>
        </div>
      ) : confirm.error ? (
        <p role="alert" className="mt-6 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">{confirm.error.message}</p>
      ) : (
        <p role="status" className="mt-6 text-slate-600">Confirming…</p>
      )}
    </div>
  )
}
