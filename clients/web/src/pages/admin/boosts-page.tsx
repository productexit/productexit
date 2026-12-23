import { Link, useSearchParams } from 'react-router'
import { useStaffQueues } from '../../features/admin/listings-api'
import { useAdminBoosts } from '../../features/boosts/api'
import { boostStatusLabel, boostTabLabel } from '../../features/boosts/labels'
import { boostTabSchema, boostTabs, type AdminBoost, type BoostTab } from '../../features/boosts/schemas'
import { longDate, money } from '../../lib/format'

function tabCount(tab: BoostTab, queues: { boostsToReview: number; boostsNeedRefund: number } | undefined): number {
  if (!queues) return 0
  switch (tab) {
    case 'to_review':
      return queues.boostsToReview
    case 'needs_refund':
      return queues.boostsNeedRefund
    case 'to_launch':
    case 'running':
    case 'done':
      return 0
    default: {
      const exhaustive: never = tab
      return exhaustive
    }
  }
}

function Row({ b }: { b: AdminBoost }) {
  const currency = b.currency.toUpperCase()
  return (
    <tr>
      <td className="px-4 py-3">
        <Link to={`/admin/boosts/${b.id}`} className="font-semibold text-brand-700">{b.listingName || 'Deleted listing'}</Link>
        <span className="block text-sm text-slate-500">{b.packageName}</span>
      </td>
      <td className="px-4 py-3">{b.sellerName}</td>
      <td className="px-4 py-3">
        <span className="font-semibold">{boostStatusLabel(b.status)}</span>
        {b.pauseReason && <span className="block text-sm text-slate-500">{b.pauseReason.replaceAll('_', ' ')}</span>}
        {b.status === 'pending_approval' && (
          <span className="block text-sm text-slate-500">
            {b.sellerApprovedAt ? 'Seller approved' : 'Seller not approved yet'} · {b.staffApprovedAt ? 'staff approved' : 'staff to approve'}
          </span>
        )}
      </td>
      <td className="px-4 py-3 font-mono text-sm">
        {money(b.priceCents, currency)}
        {b.refundFlaggedAt && b.refundCents > b.refundIssuedCents && (
          <span className="block text-red-700">Refund {money(b.refundCents - b.refundIssuedCents, currency)}</span>
        )}
      </td>
      <td className="px-4 py-3 text-sm">
        {b.startsAt ? `${longDate(b.startsAt)}${b.endsAt ? ` to ${longDate(b.endsAt)}` : ''}` : `Bought ${longDate(b.createdAt)}`}
      </td>
    </tr>
  )
}

/** Staff: paid boosts to review, launch in Ads Manager, follow and refund. Admins act; support reads. */
export function AdminBoostsPage() {
  const [params, setParams] = useSearchParams()
  const parsed = boostTabSchema.safeParse(params.get('tab'))
  const tab: BoostTab = parsed.success ? parsed.data : 'to_review'
  const boosts = useAdminBoosts(tab)
  const queues = useStaffQueues()

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Boosts</h2>
      <p className="mt-1 text-slate-600">
        Paid ads Product Exit runs for listings from its own Facebook and Instagram accounts. Review each ad before it runs, then build
        the campaign in Ads Manager from the boost's page. The steps are in <code>docs/runbooks/boosts.md</code>.
      </p>
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Boost queue">
        {boostTabs.map((t) => {
          const n = tabCount(t, queues.data)
          return (
            <button
              key={t}
              type="button"
              aria-pressed={tab === t}
              onClick={() => setParams(t === 'to_review' ? {} : { tab: t }, { replace: true })}
              className={`rounded-full border px-3 py-1 text-sm font-semibold ${tab === t ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
            >
              {n > 0 ? `${boostTabLabel(t)} (${n})` : boostTabLabel(t)}
            </button>
          )
        })}
      </div>
      <div className="mt-6" aria-live="polite">
        {boosts.isPending ? (
          <p className="text-slate-500">Loading boosts…</p>
        ) : boosts.isLoadingError ? (
          <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{boosts.error.message}</p>
        ) : boosts.data.length === 0 ? (
          <p className="rounded-2xl border border-slate-200 bg-white p-6 text-slate-600">No boosts here.</p>
        ) : (
          <div className="relative overflow-x-auto rounded-xl border border-slate-200 bg-white">
            <table className="w-full text-left text-[15px]">
              <thead className="bg-slate-50 text-sm text-slate-600">
                <tr>
                  <th scope="col" className="px-4 py-3">Listing</th>
                  <th scope="col" className="px-4 py-3">Seller</th>
                  <th scope="col" className="px-4 py-3">Status</th>
                  <th scope="col" className="px-4 py-3">Price</th>
                  <th scope="col" className="px-4 py-3">When</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {boosts.data.map((b) => <Row key={b.id} b={b} />)}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  )
}
