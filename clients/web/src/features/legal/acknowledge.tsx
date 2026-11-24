import { Link } from 'react-router'

/**
 * The checkbox a buyer ticks before an offer or a bid: the figures are the
 * seller's, and the Terms apply. It is a native required checkbox, so the form
 * can't be submitted without it.
 */
export function BuyerAcknowledgement({ id }: { id: string }) {
  return (
    <label htmlFor={id} className="flex items-start gap-2 text-sm text-slate-700">
      <input id={id} name="acknowledged" type="checkbox" required className="mt-0.5" />
      <span>
        I understand the figures are provided by the seller and I'll do my own due diligence. I agree to the{' '}
        <Link to="/legal/terms" target="_blank" className="font-semibold text-brand-700 underline underline-offset-2">Terms</Link>.
      </span>
    </label>
  )
}

/** The note under a listing's numbers. */
export function ListingDisclaimer() {
  return (
    <p className="text-sm text-slate-500">
      Figures are provided by the seller. Badges mark what Product Exit has verified. Do your own due diligence.
    </p>
  )
}
