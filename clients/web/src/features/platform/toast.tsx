import { useEffect, useState } from 'react'
import { onRateLimited } from '../../lib/api'

/** Tells the person to slow down when the API answers 429. The message names the wait. */
export function RateLimitToastHost() {
  const [message, setMessage] = useState<string | null>(null)
  useEffect(
    () =>
      onRateLimited((error) => {
        setMessage(error.message)
      }),
    [],
  )
  useEffect(() => {
    if (!message) return
    const timer = setTimeout(() => setMessage(null), 8000)
    return () => clearTimeout(timer)
  }, [message])
  // The live region stays mounted so screen readers announce the text when it
  // arrives; a region inserted together with its text is often missed. It is
  // aria-live without role="status", so page status messages stay the only status role.
  return (
    <div aria-live="polite" aria-atomic="true" className="fixed bottom-4 left-1/2 z-50 max-w-md -translate-x-1/2">
      {message && (
        <div className="flex items-center gap-3 rounded-lg bg-ink px-4 py-3 text-sm text-white shadow-lg">
          <span>{message}</span>
          <button type="button" onClick={() => setMessage(null)} className="font-semibold underline underline-offset-2">
            Dismiss
          </button>
        </div>
      )}
    </div>
  )
}
