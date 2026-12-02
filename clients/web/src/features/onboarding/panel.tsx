import { useState } from 'react'
import { Link } from 'react-router'
import { useAuth } from '../auth/auth-context'
import { useBuyerProfile } from '../buyers/api'
import { formatBps, usePublicSettings } from '../platform/api'
import { useStudioProducts } from '../studio/api'
import { useSavedSearches, useWatchlist } from '../watch/api'
import { buyerSteps, dismissKey, progress, sellerSteps, type OnboardingStep, type StepState } from './steps'

function stateText(state: StepState, optional: boolean): string {
  switch (state) {
    case 'done':
      return 'Done'
    case 'in_progress':
      return 'In progress'
    case 'todo':
      return optional ? 'Optional' : 'To do'
    case 'info':
      return 'Good to know'
    default: {
      const never: never = state
      return never
    }
  }
}

function readDismissed(key: string): boolean {
  try {
    return window.localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}

function Shell({
  storageKey,
  title,
  intro,
  steps,
}: {
  storageKey: string
  title: string
  intro: string
  steps: OnboardingStep[]
}) {
  const [dismissed, setDismissed] = useState(() => readDismissed(storageKey))
  if (dismissed) return null
  const { done, total } = progress(steps)
  const dismiss = () => {
    try {
      window.localStorage.setItem(storageKey, '1')
    } catch {
      // Storage unavailable: hide for this visit only.
    }
    setDismissed(true)
  }
  const headingId = `${storageKey}-heading`
  return (
    <section aria-labelledby={headingId} data-testid="onboarding" className="rounded-2xl border border-slate-200 bg-white p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id={headingId} className="text-xl font-bold tracking-tight">{title}</h2>
          <p className="mt-1 text-slate-600">{intro}</p>
          <p className="mt-1 text-sm font-medium text-slate-700">{done} of {total} steps done</p>
        </div>
        <button type="button" onClick={dismiss} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-medium hover:border-slate-400">
          Dismiss
        </button>
      </div>
      <ol className="mt-4 divide-y divide-slate-100">
        {steps.map((s) => (
          <li key={s.key} className="flex flex-wrap items-start justify-between gap-3 py-3">
            <div className="max-w-2xl">
              <p className="font-semibold">
                {s.title}{' '}
                <span className={`ml-1 rounded-full px-2 py-0.5 text-xs font-medium ${s.state === 'done' ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-100 text-slate-700'}`}>
                  {s.state === 'done' ? '✓ ' : ''}{stateText(s.state, s.optional)}
                </span>
              </p>
              <p className="mt-0.5 text-sm text-slate-600">{s.detail}</p>
            </div>
            {s.state !== 'done' && (
              <Link to={s.href} className="text-sm font-semibold text-brand-700 hover:underline">
                {s.cta}
              </Link>
            )}
          </li>
        ))}
      </ol>
    </section>
  )
}

/** First-run checklist for buyers. Hidden once dismissed or when every step is done. */
export function BuyerOnboarding({ className = '' }: { className?: string }) {
  const { user } = useAuth()
  const profile = useBuyerProfile(user !== null)
  const searches = useSavedSearches()
  const watchlist = useWatchlist()
  if (!user || !profile.data || !searches.data || !watchlist.data) return null
  const steps = buyerSteps({
    hasBuyerProfile: profile.data.saved,
    savedSearchCount: searches.data.length,
    kycStatus: user.kycStatus,
    watchCount: watchlist.data.length,
  })
  if (steps.every((s) => s.state === 'done')) return null
  return (
    <div className={className}>
      <Shell
        storageKey={dismissKey('buyer', user.id)}
        title="Get started as a buyer"
        intro="A few steps that help you find the right SaaS and get taken seriously by sellers."
        steps={steps}
      />
    </div>
  )
}

/** First-run guidance for sellers: the readiness checklist and fees. */
export function SellerOnboarding() {
  const { user } = useAuth()
  const products = useStudioProducts()
  const settings = usePublicSettings()
  if (!user || !products.data) return null
  const first = products.data[0]
  const steps = sellerSteps({
    listingStatuses: products.data.map((p) => p.listingStatus),
    firstProductHref: first ? `/studio/listings/${first.id}` : null,
    successFeeText: settings.data ? formatBps(settings.data.successFeeBps) : null,
  })
  return (
    <div className="mt-8">
      <Shell
        storageKey={dismissKey('seller', user.id)}
        title="Selling on Product Exit"
        intro="What the Studio checklist means and what it costs to sell."
        steps={steps}
      />
    </div>
  )
}
