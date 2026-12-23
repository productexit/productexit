import { Link } from 'react-router'
import { money, shortDate } from '../lib/format'
import { useDeals, useMyOffers } from '../features/deals/api'
import { dealStatusLabel } from '../features/deals/labels'
import { BuyerOfferActions } from '../features/offers/buyer-actions'
import { OfferHistory } from '../features/offers/history'
import { buyerOfferLabel } from '../features/offers/labels'

/** "My deals": deals you're buying or selling, plus offers you've made. */
export function DealsPage() {
  const deals = useDeals()
  const offers = useMyOffers()

  return (
    <div className="bg-slate-50">
      <div className="mx-auto max-w-5xl px-6 py-12 lg:px-10">
        <h1 className="font-display text-5xl">My deals</h1>

        <section className="mt-8 rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="deals-heading">
          <h2 id="deals-heading" className="text-2xl font-bold tracking-tight">Deals</h2>
          {deals.isPending ? (
            <p className="mt-4 text-slate-500 animate-loading">Loading…</p>
          ) : deals.isLoadingError ? (
            <p role="alert" className="mt-4 text-red-700">{deals.error.message}</p>
          ) : deals.data.length === 0 ? (
            <p className="mt-4 text-slate-600">
              No deals yet. <Link to="/listings" className="font-semibold text-brand-600">Browse the marketplace</Link> or accept an offer in your{' '}
              <Link to="/studio" className="font-semibold text-brand-600">Studio</Link>.
            </p>
          ) : (
            <ul className="mt-4 divide-y divide-slate-200">
              {deals.data.map((d) => (
                <li key={d.id}>
                  <Link to={`/deals/${d.id}`} className="flex flex-wrap items-center gap-4 py-4 hover:bg-slate-50">
                    <div className="min-w-0 flex-1">
                      <p className="text-lg font-semibold">{d.productName}</p>
                      <p className="text-sm text-slate-500">
                        {d.reference} · you're the {d.role} · with {d.counterpart.displayName} · opened {shortDate(d.createdAt)}
                      </p>
                    </div>
                    <span className="rounded-full bg-brand-50 px-3 py-1 text-sm font-semibold text-brand-700">{dealStatusLabel(d.status)}</span>
                    <span className="font-mono">{money(d.amountCents, d.currency)}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="mt-6 rounded-2xl border border-slate-200 bg-white p-7" aria-labelledby="offers-heading">
          <h2 id="offers-heading" className="text-2xl font-bold tracking-tight">Your offers</h2>
          {offers.isPending ? (
            <p className="mt-4 text-slate-500 animate-loading">Loading…</p>
          ) : offers.isLoadingError ? (
            <p role="alert" className="mt-4 text-red-700">{offers.error.message}</p>
          ) : offers.data.length === 0 ? (
            <p className="mt-4 text-slate-600">
              You haven't made any offers. Open a listing on the <Link to="/listings" className="font-semibold text-brand-600">marketplace</Link> and
              choose “Make an offer”, or <Link to="/account/saved-searches" className="font-semibold text-brand-600">save a search</Link> to
              hear about new ones.
            </p>
          ) : (
            <ul className="mt-4 divide-y divide-slate-200">
              {offers.data.map((o) => (
                <li key={o.id} className="flex flex-wrap items-center gap-4 py-4">
                  <div className="min-w-0 flex-1">
                    <Link to={`/listings/${o.listingId}`} className="text-lg font-semibold hover:text-brand-700">{o.productName}</Link>
                    <p className="text-sm text-slate-500">{buyerOfferLabel(o)} · {shortDate(o.createdAt)}</p>
                    <OfferHistory offer={o} me="buyer" currency={o.currency} />
                  </div>
                  <span className="font-mono">{money(o.amountCents, o.currency)}</span>
                  {o.dealId && <Link to={`/deals/${o.dealId}`} className="text-sm font-semibold text-brand-600">Open deal room</Link>}
                  {o.status === 'pending' && (
                    <div className="basis-full">
                      <BuyerOfferActions offer={{ ...o, inspectionDays: o.proposedInspectionDays, supportDays: o.proposedSupportDays }} currency={o.currency} listingName={o.productName} assetType={o.assetType} />
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  )
}
