import { useId } from 'react'
import { Link, useSearchParams } from 'react-router'
import { activityTime, money, shortDate } from '../lib/format'
import { useMyOffers } from '../features/deals/api'
import { BuyerOfferActions } from '../features/offers/buyer-actions'
import { OfferHistory } from '../features/offers/history'
import { buyerOfferLabel } from '../features/offers/labels'
import { useReceivedOffers, useStudioProducts } from '../features/studio/api'
import { receivedOfferStatusLabel, receivedOfferStatusTone } from '../features/studio/labels'
import { BuyerCard } from '../features/buyers/buyer-card'
import { OfferDecision } from '../features/studio/offer-decision'
import type { Offer, ReceivedOffer } from '../features/studio/schemas'

const views = ['open', 'decided', 'all'] as const
type View = (typeof views)[number]

function parseView(v: string | null): View {
  return views.find((x) => x === v) ?? 'open'
}

function viewLabel(v: View): string {
  switch (v) {
    case 'open':
      return 'Open'
    case 'decided':
      return 'Decided'
    case 'all':
      return 'All'
    default: {
      const exhaustive: never = v
      return exhaustive
    }
  }
}

function inView(o: ReceivedOffer, v: View): boolean {
  switch (v) {
    case 'open':
      return o.status === 'pending'
    case 'decided':
      return o.status !== 'pending'
    case 'all':
      return true
    default: {
      const exhaustive: never = v
      return exhaustive
    }
  }
}

/** "88% of asking", "Above asking (+4%)", or "At asking". */
function vsAsking(o: ReceivedOffer): string {
  const pct = Math.round((o.amountCents / o.askingPriceCents) * 100)
  if (pct === 100) return 'At asking'
  if (pct > 100) return `${pct - 100}% above asking`
  return `${pct}% of asking`
}


