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
  if (!message) return null
  return (
    <div
      role="status"
      className="fixed bottom-4 left-1/2 z-50 flex max-w-md -translate-x-1/2 items-center gap-3 rounded-lg bg-ink px-4 py-3 text-sm text-white shadow-lg"
    >
      <span>{message}</span>
      <button type="button" onClick={() => setMessage(null)} className="font-semibold underline underline-offset-2">
        Dismiss
      </button>
    </div>
  )
}
