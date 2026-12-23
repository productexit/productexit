import { Link } from 'react-router'
import { IdentityBadge, VerifiedBadge } from '../../components/verified-badge'
import { initials, money, percentFromBps } from '../../lib/format'
import { usePublicSettings } from '../platform/api'
import { RatingSummary } from '../reviews/rating'
import { buyerTypeLabel, tierLabel } from './labels'
import type { BuyerSummary } from './schemas'

function budget(buyer: BuyerSummary): string {
  const { budgetMinCents: min, budgetMaxCents: max, currency } = buyer
  if (min === null && max === null) return ''
  if (min !== null && max !== null) return `${money(min, currency)}–${money(max, currency)}`
  if (min !== null) return `From ${money(min, currency)}`
  return `Up to ${money(max ?? 0, currency)}`
}

/** What a seller sees before replying, approving an NDA, or accepting an offer. */
export function BuyerCard({ buyer }: { buyer: BuyerSummary }) {
  const backgroundChecks = usePublicSettings().data?.backgroundChecks ?? false
  const type = buyerTypeLabel(buyer.buyerType)
  const range = budget(buyer)
  const year = new Date(buyer.memberSince).getUTCFullYear()
  const deals = `${buyer.acquisitions} completed ${buyer.acquisitions === 1 ? 'acquisition' : 'acquisitions'} on Product Exit`
  const response = buyer.responseRateBps === null ? 'No replies yet' : `${percentFromBps(buyer.responseRateBps, 1)} response rate`
  const meta = [type, range, `member since ${year}`, deals, response].filter(Boolean).join(' · ')

  return (
    <article className="rounded-xl border border-slate-200 bg-slate-50 p-4" aria-label={`Buyer ${buyer.displayName}`}>
      <div className="flex gap-3">
        {buyer.avatarUrl ? (
          <img src={buyer.avatarUrl} alt="" className="size-12 shrink-0 rounded-full object-cover" />
        ) : (
          <span className="flex size-12 shrink-0 items-center justify-center rounded-full bg-orange-50 font-semibold text-orange-700" aria-hidden="true">
            {initials(buyer.displayName)}
          </span>
        )}
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <Link to={`/u/${buyer.id}`} className="inline-flex items-center gap-1.5 text-lg font-semibold hover:text-brand-700">
              {buyer.displayName}
              {buyer.identityVerified && <IdentityBadge className="size-4" />}
              {buyer.backgroundClear && <VerifiedBadge className="size-4" />}
            </Link>
            {buyer.proBuyer && <span className="rounded-full bg-brand-50 px-2.5 py-0.5 text-xs font-semibold text-brand-700">Pro buyer</span>}
          </div>
          <p className="mt-0.5 text-sm text-slate-500">{meta}</p>
          <p className="mt-1 text-sm"><RatingSummary average={buyer.ratingAverage} count={buyer.ratingCount} /></p>
          <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
            <span className={buyer.identityVerified ? 'text-emerald-700' : 'text-slate-500'}>
              {buyer.identityVerified ? '✓ Identity verified' : 'Identity not verified'}
            </span>
            {(buyer.backgroundClear || backgroundChecks) && (
              <span className={buyer.backgroundClear ? 'text-emerald-700' : 'text-slate-500'}>
                {buyer.backgroundClear ? '✓ Background check clear' : 'No background check'}
              </span>
            )}
            <span className={buyer.proofOfFunds ? 'text-emerald-700' : 'text-slate-500'}>
              {buyer.proofOfFunds ? `✓ Proof of funds ${tierLabel(buyer.proofTier)}` : 'No proof of funds'}
            </span>
          </p>
        </div>
      </div>
    </article>
  )
}
