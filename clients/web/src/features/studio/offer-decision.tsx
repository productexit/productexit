import { useState } from 'react'
import { useNavigate } from 'react-router'
import { money } from '../../lib/format'
import { handoverContract } from '../deals/contract'
import { SignatureName, signatureReady } from '../deals/signature-field'
import { useCounterOffer } from '../offers/api'
import { CounterDialog } from '../offers/counter-dialog'
import { usePublicSettings } from '../platform/api'
import { useOfferDecision } from './api'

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
}: {
  offerId: string
  productId: string
  productName: string
  supportDays: number
  nonCompeteMonths: number
  currency: string
  amountCents: number
  useLoi?: boolean
}) {
  const navigate = useNavigate()
  const { accept, decline } = useOfferDecision(productId)
  const counter = useCounterOffer(offerId)
  const settings = usePublicSettings()
  const [countering, setCountering] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [signedName, setSignedName] = useState('')
  const error = accept.error ?? decline.error
  const busy = accept.isPending || decline.isPending
  const threshold = settings.data?.loiThresholdCents
  const loi = useLoi || (threshold !== undefined && amountCents >= threshold)
  const ready = loi || signatureReady(signedName)

  return (
    <div>
      <div className="flex flex-wrap gap-2">
        {confirming ? (
          <button
            type="button"
            disabled={busy || !ready}
            onClick={() => accept.mutate({ offerId, signedName: loi ? '' : signedName.trim() }, { onSuccess: (dealId) => navigate(`/deals/${dealId}`) })}
            className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
          >
            {accept.isPending ? 'Opening deal…' : loi ? 'Open letter of intent' : 'Accept and open deal'}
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
          {loi ? (
            <p className="text-sm text-slate-600">
              {useLoi
                ? 'This listing uses a letter of intent. Accepting opens one for both of you to sign. It is non-binding except for exclusivity and confidentiality. Other offers stay open until you both sign.'
                : `Offers of ${threshold === undefined ? 'the platform threshold' : money(threshold, currency)} or more open a letter of intent. It is non-binding except for exclusivity and confidentiality. Other offers stay open until you both sign.`}
            </p>
          ) : (
            <>
              <p className="text-sm text-slate-600">
                Accepting signs this contract, declines the other open offers, and opens a deal room. The buyer signs the same contract there.
              </p>
              <pre className="max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm leading-relaxed text-slate-700">
                {handoverContract(productName, supportDays, nonCompeteMonths)}
              </pre>
              <SignatureName value={signedName} onChange={setSignedName} />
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
          onClose={() => setCountering(false)}
        />
      )}
    </div>
  )
}
