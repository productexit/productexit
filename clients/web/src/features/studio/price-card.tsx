import { useId, useState, type ReactNode } from 'react'
import { dollarsToCents, money, shortDate } from '../../lib/format'
import { listingTypeLabel, listingTypes } from '../marketplace/labels'
import type { ListingType } from '../marketplace/schemas'
import { usePublicSettings } from '../platform/api'
import { useUpdateListing } from './api'
import type { StudioProduct } from './schemas'

const STEP = 50_000 // $500
const roundDown = (cents: number) => Math.max(STEP, Math.floor(cents / STEP) * STEP)

const inputClass =
  'w-full rounded-lg border border-slate-300 py-2.5 pr-3 pl-7 font-mono focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function DollarField({
  label,
  hint,
  cents,
  onCommit,
}: {
  label: string
  hint?: ReactNode
  cents: number | null
  onCommit: (cents: number) => void
}) {
  const id = useId()
  const [text, setText] = useState(cents === null ? '' : Math.round(cents / 100).toLocaleString('en-US'))
  const commit = () => {
    const next = dollarsToCents(text)
    if (next !== null && next !== cents) onCommit(next)
  }
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium">{label}</label>
      <div className="relative mt-1">
        <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">$</span>
        <input id={id} inputMode="numeric" autoComplete="off" value={text} className={inputClass}
          aria-describedby={hint ? `${id}-hint` : undefined}
          onChange={(e) => setText(e.target.value.replace(/[^\d,]/g, ''))}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit()
          }} />
      </div>
      {hint && <p id={`${id}-hint`} className="mt-1 text-sm text-slate-500">{hint}</p>}
    </div>
  )
}

