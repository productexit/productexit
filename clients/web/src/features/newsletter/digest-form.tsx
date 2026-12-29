import { useCallback, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { useAuth } from '../auth/auth-context'
import { usePublicSettings, useTurnstileSiteKey } from '../platform/api'
import { Turnstile } from '../security/turnstile'
import { useSubscribeNewsletter } from './api'

/**
 * Signup for the weekly digest. Nothing is sent until the emailed link is
 * opened. `source` is the page it is on, counted at /admin/newsletter.
 * The bot check loads once someone uses the form, so pages that only offer it
 * don't contact Cloudflare for every reader; `eager` loads it at once.
 * `inline` is the one-line form for a brand-coloured background, beside its own heading.
 */
export function DigestForm({ source, eager = false, inline = false }: { source: string; eager?: boolean; inline?: boolean }) {
  const subscribe = useSubscribeNewsletter()
  const siteKey = useTurnstileSiteKey()
  const emailId = useId()
  const [email, setEmail] = useState('')
  const [started, setStarted] = useState(eager)
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)
  const doneRef = useRef<HTMLParagraphElement>(null)
  const start = useCallback(() => setStarted(true), [])
  const checking = started && siteKey !== '' && turnstileToken === ''

  // The form goes away once it is sent, so focus moves to the result.
  useEffect(() => {
    if (subscribe.isSuccess) doneRef.current?.focus()
  }, [subscribe.isSuccess])

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (subscribe.isPending) return
    if (siteKey !== '' && turnstileToken === '') {
      start()
      return
    }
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

  if (subscribe.isSuccess) {
    return (
      <p ref={doneRef} tabIndex={-1} role="status" className={`focus:outline-none ${inline ? 'leading-relaxed text-white' : 'rounded-xl bg-emerald-50 p-4 text-emerald-900'}`}>
        Check your inbox. We sent a link to confirm the address; the digest starts once you open it. If you already
        get the digest, there’s nothing to do.
      </p>
    )
  }
  return (
    <form onSubmit={onSubmit} aria-label="Weekly digest" className={`space-y-3 ${inline ? 'text-white' : 'text-ink'}`}>
      <label htmlFor={emailId} className={inline ? 'sr-only' : 'block text-sm font-medium'}>Email address</label>
      <div className={inline ? 'flex rounded-lg border border-white/60 focus-within:border-white focus-within:ring-2 focus-within:ring-white/50' : 'flex flex-wrap gap-3'}>
        <input
          id={emailId}
          type="email"
          required
          maxLength={254}
          autoComplete="email"
          placeholder="you@example.com"
          value={email}
          onFocus={start}
          onChange={(e) => {
            start()
            setEmail(e.target.value)
          }}
          className={
            inline
              ? 'min-h-12 min-w-0 flex-1 bg-transparent px-4 placeholder:text-brand-100 focus:outline-none'
              : 'min-w-0 flex-1 basis-56 rounded-lg border border-slate-300 bg-white px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'
          }
        />
        <button
          type="submit"
          disabled={checking}
          aria-disabled={subscribe.isPending || undefined}
          className={`font-semibold disabled:opacity-60 aria-disabled:opacity-60 ${
            inline ? 'm-1 rounded-md bg-white px-4 text-ink hover:bg-slate-200' : 'rounded-lg bg-brand-600 px-5 py-2.5 text-white hover:bg-brand-700'
          }`}
        >
          {subscribe.isPending ? 'Sending…' : 'Subscribe'}
        </button>
      </div>
      {started && (
        <div className={inline ? 'empty:hidden [&_[role=alert]]:text-white' : 'empty:hidden'}>
          <Turnstile key={turnstileKey} action="newsletter" onToken={setTurnstileToken} />
        </div>
      )}
      <FormError error={subscribe.error} />
      <p className={`text-sm ${inline ? 'text-brand-100' : 'text-slate-500'}`}>
        Unsubscribe from any email in one click. See our{' '}
        <Link to="/legal/privacy" className={inline ? 'text-white underline' : 'font-semibold text-brand-700'}>privacy policy</Link>.
      </p>
    </form>
  )
}

/**
 * The digest offer at the end of a public page, for visitors only: someone
 * signed in has the setting in their account. While the waitlist is on, that
 * is what we ask people to join instead.
 */
export function DigestPanel({ source, title, children, className = '' }: { source: string; title: string; children: ReactNode; className?: string }) {
  const auth = useAuth()
  const settings = usePublicSettings()
  const headingId = useId()
  if (auth.status === 'loading' || auth.status === 'authenticated' || !settings.data || settings.data.waitlistMode) return null
  return (
    <section aria-labelledby={headingId} className={`grid gap-x-10 gap-y-5 rounded-2xl border border-slate-200 bg-white p-7 md:grid-cols-2 ${className}`}>
      <div>
        <h2 id={headingId} className="font-display text-2xl">{title}</h2>
        <p className="mt-2 text-slate-600">{children}</p>
      </div>
      <DigestForm source={source} />
    </section>
  )
}
