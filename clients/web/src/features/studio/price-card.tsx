import { useId, useState, type ReactNode } from 'react'
import { currencySymbol, centsToText, money, moneyKeystrokes, moneyTextToCents, shortDate, symbolPadding } from '../../lib/format'
import { listingTypeLabel, listingTypes } from '../marketplace/labels'
import type { ListingType } from '../marketplace/schemas'
import { usePublicSettings } from '../platform/api'
import { useUpdateListing } from './api'
import { loiRule } from './loi-rule'
import type { StudioProduct } from './schemas'

const STEP = 50_000 // $500
const roundDown = (cents: number) => Math.max(STEP, Math.floor(cents / STEP) * STEP)

const inputClass =
  'w-full rounded-lg border border-slate-300 py-2.5 pr-3 font-mono focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

function MoneyField({
  label,
  hint,
  currency,
  cents,
  shown = cents,
  onCommit,
}: {
  label: string
  hint?: ReactNode
  currency: string
  /** The saved amount: committing it again does nothing. */
  cents: number | null
  /** What the field shows until someone types, when that isn't the saved amount (the slider moved). */
  shown?: number | null
  onCommit: (cents: number) => void
}) {
  const id = useId()
  const [text, setText] = useState(centsToText(shown))
  const [invalid, setInvalid] = useState(false)
  // Follows the amount in place: remounting the field would drop the focus of someone who pressed Enter.
  const [followed, setFollowed] = useState(shown)
  if (followed !== shown) {
    setFollowed(shown)
    setText(centsToText(shown))
    setInvalid(false)
  }
  const commit = () => {
    if (text === '' && cents === null) return
    const next = moneyTextToCents(text)
    setInvalid(next === null)
    if (next !== null && next !== cents) onCommit(next)
  }
  return (
    <div>
      <label htmlFor={id} className="text-sm font-medium">{label}</label>
      <div className="relative mt-1">
        <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(currency)}</span>
        <input id={id} inputMode="decimal" autoComplete="off" value={text} className={`${inputClass} ${symbolPadding(currency)}`}
          aria-invalid={invalid}
          aria-describedby={[invalid && `${id}-error`, hint && `${id}-hint`].filter(Boolean).join(' ') || undefined}
          onChange={(e) => {
            setText(moneyKeystrokes(e.target.value))
            setInvalid(false)
          }}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === 'Enter') commit()
          }} />
      </div>
      {invalid && <p id={`${id}-error`} role="alert" className="mt-1 text-sm text-red-700">Enter a price, for example 9,500 or 9,500.50.</p>}
      {hint && <p id={`${id}-hint`} className="mt-1 text-sm text-slate-500">{hint}</p>}
    </div>
  )
}

