import { useState } from 'react'
import { Link } from 'react-router'

const STORAGE_KEY = 'productexit.cookieNoticeDismissed'

function dismissed(): boolean {
  try {
    return localStorage.getItem(STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

/**
 * Product Exit sets only the essential sign-in cookie and measures with
 * cookieless analytics, so this is a notice, not a consent wall. If a
 * non-essential tracker is ever added, replace it with a real consent banner.
 */
export function CookieNotice() {
  const [hidden, setHidden] = useState(dismissed)
  if (hidden) return null
  return (
    <div role="region" aria-label="Cookies" className="fixed inset-x-0 bottom-0 z-40 border-t border-slate-200 bg-white/95 px-6 py-3 text-sm text-slate-700 shadow-lg backdrop-blur">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-4 gap-y-2">
        <p>
          Product Exit uses only the cookie that keeps you signed in. Our analytics don't use cookies.{' '}
          <Link to="/legal/cookies" className="font-semibold text-brand-700 underline underline-offset-2">Cookie policy</Link>
        </p>
        <button
          type="button"
          onClick={() => {
            try {
              localStorage.setItem(STORAGE_KEY, '1')
            } catch {
              // Storage can be blocked; the notice just comes back next visit.
            }
            setHidden(true)
          }}
          className="ml-auto rounded-lg border border-slate-300 px-3 py-1 font-semibold hover:bg-slate-50"
        >
          Got it
        </button>
      </div>
    </div>
  )
}
