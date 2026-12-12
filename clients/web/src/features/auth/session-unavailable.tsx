import { useLayoutEffect, useRef, useState } from 'react'
import { MAIN_CONTENT_ID } from '../../components/skip-link'
import { useAuth } from './auth-context'

/**
 * Stands in for a private page while the API can't say whether the visitor is
 * signed in. The auth provider keeps retrying, and the page replaces this by itself.
 */
export function SessionUnavailable() {
  const { retrySession } = useAuth()
  const [attempt, setAttempt] = useState<'none' | 'pending' | 'failed'>('none')
  const button = useRef<HTMLButtonElement>(null)

  // The page that replaces this removes the button: keep a keyboard user's place.
  // The page can bring its own <main> (Studio), so look once it's in the document.
  useLayoutEffect(() => {
    const el = button.current
    return () => {
      if (!el || document.activeElement !== el) return
      queueMicrotask(() => document.getElementById(MAIN_CONTENT_ID)?.focus())
    }
  }, [])

  async function retry() {
    if (attempt === 'pending') return
    setAttempt('pending')
    await retrySession()
    setAttempt('failed')
  }

  return (
    <div className="mx-auto max-w-lg px-6 py-24 text-center">
      <h1 className="font-display text-4xl text-ink">We can’t load this page right now</h1>
      <p className="mt-3 text-slate-600">
        Product Exit is busy or not answering, so we couldn’t check your session. This doesn’t sign you out, and we’ll
        keep trying.
      </p>
      <button
        ref={button}
        type="button"
        aria-disabled={attempt === 'pending' || undefined}
        onClick={() => void retry()}
        className="mt-8 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-60"
      >
        Try again
      </button>
      <p role="status" className="mt-4 text-sm text-slate-600">
        {attempt === 'pending' && 'Trying again…'}
        {attempt === 'failed' && 'We still can’t check your session. We’ll keep trying.'}
      </p>
    </div>
  )
}
