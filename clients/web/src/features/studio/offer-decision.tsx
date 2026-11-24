import { useState } from 'react'
import { useNavigate } from 'react-router'
import { handoverContract } from '../deals/contract'
import { SignatureName, signatureReady } from '../deals/signature-field'
import { useCounterOffer } from '../offers/api'
import { CounterDialog } from '../offers/counter-dialog'
import { useOfferDecision } from './api'

/** Accept (with the handover-contract signature) or decline one pending offer. */
export function OfferDecision({
  offerId,
  productId,
  productName,
  supportDays,
  nonCompeteMonths,
  currency,
  amountCents,
}: {
  offerId: string
  productId: string
  productName: string
  supportDays: number
  nonCompeteMonths: number
  currency: string
  amountCents: number
}) {
  const navigate = useNavigate()
  const { accept, decline } = useOfferDecision(productId)
  const counter = useCounterOffer(offerId)
  const [countering, setCountering] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [signedName, setSignedName] = useState('')
  const error = accept.error ?? decline.error
  const busy = accept.isPending || decline.isPending
  const ready = signatureReady(signedName)

  return (
    <div>
      <div className="flex flex-wrap gap-2">
        {confirming ? (
          <button
            type="button"
            disabled={busy || !ready}
            onClick={() => accept.mutate({ offerId, signedName: signedName.trim() }, { onSuccess: (dealId) => navigate(`/deals/${dealId}`) })}
            className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
          >
            {accept.isPending ? 'Opening deal…' : 'Accept and open deal'}
          </button>
        ) : (
          <button type="button" onClick={() => setConfirming(true)} className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft">
            Accept
          </button>
        )}
        {confirming ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => { setConfirming(false); setSignedName('') }}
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
          <p className="text-sm text-slate-600">
            Accepting signs this contract, declines the other open offers, and opens a deal room. The buyer signs the same contract there.
          </p>
          <pre className="max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm leading-relaxed text-slate-700">
            {handoverContract(productName, supportDays, nonCompeteMonths)}
          </pre>
          <SignatureName value={signedName} onChange={setSignedName} />
        </div>
      )}
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error.message}</p>}
      {countering && (
        <CounterDialog
          title={`Counter the offer on ${productName}`}
          currency={currency}
          currentCents={amountCents}
          counter={counter}
          onClose={() => setCountering(false)}
        />
      )}
    </div>
  )
}
