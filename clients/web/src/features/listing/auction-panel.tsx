import { FirstOfferNudge, RequirementFailure } from '../buyers/requirements'
import { BuyerAcknowledgement } from '../legal/acknowledge'
import { useId, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { currencySymbol, amountHint, money, moneyKeystrokes, moneyTextToCents, shortDate, symbolPadding, timeAgo, timeLeft } from '../../lib/format'
import { useNow } from '../../lib/use-now'
import { useAuth } from '../auth/auth-context'
import { useDisplayCurrency } from '../currency/use-display-currency'
import { usePlaceBid } from './api'
import { annualRevenueCents } from './annual-revenue'
import type { AuctionDetail, ListingDetail } from './schemas'
import { returnTo } from '../auth/return-to'

type Props = { listing: ListingDetail; auction: AuctionDetail }

/** Current bid, countdown, reserve status and the bid form. */
export function AuctionPanel({ listing, auction: a }: Props) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const now = useNow(1000)
  const displayCurrency = useDisplayCurrency()
  const bid = usePlaceBid(listing.id, listing.currency, displayCurrency ?? '')
  const inputId = useId()
  // Reset the input to the new minimum whenever someone outbids it.
  const [draft, setDraft] = useState<{ min: number; text: string }>({ min: a.minNextBidCents, text: '' })
  const text = draft.min === a.minNextBidCents ? draft.text : ''
  const c = listing.currency
  const current = a.currentBidCents ?? a.startingBidCents
  const left = a.endsAt ? timeLeft(a.endsAt, now) : null
  const open = a.open && left !== 'Ended'
  const annual = annualRevenueCents(listing)

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (auth.status !== 'authenticated') {
      navigate('/login', { state: { from: returnTo(location) } })
      return
    }
    const cents = text === '' ? a.minNextBidCents : moneyTextToCents(text)
    if (cents === null) return
    bid.mutate(cents, { onSuccess: () => setDraft({ min: -1, text: '' }) })
  }

  return (
    <div>
      <p className="text-sm text-slate-500">{a.currentBidCents === null ? 'Starting bid' : 'Current bid'}</p>
      <p className="font-display mt-1 text-5xl">{money(current, c)}</p>
      <p className="mt-2 text-[15px] text-slate-600">
        {a.bidCount} {a.bidCount === 1 ? 'bid' : 'bids'} ·{' '}
        {a.reserveMet ? (
          <span className="font-semibold text-brand-700">Reserve met</span>
        ) : (
          <span>Reserve not met</span>
        )}
      </p>
      {annual !== null && <p className="mt-1 font-mono text-sm text-slate-600">≈ {(current / annual).toFixed(1)}× annualized revenue</p>}

      <div className="mt-5 rounded-xl bg-slate-50 p-4">
        {open && a.endsAt ? (
          <>
            <p className="text-sm text-slate-500">Time left</p>
            <p className="font-mono text-2xl font-semibold" aria-live="off">{left}</p>
            <p className="text-sm text-slate-500">Ends {shortDate(a.endsAt)} at {new Date(a.endsAt).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}</p>
          </>
        ) : (
          <p className="font-semibold">
            {listing.status === 'under_offer' ? 'Auction won. A deal is in progress.' : 'This auction has ended.'}
          </p>
        )}
      </div>

      {a.viewerStatus === 'leading' && (
        <p role="status" className="mt-4 rounded-xl bg-brand-50 p-3 text-[15px] font-semibold text-brand-800">
          {open ? "You're the highest bidder." : 'Your bid was the highest.'}
        </p>
      )}
      {a.viewerStatus === 'outbid' && open && (
        <p role="status" className="mt-4 rounded-xl bg-orange-50 p-3 text-[15px] font-semibold text-orange-800">You've been outbid.</p>
      )}

      {listing.viewer?.dealId ? (
        <Link to={`/deals/${listing.viewer.dealId}`} className="press mt-5 block rounded-xl bg-brand-600 py-3.5 text-center font-semibold text-white hover:bg-brand-700">
          Open your deal room
        </Link>
      ) : listing.viewer?.isSeller ? (
        <p className="mt-5 rounded-xl bg-slate-50 p-4 text-[15px] text-slate-700">
          This is your auction. Manage it in your <Link to="/studio" className="font-semibold text-brand-600">Studio</Link>.
        </p>
      ) : open ? (
        <form onSubmit={submit} className="mt-5 space-y-3">
          <label htmlFor={inputId} className="text-sm font-medium">Your bid</label>
          <div className="relative">
            <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-slate-400">{currencySymbol(c)}</span>
            <input
              id={inputId}
              inputMode="decimal"
              autoComplete="off"
              placeholder={Math.round(a.minNextBidCents / 100).toLocaleString('en-US')}
              value={text}
              onChange={(e) => setDraft({ min: a.minNextBidCents, text: moneyKeystrokes(e.target.value) })}
              className={`w-full rounded-lg border border-slate-300 py-2.5 pr-3 ${symbolPadding(c)} font-mono focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none`}
              aria-describedby={`${inputId}-hint`}
            />
          </div>
          <p id={`${inputId}-hint`} className="text-sm text-slate-500">Minimum bid {money(a.minNextBidCents, c)}</p>
          {text !== '' && moneyTextToCents(text) === null && <p role="alert" className="text-sm text-red-700">{amountHint}</p>}
          {auth.status === 'authenticated' && <BuyerAcknowledgement id={`${inputId}-ack`} />}
          {auth.status === 'authenticated' && <FirstOfferNudge />}
          <RequirementFailure error={bid.error} />
          <button type="submit" disabled={bid.isPending} className="w-full rounded-xl bg-brand-600 py-3.5 font-semibold text-white hover:bg-brand-700 disabled:opacity-60">
            {bid.isPending ? 'Placing bid…' : 'Place bid'}
          </button>
          <p className="text-xs text-slate-500">
            Bids are binding. A bid in the last 10 minutes extends the auction so everyone can respond.
          </p>
        </form>
      ) : null}
    </div>
  )
}

/** Public bid history; bidders are shown by alias. */
export function BidHistory({ auction: a, currency }: { auction: AuctionDetail; currency: string }) {
  if (a.bids.length === 0) {
    return <p className="mt-3 text-[15px] text-slate-600">No bids yet. The starting bid is {money(a.startingBidCents, currency)}.</p>
  }
  return (
    <table className="mt-4 w-full text-left text-[15px]">
      <thead className="text-sm text-slate-500">
        <tr className="border-b border-slate-200">
          <th scope="col" className="py-2 font-normal">Bidder</th>
          <th scope="col" className="py-2 font-normal">When</th>
          <th scope="col" className="py-2 text-right font-normal">Bid</th>
        </tr>
      </thead>
      <tbody>
        {a.bids.map((b) => (
          <tr key={`${b.alias}-${b.amountCents}`} className="border-b border-slate-100">
            <td className="py-2.5">{b.isViewer ? <span className="font-semibold">You</span> : b.alias}</td>
            <td className="py-2.5 text-slate-500">{timeAgo(b.createdAt)}</td>
            <td className="py-2.5 text-right font-mono">{money(b.amountCents, currency)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