/** Offers this account has made on other people's listings. */
function SentOffers({ offers }: { offers: Offer[] }) {
  if (offers.length === 0) return null
  return (
    <section aria-labelledby="sent-offers" className="mt-8">
      <h2 id="sent-offers" className="text-2xl font-bold tracking-tight">Offers you've made</h2>
      <p className="mt-1 text-slate-600">These are on other sellers' listings. They review them in their own Studio.</p>
      <ul className="mt-4 divide-y divide-slate-200 rounded-2xl border border-slate-200 bg-white px-7">
        {offers.map((o) => (
          <li key={o.id} className="flex flex-wrap items-center gap-4 py-5">
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                <Link to={`/listings/${o.listingId}`} className="text-lg font-semibold hover:text-brand-700">{o.productName}</Link>
                <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${receivedOfferStatusTone(o.status)}`}>
                  {buyerOfferLabel(o)}
                </span>
              </div>
              <p className="mt-0.5 text-sm text-slate-500">
                Sent {shortDate(o.createdAt)}
                {o.decidedAt && o.status !== 'pending' && ` · decided ${activityTime(o.decidedAt)}`}
              </p>
              {o.history.length < 2 && o.message && <p className="mt-2 max-w-prose text-[15px] text-slate-600">“{o.message}”</p>}
              <OfferHistory offer={o} me="buyer" currency={o.currency} />
            </div>
            <p className="font-mono text-xl">{money(o.amountCents, o.currency)}</p>
            {o.dealId && (
              <Link to={`/deals/${o.dealId}`} className="text-[15px] font-semibold text-brand-600 hover:text-brand-800">
                Open deal room
              </Link>
            )}
            {o.status === 'pending' && (
              <div className="basis-full">
                <BuyerOfferActions offer={{ ...o, inspectionDays: o.proposedInspectionDays, supportDays: o.proposedSupportDays }} currency={o.currency} listingName={o.productName} assetType={o.assetType} />
              </div>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}

function OfferRow({ offer: o }: { offer: ReceivedOffer }) {
  // An offer doesn't say what is being sold, but the seller's own product does.
  const assetType = useStudioProducts().data?.find((p) => p.id === o.productId)?.assetType
  const decidable = o.status === 'pending' && o.awaiting === 'seller' && o.listingStatus === 'published'
  return (
    <li className="py-5">
      <BuyerCard buyer={o.buyer} />
      <div className="mt-3 flex flex-wrap items-start gap-x-6 gap-y-2">
        <div className="min-w-0 flex-1 basis-60">
          <div className="flex flex-wrap items-center gap-2">
            <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${receivedOfferStatusTone(o.status)}`}>
              {receivedOfferStatusLabel(o.status)}
            </span>
          </div>
          <p className="mt-0.5 text-sm text-slate-500">
            on <Link to={`/studio/listings/${o.productId}`} className="font-medium text-slate-700 hover:text-brand-700">{o.productName}</Link>
            {' · '}received {activityTime(o.createdAt)}
            {o.decidedAt && o.status !== 'pending' && ` · decided ${activityTime(o.decidedAt)}`}
          </p>
        </div>
        <div className="text-right">
          <p className="font-mono text-xl">{money(o.amountCents, o.currency)}</p>
          <p className="text-sm text-slate-500">{vsAsking(o)} · asking {money(o.askingPriceCents, o.currency)}</p>
          <p className="text-sm text-slate-500">{o.saleType === 'share' ? 'Share sale' : 'Asset sale'}</p>
        </div>
      </div>
      {o.history.length < 2 && o.message && <p className="mt-2 max-w-prose text-[15px] text-slate-600">“{o.message}”</p>}
      <OfferHistory offer={o} me="seller" currency={o.currency} />
      {decidable && (
        <div className="mt-3">
          <OfferDecision
            offerId={o.id}
            productId={o.productId}
            productName={o.productName}
            supportDays={o.proposedSupportDays ?? o.supportDays}
            nonCompeteMonths={o.nonCompeteMonths}
            currency={o.currency}
            amountCents={o.amountCents}
            useLoi={o.useLoi}
            feeBps={o.feeBps}
            assetType={assetType}
          />
        </div>
      )}
      {o.status === 'pending' && o.awaiting === 'buyer' && (
        <p className="mt-2 text-sm text-slate-500">You countered. It's the buyer's move.</p>
      )}
      {o.pausedAt && o.status === 'pending' && (
        <p className="mt-2 text-sm text-slate-500">Paused: the seller is in exclusive talks.</p>
      )}
      {o.status === 'pending' && o.awaiting === 'seller' && !decidable && !o.pausedAt && (
        <p className="mt-2 text-sm text-slate-500">This listing isn't taking offers right now.</p>
      )}
      {o.dealId && (
        <Link to={`/deals/${o.dealId}`} className="mt-3 inline-block text-[15px] font-semibold text-brand-600 hover:text-brand-800">
          Open deal room
        </Link>
      )}
    </li>
  )
}

/** Studio → Offers: offers buyers have made on the seller's listings. */
export function StudioOffersPage() {
  const offers = useReceivedOffers()
  const sent = useMyOffers()
  const [params, setParams] = useSearchParams()
  const productSelectId = useId()
  const view = parseView(params.get('status'))
  const all = offers.data ?? []
  const sentOffers = sent.data ?? []
  const products = [...new Map(all.map((o) => [o.productId, o.productName])).entries()].sort((a, b) => a[1].localeCompare(b[1]))
  const productId = products.some(([id]) => id === params.get('product')) ? params.get('product') : null
  const forProduct = productId ? all.filter((o) => o.productId === productId) : all
  const shown = forProduct.filter((o) => inView(o, view))

  const update = (key: 'status' | 'product', value: string | null) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace: true })
  }

  return (
    <div>
      <h1 className="font-display text-5xl">Offers</h1>
      <p className="mt-2 text-lg text-slate-600">
        Review what buyers have offered on your listings, and the offers you've made on other products.
        Accepting one opens a deal room and declines the rest.
      </p>

      {sent.isLoadingError && <p role="alert" className="mt-6 text-red-700">{sent.error.message}</p>}

      {offers.isPending || (!offers.isLoadingError && all.length === 0 && sent.isPending) ? (
        <p className="mt-10 text-slate-500 animate-loading">Loading offers…</p>
      ) : offers.isLoadingError ? (
        <p role="alert" className="mt-10 text-red-700">{offers.error.message}</p>
      ) : (
        <>
          {all.length === 0 && <SentOffers offers={sentOffers} />}
          <div className="mt-8 flex flex-wrap items-center justify-between gap-4">
            <div role="group" aria-label="Show offers" className="flex gap-1 rounded-xl border border-slate-200 bg-white p-1">
              {views.map((v) => {
                const n = forProduct.filter((o) => inView(o, v)).length
                return (
                  <button key={v} type="button" aria-pressed={view === v} onClick={() => update('status', v === 'open' ? null : v)}
                    className={`rounded-lg px-4 py-2 text-[15px] font-semibold ${view === v ? 'bg-ink text-white' : 'text-slate-600 hover:text-ink'}`}>
                    {viewLabel(v)} <span className="font-mono">{n}</span>
                  </button>
                )
              })}
            </div>
            {products.length > 1 && (
              <div className="flex items-center gap-2">
                <label htmlFor={productSelectId} className="text-sm font-medium text-slate-600">Product</label>
                <select id={productSelectId} value={productId ?? ''} onChange={(e) => update('product', e.target.value || null)}
                  className="rounded-lg border border-slate-300 bg-white px-3 py-2 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none">
                  <option value="">All products</option>
                  {products.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
                </select>
              </div>
            )}
          </div>

          <section aria-label={`${viewLabel(view)} offers`} className="mt-4 rounded-2xl border border-slate-200 bg-white px-7 py-2">
            {shown.length === 0 ? (
              <p className="py-5 text-slate-600">
                {all.length === 0
                  ? 'No offers on your listings yet. Buyers can make offers once a fixed-price listing is published.'
                  : view === 'open' ? 'No open offers. You\'re all caught up.' : 'Nothing here yet.'}
              </p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {shown.map((o) => <OfferRow key={o.id} offer={o} />)}
              </ul>
            )}
          </section>
          {all.length > 0 && <SentOffers offers={sentOffers} />}
        </>
      )}
    </div>
  )
}
