import { activityTime, money } from '../../lib/format'
import type { Offer } from '../studio/schemas'

type Perspective = 'buyer' | 'seller'

function who(proposedBy: Perspective, me: Perspective): string {
  return proposedBy === me ? 'You' : proposedBy === 'seller' ? 'The seller' : 'The buyer'
}

function terms(step: Offer['history'][number]): string {
  return [
    step.inspectionDays !== null && `${step.inspectionDays}-day inspection`,
    step.supportDays !== null && `${step.supportDays} days of support`,
  ].filter(Boolean).join(' · ')
}

/** Every proposal in a negotiation, oldest first: who offered what, with what terms and note. */
export function OfferHistory({ offer, me, currency }: { offer: Pick<Offer, 'history' | 'status' | 'expiresAt' | 'awaiting'>; me: Perspective; currency: string }) {
  if (offer.history.length < 2 && offer.status !== 'pending') return null
  return (
    <div className="mt-3">
      {offer.history.length > 1 && (
        <ol aria-label="Negotiation history" className="space-y-1.5 border-l-2 border-slate-200 pl-4 text-sm text-slate-600">
          {offer.history.map((s) => (
            <li key={s.id}>
              <span className="font-semibold text-ink">{who(s.proposedBy, me)}</span> offered{' '}
              <span className="font-mono">{money(s.amountCents, currency)}</span>
              {terms(s) && <> · {terms(s)}</>}
              <span className="text-slate-400"> · {activityTime(s.createdAt)}</span>
              {s.message && <span className="block text-slate-500">“{s.message}”</span>}
              {s.termsNote && <span className="block text-slate-500">{s.termsNote}</span>}
            </li>
          ))}
        </ol>
      )}
      {offer.status === 'pending' && offer.expiresAt && (
        <p className="mt-2 text-sm text-slate-500">
          {offer.awaiting === me ? 'Your answer is due' : `Waiting for ${offer.awaiting === 'seller' ? 'the seller' : 'the buyer'}`} by {activityTime(offer.expiresAt)}.
        </p>
      )}
    </div>
  )
}
