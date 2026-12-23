import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { handoverContract } from '../deals/contract'
import { SignatureFields } from '../deals/signature-field'
import { useSigning } from '../deals/signing'
import { useCounterOffer } from '../offers/api'
import type { AssetType } from '../marketplace/schemas'
import { CounterDialog } from '../offers/counter-dialog'
import { FeeSummary } from '../deals/fee-summary'
import { usePublicSettings } from '../platform/api'
import { useOfferDecision } from './api'
import { loiRule } from './loi-rule'

/** Accept or decline one pending offer. A letter of intent skips the handover-contract signature. */
export function OfferDecision({
  offerId,
  productId,
  productName,
  supportDays,
  nonCompeteMonths,
  currency,
  amountCents,
  useLoi = false,
  feeBps,
  assetType,
}: {
  assetType?: AssetType
  offerId: string
  productId: string
  productName: string
  supportDays: number
  nonCompeteMonths: number
  currency: string
  amountCents: number
  useLoi?: boolean
  /** The success fee the deal will record, from the server (listing plan or platform rate). */
  feeBps?: number
}) {
  const navigate = useNavigate()
  const { accept, decline } = useOfferDecision(productId)
  const counter = useCounterOffer(offerId)
  const settings = usePublicSettings()
  const [countering, setCountering] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const signing = useSigning()
  const error = accept.error ?? decline.error
  const busy = accept.isPending || decline.isPending
  const threshold = settings.data?.loiThresholds[currency]
  const loi = useLoi || (threshold !== undefined && amountCents >= threshold)
  const ready = loi || signing.ready
  // Accept and "Accept and open deal" are the same button, which is disabled
  // until the contract is signed; Cancel swaps itself for Counter and Decline.
  // Either change would drop keyboard focus to the page, so move it ourselves:
  // into the contract on open, back to Accept on cancel.
  const acceptRef = useRef<HTMLButtonElement>(null)
  const contractRef = useRef<HTMLPreElement>(null)
  const letterRef = useRef<HTMLParagraphElement>(null)
  const wasConfirming = useRef(false)
  useEffect(() => {
    if (confirming) (contractRef.current ?? letterRef.current)?.focus()
    else if (wasConfirming.current) acceptRef.current?.focus()
    wasConfirming.current = confirming
  }, [confirming])

  return (
    <div>
      <div className="flex flex-wrap gap-2">
        {confirming ? (
          <button
            ref={acceptRef}
            type="button"
            disabled={busy || !ready}
            onClick={() => accept.mutate({ offerId, signing: loi ? {} : signing.body }, { onSuccess: (dealId) => navigate(`/deals/${dealId}`) })}
            className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
          >
            {accept.isPending ? 'Opening deal…' : loi ? 'Open letter of intent' : 'Accept and open deal'}
          </button>
        ) : (
          <button ref={acceptRef} type="button" onClick={() => setConfirming(true)} className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft">
            Accept
          </button>
        )}
        {confirming ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => { setConfirming(false); signing.reset() }}
            className="rounded-lg px-3 py-2 text-sm font-semibold text-slate-600 hover:text-ink disabled:opacity-60"
          >
            Cancel
          </button>
        ) : (
          <>
            <button
              type="button"
              disabled={busy}
              onClick={() => setCountering(true)}
              className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
            >
              Counter
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => decline.mutate(offerId)}
              className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
            >
              {decline.isPending ? 'Declining…' : 'Decline'}
            </button>
          </>
        )}
      </div>
      {confirming && (
        <div className="mt-3 max-w-xl animate-fade space-y-3">
          <FeeSummary priceCents={amountCents} currency={currency} feeBps={feeBps ?? settings.data?.successFeeBps} escrowFeePayer={settings.data?.escrowFeePayer} />
          {loi ? (
            <p ref={letterRef} tabIndex={-1} className="text-sm focus:outline-none text-slate-600">
              {useLoi
                ? 'This listing uses a letter of intent. Accepting opens one for both of you to sign. It is non-binding except for exclusivity and confidentiality. Other offers stay open until you both sign.'
                : `${loiRule(threshold, currency)} It is non-binding except for exclusivity and confidentiality. Other offers stay open until you both sign.`}
            </p>
          ) : (
            <>
              <p className="text-sm text-slate-600">
                Accepting signs this contract, declines the other open offers, and opens a deal room. The buyer signs the same contract there.
              </p>
              {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so keyboard users must be able to focus it */}
              <pre ref={contractRef} tabIndex={0} role="region" aria-label="Handover contract" className="focus-visible:ring-2 focus-visible:ring-brand-600 focus-visible:outline-none max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm leading-relaxed text-slate-700">
                {handoverContract(productName, supportDays, nonCompeteMonths)}
              </pre>
              <SignatureFields signing={signing} />
            </>
          )}
        </div>
      )}
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error.message}</p>}
      {countering && (
        <CounterDialog
          title={`Counter the offer on ${productName}`}
          currency={currency}
          currentCents={amountCents}
          counter={counter}
          assetType={assetType}
          onClose={() => setCountering(false)}
        />
      )}
    </div>
  )
}
