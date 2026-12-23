import { isGone } from '../lib/api'
import { NotFoundPage } from '../pages/not-found-page'

/** A public page whose data didn't load: "not found" only when the server said so, otherwise a way to try again. */
export function PageError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  if (isGone(error)) return <NotFoundPage />
  return (
    <div className="mx-auto max-w-2xl px-6 py-24 text-center">
      <h1 className="font-display text-3xl">We couldn't load this page</h1>
      <p role="alert" className="mt-3 text-slate-600">{error.message}</p>
      <button type="button" onClick={onRetry} className="press mt-6 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">
        Try again
      </button>
    </div>
  )
}
