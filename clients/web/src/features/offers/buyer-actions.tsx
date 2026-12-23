import { useState } from 'react'
import { useNavigate } from 'react-router'
import { activityTime, money } from '../../lib/format'
import { useBuyerResponse, useCounterOffer } from './api'
import type { AssetType } from '../marketplace/schemas'
import { CounterDialog } from './counter-dialog'
import { FeeSummary } from '../deals/fee-summary'
import { usePublicSettings } from '../platform/api'

type Pending = {
  id: string
  amountCents: number
  awaiting: 'buyer' | 'seller' | ''
  message: string
  expiresAt: string | null
  inspectionDays: number | null
  supportDays: number | null
  termsNote?: string
}

/**
 * What a buyer can do with their pending offer. When the seller has countered,
 * it is the buyer's move: accept (a deal room opens), decline, or counter back.
 * Otherwise they can only withdraw.
 */
export function BuyerOfferActions({ offer, currency, listingName, assetType }: {
  offer: Pending
  currency: string
  listingName: string
  /** Left out where the offer doesn't say what is being sold; the server still checks the terms. */
  assetType?: AssetType
}) {
  const navigate = useNavigate()
  const { accept, decline, withdraw } = useBuyerResponse(offer.id)
  const counter = useCounterOffer(offer.id)
  const settings = usePublicSettings()
  const [countering, setCountering] = useState(false)
  const busy = accept.isPending || decline.isPending || withdraw.isPending
  const error = accept.error ?? decline.error ?? withdraw.error
  const yourMove = offer.awaiting === 'buyer'

  return (
    <div>
      {yourMove && (
        <div className="rounded-xl bg-brand-50 p-4 text-[15px] text-brand-900">
          <p className="font-semibold">The seller countered with {money(offer.amountCents, currency)}</p>
          {(offer.inspectionDays !== null || offer.supportDays !== null) && (
            <p className="mt-0.5">
              {[offer.inspectionDays !== null && `${offer.inspectionDays}-day inspection`, offer.supportDays !== null && `${offer.supportDays} days of support`].filter(Boolean).join(' · ')}
            </p>
          )}
          {offer.message && <p className="mt-1">“{offer.message}”</p>}
          {offer.termsNote && <p className="mt-1">{offer.termsNote}</p>}
          {offer.expiresAt && <p className="mt-1 text-sm text-brand-800">Answer by {activityTime(offer.expiresAt)}.</p>}
          <div className="mt-2"><FeeSummary priceCents={offer.amountCents} currency={currency} feeBps={settings.data?.successFeeBps} escrowFeePayer={settings.data?.escrowFeePayer} /></div>
          <div className="mt-3 flex flex-wrap gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => accept.mutate(undefined, { onSuccess: (dealId) => void navigate(`/deals/${dealId}`) })}
              className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
            >
              {accept.isPending ? 'Opening deal…' : `Accept ${money(offer.amountCents, currency)}`}
            </button>
            <button type="button" disabled={busy} onClick={() => setCountering(true)} className="rounded-lg border border-brand-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-brand-50 disabled:opacity-60">
              Counter back
            </button>
            <button type="button" disabled={busy} onClick={() => decline.mutate()} className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60">
              {decline.isPending ? 'Declining…' : 'Decline'}
            </button>
          </div>
        </div>
      )}
      <button
        type="button"
        disabled={busy}
        onClick={() => withdraw.mutate()}
        className="mt-2 text-sm font-semibold text-slate-600 underline hover:text-ink disabled:opacity-60"
      >
        {withdraw.isPending ? 'Withdrawing…' : 'Withdraw offer'}
      </button>
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error.message}</p>}
      {countering && (
        <CounterDialog
          title={`Counter ${listingName}`}
          currency={currency}
          currentCents={offer.amountCents}
          counter={counter}
          assetType={assetType}
          onClose={() => setCountering(false)}
        />
      )}
    </div>
  )
}
