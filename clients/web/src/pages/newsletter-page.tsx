import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { FormError } from '../components/form'
import { useSubscribeNewsletter } from '../features/newsletter/api'
import { useTurnstileSiteKey } from '../features/platform/api'
import { Turnstile } from '../features/security/turnstile'

/** Public signup for the weekly digest. Nothing is sent until the emailed link is opened. */
export function NewsletterPage() {
  const [params] = useSearchParams()
  const subscribe = useSubscribeNewsletter()
  const [email, setEmail] = useState('')
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const siteKey = useTurnstileSiteKey()
  // Where the visitor came from, if the link said. Anything odd is left off.
  const from = params.get('source') ?? ''
  const source = /^[a-z0-9_-]{1,40}$/.test(from) ? from : 'newsletter_page'

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    subscribe.mutate(
      { email: email.trim(), source, ...(turnstileToken ? { turnstileToken } : {}) },
      {
        onError: () => {
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  return (
    <div className="mx-auto max-w-xl px-6 py-16">
      <h1 className="font-display text-4xl">The weekly digest</h1>
      <p className="mt-3 text-lg text-slate-600">
        Every Monday: the best new software businesses for sale, what recently sold and at what multiple, and one guide.
      </p>
      {subscribe.isSuccess ? (
        <p role="status" className="mt-8 rounded-xl bg-emerald-50 p-4 text-emerald-900">
          Check your inbox. We sent a link to confirm the address; the digest starts once you open it. If you already
          get the digest, there’s nothing to do.
        </p>
      ) : (
        <form onSubmit={onSubmit} className="mt-8 space-y-4">
          <div>
            <label htmlFor="newsletter-email" className="text-sm font-medium">Email address</label>
            <input
              id="newsletter-email"
              type="email"
              required
              maxLength={254}
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
            />
          </div>
          <Turnstile key={turnstileKey} action="newsletter" onToken={setTurnstileToken} />
          <FormError error={subscribe.error} />
          <button
            type="submit"
            disabled={subscribe.isPending || (siteKey !== '' && turnstileToken === '')}
            className="rounded-xl bg-brand-600 px-5 py-3 font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
          >
            {subscribe.isPending ? 'Sending…' : 'Subscribe'}
          </button>
          <p className="text-sm text-slate-500">
            Unsubscribe from any email in one click. See our{' '}
            <Link to="/legal/privacy" className="font-semibold text-brand-700">privacy policy</Link>.
          </p>
        </form>
      )}
    </div>
  )
}
