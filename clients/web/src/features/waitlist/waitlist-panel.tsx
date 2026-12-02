import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { HERO_SCOPE } from '../../lib/positioning'
import { useTurnstileSiteKey } from '../platform/api'
import { Turnstile } from '../security/turnstile'
import { useJoinWaitlist, type WaitlistRole } from './api'

/** Shown in place of the marketplace while platform_settings.waitlist_mode is on. */
export function WaitlistPanel() {
  const join = useJoinWaitlist()
  const siteKey = useTurnstileSiteKey()
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<WaitlistRole>('both')
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileKey, setTurnstileKey] = useState(0)

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    join.mutate(
      { email: email.trim(), role, source: 'waitlist_panel', ...(turnstileToken ? { turnstileToken } : {}) },
      {
        onError: () => {
          setTurnstileToken('')
          setTurnstileKey((n) => n + 1)
        },
      },
    )
  }

  return (
    <section aria-labelledby="waitlist-heading" className="bg-ink text-white">
      <div className="mx-auto max-w-2xl px-6 py-24 lg:py-32">
        <p className="font-mono text-xs tracking-[0.18em] text-brand-300 uppercase">Coming soon</p>
        <h1 id="waitlist-heading" className="font-display mt-6 text-5xl leading-[1.05] sm:text-6xl">
          Join the waitlist
        </h1>
        <p className="mt-6 text-lg leading-relaxed text-slate-300">
          Product Exit is opening soon: a marketplace for buying and selling software businesses, with escrow and a
          guided handover. {HERO_SCOPE} Leave your email and we will tell you when we launch.
        </p>
        {join.isSuccess ? (
          <p role="status" className="mt-8 rounded-xl bg-emerald-50 p-4 text-emerald-900">
            Thanks, you are on the list. We will email you at launch.
          </p>
        ) : (
          <form onSubmit={onSubmit} className="mt-8 space-y-4 text-slate-900">
            <div>
              <label htmlFor="waitlist-email" className="text-sm font-medium text-white">Email address</label>
              <input
                id="waitlist-email"
                type="email"
                required
                maxLength={254}
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="waitlist-role" className="text-sm font-medium text-white">I want to</label>
              <select
                id="waitlist-role"
                value={role}
                onChange={(e) => setRole(e.target.value as WaitlistRole)}
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5"
              >
                <option value="both">Buy and sell</option>
                <option value="buyer">Buy a product</option>
                <option value="seller">Sell a product</option>
              </select>
            </div>
            <Turnstile key={turnstileKey} action="waitlist" onToken={setTurnstileToken} />
            <FormError error={join.error} />
            <button
              type="submit"
              disabled={join.isPending || (siteKey !== '' && turnstileToken === '')}
              className="rounded-xl bg-white px-5 py-3 font-semibold text-ink hover:bg-slate-200 disabled:opacity-60"
            >
              {join.isPending ? 'Joining…' : 'Join the waitlist'}
            </button>
          </form>
        )}
        <p className="mt-8 text-sm text-slate-400">
          Already have an account? <Link to="/login" className="font-semibold text-white underline">Sign in</Link>. See our{' '}
          <Link to="/legal/privacy" className="font-semibold text-white underline">privacy policy</Link>.
        </p>
      </div>
    </section>
  )
}
