import { FormError } from '../../components/form'
import { useInviteBuyers, useListingMatches } from './api'
import { declineReasonLabel } from './schemas'

const buyers = (n: number) => `${n} ${n === 1 ? 'buyer' : 'buyers'}`

/** Studio: how many buyers fit the live listing, and inviting them. Sellers never see who they are. */
export function MatchesCard({ productId }: { productId: string }) {
  const matches = useListingMatches(productId)
  const invite = useInviteBuyers(productId)
  const m = matches.data
  const next = m ? Math.min(m.invitable, m.remaining) : 0

  return (
    <section aria-labelledby="matches-heading" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="matches-heading" className="text-2xl font-bold tracking-tight">Matched buyers</h2>
      {matches.isPending && <p className="mt-3 text-slate-500 animate-loading">Looking for buyers…</p>}
      {matches.isLoadingError && <p role="alert" className="mt-3 text-sm text-red-700">{matches.error.message}</p>}
      {m && (
        <>
          <p className="mt-3 text-lg font-semibold">
            {buyers(m.matched)} {m.matched === 1 ? 'matches' : 'match'} your listing
          </p>
          <p className="mt-1 text-[15px] text-slate-600">
            Based on what buyers say they’re looking for. An invitation shows them your listing only; you don’t see who
            they are, and they don’t get your contact details.
          </p>
          {next > 0 ? (
            <button
              type="button"
              disabled={invite.isPending}
              onClick={() => invite.mutate(next)}
              className="mt-4 rounded-lg bg-brand-600 px-4 py-2 font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
            >
              {invite.isPending ? 'Inviting…' : `Invite ${buyers(next)}`}
            </button>
          ) : (
            <p className="mt-4 text-[15px] text-slate-600">
              {m.remaining === 0 ? 'You’ve used every invitation for this listing.' : 'No one new can be invited right now.'}
            </p>
          )}
          {m.earlyAccess && (
            <p className="mt-2 text-sm text-slate-500">During early access only Pro buyers can be invited.</p>
          )}
          <div className="mt-3"><FormError error={invite.error} /></div>
          {m.invited > 0 && (
            <p role="status" className="mt-3 text-sm text-slate-600">
              {m.invited} invited, {m.remaining} left. {m.declined > 0 ? `${m.declined} not interested:` : ''}
            </p>
          )}
          {m.declineReasons.length > 0 && (
            <ul className="mt-2 space-y-1 text-sm text-slate-700">
              {m.declineReasons.map((r) => (
                <li key={r.reason} className="flex justify-between gap-3">
                  <span>{declineReasonLabel(r.reason)}</span>
                  <span className="font-mono">{r.count}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}
