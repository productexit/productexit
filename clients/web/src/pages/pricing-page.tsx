import { Link } from 'react-router'
import { FormError } from '../components/form'
import { useAuth } from '../features/auth/auth-context'
import { intervalLabel, isProPlan, useBillingCatalog, useCheckout, useMyBilling } from '../features/billing/api'
import { formatBps, usePublicSettings, type PublicSettings } from '../features/platform/api'
import { formatMoney } from '../lib/money'

function comparison(s: PublicSettings): { feature: string; free: string; pro: string }[] {
  return [
    {
      feature: 'New listings',
      free: s.earlyAccessHours > 0 ? `After ${s.earlyAccessHours} hours` : 'As they are published',
      pro: s.earlyAccessHours > 0 ? `${s.earlyAccessHours} hours early` : 'As they are published',
    },
    { feature: 'Saved searches', free: String(s.freeSavedSearchLimit), pro: 'Unlimited' },
    { feature: 'Search alerts', free: 'Daily or weekly', pro: 'Instant, daily or weekly' },
    { feature: 'Watchlist', free: `${s.freeWatchlistLimit} listings`, pro: 'Unlimited' },
    { feature: 'Metrics history', free: 'Last 12 months', pro: 'Full history' },
    { feature: 'CSV export of metrics', free: 'Not included', pro: 'Included' },
    { feature: '“Pro buyer” badge for sellers to see', free: 'Not included', pro: 'Included' },
  ]
}

/** Free and Pro buyer plans side by side. Prices come from the billing catalog. */
export function PricingPage() {
  const settings = usePublicSettings()
  const catalog = useBillingCatalog()
  const signedIn = useAuth().status === 'authenticated'
  const billing = useMyBilling({ enabled: signedIn })
  const checkout = useCheckout()

  const plans = (catalog.data ?? []).filter(isProPlan).sort((a, b) => a.interval.localeCompare(b.interval))
  const proKeys = new Set(plans.map((p) => p.key))
  const isPro = billing.data?.entitlements.some((e) => e.active && proKeys.has(e.productKey)) ?? false

  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-4xl">Pricing</h1>
      <p className="mt-2 text-slate-600">
        Listing is free, and sellers pay a success fee only when a sale closes. Browsing and making offers are free, and Pro is for buyers who want to move first.
      </p>
      {settings.isLoadingError ? (
        <p role="alert" className="mt-8 text-red-700">{settings.error.message}</p>
      ) : !settings.data ? (
        <p className="mt-8 text-slate-500 animate-loading">Loading…</p>
      ) : (
        <div className="relative mt-8 overflow-x-auto rounded-2xl border border-slate-200 bg-white">
          <table className="w-full text-left text-[15px]">
            <thead>
              <tr className="border-b border-slate-200">
                <th scope="col" className="p-4"><span className="sr-only">Feature</span></th>
                <th scope="col" className="p-4 text-lg font-bold">Free</th>
                <th scope="col" className="p-4 text-lg font-bold text-brand-700">Pro</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {comparison(settings.data).map((row) => (
                <tr key={row.feature}>
                  <th scope="row" className="p-4 font-medium">{row.feature}</th>
                  <td className="p-4 text-slate-600">{row.free}</td>
                  <td className="p-4 font-semibold">{row.pro}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <section aria-labelledby="pro-heading" className="mt-8 rounded-2xl border border-brand-200 bg-brand-50 p-6">
        <h2 id="pro-heading" className="text-xl font-bold">Get Pro</h2>
        {isPro ? (
          <p className="mt-2">
            You're a Pro buyer. <Link to="/account/billing" className="font-semibold text-brand-700 underline">Manage your plan</Link>
          </p>
        ) : catalog.isPending ? (
          <p className="mt-2 text-slate-500 animate-loading">Loading…</p>
        ) : catalog.isLoadingError ? (
          <p role="alert" className="mt-2 text-red-700">{catalog.error.message}</p>
        ) : plans.length === 0 ? (
          <p className="mt-2 text-slate-600">Pro isn't on sale yet.</p>
        ) : (
          <ul className="mt-4 flex flex-wrap gap-4">
            {plans.map((p) => (
              <li key={p.key} className="min-w-56 flex-1 rounded-xl bg-white p-5">
                <p className="font-semibold">{p.name}</p>
                <p className="mt-1">
                  <span className="text-3xl font-bold">{formatMoney(p.amountCents, p.currency.toUpperCase())}</span>{' '}
                  <span className="text-slate-500">{intervalLabel(p)}</span>
                </p>
                {!p.synced ? (
                  <p className="mt-3 text-sm text-slate-500">Not available yet.</p>
                ) : signedIn ? (
                  <button type="button" disabled={checkout.isPending} onClick={() => checkout.mutate({ productKey: p.key, returnPath: '/pricing' })}
                    className="press mt-3 w-full rounded-lg bg-brand-600 py-2.5 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
                    Subscribe
                  </button>
                ) : (
                  <Link to="/login" state={{ from: '/pricing' }} className="press mt-3 block rounded-lg bg-brand-600 py-2.5 text-center font-semibold text-white hover:bg-brand-700">
                    Sign in to subscribe
                  </Link>
                )}
              </li>
            ))}
          </ul>
        )}
        <div className="mt-3"><FormError error={checkout.error} /></div>
        <p className="mt-3 text-sm text-slate-600">Cancel any time from your billing page. Pro lasts to the end of the period you paid for.</p>
      </section>

      {settings.data && (
        <section aria-labelledby="selling-heading" className="mt-10">
          <h2 id="selling-heading" className="text-xl font-bold">Selling</h2>
          <p className="mt-2 text-slate-600">
            Listing is free. When a sale closes, the seller pays a success fee, normally {formatBps(settings.data.successFeeBps, 'en-US')} of the sale price.{' '}
            <Link to="/legal/fees" className="font-semibold text-brand-700">All fees</Link>
          </p>
        </section>
      )}
    </div>
  )
}