/** The valuation model's range for the stored metrics, and a nudge when the price is above it. */
function SuggestedRangeBlock({ product, price }: { product: StudioProduct; price: number }) {
  const range = product.suggestedRange
  const currency = product.listing?.currency ?? 'USD'
  if (!range) return null
  const above = price > range.highCents
  return (
    <div className="mt-4 rounded-xl bg-brand-50 p-4 text-[15px]" data-testid="suggested-range">
      <p className="font-semibold text-brand-800">
        Suggested range: {money(range.lowCents, currency)}–{money(range.highCents, currency)}
      </p>
      <p className="mt-0.5 text-sm text-slate-600">
        From your {range.verified ? 'verified' : 'self-reported'} metrics. Around {money(range.midCents, currency)} is the middle.
      </p>
      {range.factors.length > 0 && (
        <ul className="mt-2 space-y-0.5 text-sm text-slate-700" aria-label="What moved the range">
          {range.factors.map((f) => (
            <li key={f.label}>
              {f.label}: <span className="font-mono">{f.delta > 0 ? '+' : '−'}{Math.abs(f.delta)}×</span>
            </li>
          ))}
        </ul>
      )}
      {above && (
        <p role="note" className="mt-2 rounded-lg bg-amber-50 p-2.5 text-sm text-amber-900">
          Your price is above this range. Listings priced above the range tend to take longer to sell, and buyers may counter lower.
        </p>
      )}
      <p className="mt-2 text-xs text-slate-600">An estimate, not financial advice. <a href="/valuation" className="underline">How it works</a></p>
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
  const currency = listing?.currency ?? 'USD'
  // The slider's position, which starts again from the saved price whenever that changes.
  const [price, setPrice] = useState(saved)
  const [lastSaved, setLastSaved] = useState(saved)
  if (lastSaved !== saved) {
    setLastSaved(saved)
    setPrice(saved)
  }
  const sliderId = useId()
  const durationId = useId()
  const loiId = useId()
  const editable = !listing || listing.status === 'draft' || listing.status === 'withdrawn'
  const channel = product.assetType === 'social_channel'
  // A channel has revenue but no MRR.
  const monthly = channel ? (product.channel?.monthlyRevenueCents ?? 0) : (product.mrrCents ?? 0)
  const annual = monthly > 0 ? monthly * 12 : null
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

      {editable && <CurrencyField value={currency} onChange={(code) => update.mutate({ currency: code })} />}

      {!channel && <SuggestedRangeBlock product={product} price={type === 'fixed_price' ? price : (listing?.reservePriceCents ?? listing?.askingPriceCents ?? price)} />}

      {type === 'fixed_price' ? (
        <>
          <p className="font-display mt-5 text-5xl">{money(price, currency)}</p>
          {annual && <p className="mt-2 font-mono text-sm text-slate-600">≈ {(price / annual).toFixed(1)}× annualized revenue</p>}
          {editable ? (
            <>
              <div className="mt-6">
                <MoneyField label="Asking price" currency={currency} cents={saved} shown={price}
                  onCommit={(c) => update.mutate({ askingPriceCents: c })} />
              </div>
              <label htmlFor={sliderId} className="mt-5 block text-[15px] text-slate-600">Drag to set a price</label>
              <input id={sliderId} type="range" min={min} max={max} step={STEP} value={Math.min(Math.max(price, min), max)}
                onChange={(e) => setPrice(Number(e.target.value))} onPointerUp={savePrice} onKeyUp={savePrice} onBlur={savePrice}
                aria-valuetext={money(price, currency)} className="mt-3 w-full accent-brand-600" />
            </>
          ) : (
            <p className="mt-4 text-sm text-slate-600">{listing?.status === 'sold' ? 'Sold at this price.'
                : listing?.status === 'pending_review' ? 'In review at this price. Withdraw it from review to change it.'
                : 'Listed at this price.'}</p>
          )}
        </>
      ) : editable && listing ? (
        <div className="mt-5 space-y-4">
          <MoneyField label="Starting bid" currency={currency} cents={listing.askingPriceCents} hint="Bidding opens here."
            onCommit={(c) => update.mutate({ askingPriceCents: c })} />
          <MoneyField label="Minimum price" currency={currency} cents={listing.reservePriceCents}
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
          <div className="flex justify-between"><dt className="text-slate-500">Starting bid</dt><dd className="font-mono">{money(listing.askingPriceCents, currency)}</dd></div>
          {listing.reservePriceCents !== null && (
            <div className="flex justify-between"><dt className="text-slate-500">Minimum price</dt><dd className="font-mono">{money(listing.reservePriceCents, currency)}</dd></div>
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
      {listing && product.contentEditable && (
        <div className="mt-5 flex items-start gap-3 text-[15px] leading-relaxed">
          <input
            id={loiId}
            type="checkbox"
            className="mt-1 size-4 accent-brand-600"
            checked={listing.useLoi}
            disabled={update.isPending}
            onChange={(e) => update.mutate({ useLoi: e.target.checked })}
          />
          <label htmlFor={loiId}>
            <span className="font-medium">Use a letter of intent</span>
            <span className="mt-1 block text-slate-600">
              {loiRule(settings.data?.loiThresholds[currency], currency)}
              Turn this on to use one for every offer. It is non-binding except for exclusivity and confidentiality.
            </span>
          </label>
        </div>
      )}
      <p className="mt-5 text-[15px] leading-relaxed text-slate-700">
        {annual
          ? channel
            ? `Based on ${money(monthly, currency)} a month in channel revenue (${money(annual, currency)} a year). `
            : `Based on ${money(monthly, currency)} ${product.revenueVerified ? 'verified ' : ''}MRR (${money(annual, currency)} a year). `
          : channel
            ? 'No revenue yet, so price on the audience and the content. '
            : 'No revenue yet, so price on traction and the code. '}
        {type === 'fixed_price' ? 'You set the price; buyers can still make offers.' : 'Buyers bid against each other; the highest bid wins.'}
      </p>
    </section>
  )
}

/** The listing currency. Settable while the listing is a draft; the platform lists what Escrow.com settles. */
function CurrencyField({ value, onChange }: { value: string; onChange: (code: string) => void }) {
  const id = useId()
  const settings = usePublicSettings()
  const options = settings.data?.supportedCurrencies ?? [value]
  return (
    <label htmlFor={id} className="mt-5 block text-sm text-slate-600">
      Listing currency
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="mt-1 block w-full max-w-xs rounded-md border border-slate-300 px-3 py-2 text-slate-900"
      >
        {options.map((c) => (
          <option key={c} value={c}>{c}</option>
        ))}
      </select>
      <span className="mt-1 block text-xs text-slate-500">Buyers see this currency. Offers and bids are in it, and it locks once the listing is live.</span>
    </label>
  )
}