/** Price and format: a fixed price, or an auction (starting bid, minimum price, duration). */
export function PriceCard({ product }: { product: StudioProduct }) {
  const update = useUpdateListing(product.id)
  const settings = usePublicSettings()
  const listing = product.listing
  const type: ListingType = listing?.listingType ?? 'fixed_price'
  const saved = listing?.askingPriceCents ?? product.suggestedPriceCents
  // The parent keys this card on the saved listing, so a save resets the drafts.
  const [price, setPrice] = useState(saved)
  const sliderId = useId()
  const durationId = useId()
  const editable = !listing || listing.status === 'draft' || listing.status === 'withdrawn'
  const annual = product.mrrCents && product.mrrCents > 0 ? product.mrrCents * 12 : null
  const durations = settings.data?.auctionDurationsDays ?? [3, 5, 7, 10, 14, 30]

  const min = annual ? Math.max(STEP, Math.round(annual / 2 / STEP) * STEP) : STEP
  const max = Math.max(annual ? Math.round((annual * 6) / STEP) * STEP : 10_000_000, saved * 2)
  const savePrice = () => {
    if (price !== saved) update.mutate({ askingPriceCents: price })
  }

  // The toggle moves as soon as it's clicked; it snaps back if the save fails.
  const [picked, setPicked] = useState<ListingType | null>(null)
  const shownType = update.isError ? type : (picked ?? type)

  function switchTo(next: ListingType) {
    if (next === type) return
    setPicked(next)
    if (next === 'auction') {
      // Sensible starting point: open at half the price, with the price as the minimum.
      const reserve = Math.max(saved, STEP)
      update.mutate({ listingType: 'auction', askingPriceCents: roundDown(reserve / 2), reservePriceCents: reserve, auctionDays: 7 })
    } else {
      update.mutate({ listingType: 'fixed_price', askingPriceCents: listing?.reservePriceCents ?? saved })
    }
  }

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">Price &amp; format</h2>

      {editable && (
        <div role="radiogroup" aria-label="Listing format" className="relative mt-4 grid grid-cols-2 gap-1 rounded-xl bg-slate-100 p-1">
          {/* One pill slides between the two options rather than each button toggling its own background. */}
          <span aria-hidden="true"
            className={`absolute inset-y-1 left-1 w-[calc(50%-0.375rem)] rounded-lg bg-white shadow-sm transition-transform duration-[420ms] ease-spring ${
              listingTypes.indexOf(shownType) === 1 ? 'translate-x-[calc(100%+0.25rem)]' : ''
            }`} />
          {listingTypes.map((t) => (
            <button key={t} type="button" role="radio" aria-checked={shownType === t} disabled={update.isPending} onClick={() => switchTo(t)}
              className={`relative rounded-lg py-2 text-[15px] font-semibold ${shownType === t ? 'text-ink' : 'text-slate-600 hover:text-ink'}`}>
              {listingTypeLabel(t)}
            </button>
          ))}
        </div>
      )}

      {type === 'fixed_price' ? (
        <>
          <p className="font-display mt-5 text-5xl">{money(price)}</p>
          {annual && <p className="mt-2 font-mono text-sm text-slate-600">≈ {(price / annual).toFixed(1)}× annualized revenue</p>}
          {editable ? (
            <>
              <label htmlFor={sliderId} className="mt-6 block text-[15px] text-slate-600">Drag to set a price</label>
              <input id={sliderId} type="range" min={min} max={max} step={STEP} value={Math.min(Math.max(price, min), max)}
                onChange={(e) => setPrice(Number(e.target.value))} onPointerUp={savePrice} onKeyUp={savePrice} onBlur={savePrice}
                aria-valuetext={money(price)} className="mt-3 w-full accent-brand-600" />
            </>
          ) : (
            <p className="mt-4 text-sm text-slate-600">Listed at this price.</p>
          )}
        </>
      ) : editable && listing ? (
        <div className="mt-5 space-y-4">
          <DollarField label="Starting bid" cents={listing.askingPriceCents} hint="Bidding opens here."
            onCommit={(c) => update.mutate({ askingPriceCents: c })} />
          <DollarField label="Minimum price" cents={listing.reservePriceCents}
            hint="Hidden from buyers. If bidding ends below it, you choose whether to sell."
            onCommit={(c) => update.mutate({ reservePriceCents: c })} />
          <div>
            <label htmlFor={durationId} className="text-sm font-medium">Duration</label>
            <select id={durationId} value={listing.auctionDays ?? ''} onChange={(e) => update.mutate({ auctionDays: Number(e.target.value) })}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none">
              {listing.auctionDays === null && <option value="" disabled>Choose…</option>}
              {durations.map((d) => <option key={d} value={d}>{d} days</option>)}
            </select>
            <p className="mt-1 text-sm text-slate-500">The clock starts when you list. Late bids extend it by 10 minutes.</p>
          </div>
        </div>
      ) : listing ? (
        <dl className="mt-5 space-y-2 text-[15px]">
          <div className="flex justify-between"><dt className="text-slate-500">Starting bid</dt><dd className="font-mono">{money(listing.askingPriceCents)}</dd></div>
          {listing.reservePriceCents !== null && (
            <div className="flex justify-between"><dt className="text-slate-500">Minimum price</dt><dd className="font-mono">{money(listing.reservePriceCents)}</dd></div>
          )}
          {listing.endsAt && (
            <div className="flex justify-between"><dt className="text-slate-500">Ends</dt><dd>{shortDate(listing.endsAt)}</dd></div>
          )}
        </dl>
      ) : null}

      {update.error && <p role="alert" className="mt-3 text-sm text-red-700">{update.error.message}</p>}
      {editable && listing?.priceConfirmedAt && (
        <p className="mt-3 text-sm font-medium text-brand-700">Confirmed. Changing it needs a new confirmation.</p>
      )}
      <p className="mt-5 text-[15px] leading-relaxed text-slate-700">
        {annual
          ? `Based on ${money(product.mrrCents ?? 0)} ${product.revenueVerified ? 'verified ' : ''}MRR (${money(annual)} a year). `
          : 'No revenue yet, so price on traction and the code. '}
        {type === 'fixed_price' ? 'You set the price; buyers can still make offers.' : 'Buyers bid against each other; the highest bid wins.'}
      </p>
    </section>
  )
}
