import { useId, useState } from 'react'
import { Link } from 'react-router'
import { FormError } from '../components/form'
import { useDeclineInvitation, useInvitations } from '../features/matching/api'
import { declineReasonLabel, declineReasons, declineReasonSchema, type Invitation } from '../features/matching/schemas'
import { ListingCard } from '../features/marketplace/listing-card'

function InvitationItem({ invitation }: { invitation: Invitation }) {
  const decline = useDeclineInvitation()
  const [reason, setReason] = useState('')
  const selectId = useId()
  const parsed = declineReasonSchema.safeParse(reason)

  return (
    <li className="flex flex-col gap-3">
      <div className={`relative flex flex-1 ${invitation.declineReason ? 'opacity-60' : ''}`}>
        <ListingCard listing={invitation.listing} />
      </div>
      {invitation.declineReason ? (
        <p className="text-sm text-slate-600">Not interested: {declineReasonLabel(invitation.declineReason).toLowerCase()}.</p>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <label htmlFor={selectId} className="sr-only">Why aren’t you interested in {invitation.listing.name}?</label>
          <select
            id={selectId}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className="min-w-0 flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm"
          >
            <option value="">Not interested because…</option>
            {declineReasons.map((r) => (
              <option key={r} value={r}>{declineReasonLabel(r)}</option>
            ))}
          </select>
          <button
            type="button"
            disabled={!parsed.success || decline.isPending}
            onClick={() => parsed.success && decline.mutate({ id: invitation.id, reason: parsed.data })}
            className="rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-50"
          >
            Send
          </button>
        </div>
      )}
      <FormError error={decline.error} />
    </li>
  )
}

/** Listings sellers have invited the signed-in buyer to look at. */
export function InvitationsPage() {
  const list = useInvitations()
  return (
    <div className="mx-auto max-w-7xl px-6 py-12 lg:px-10">
      <h1 className="font-display text-4xl">Invitations</h1>
      <p className="mt-2 text-slate-600">
        Sellers whose listings fit what you buy. Tell us when one isn’t for you; sellers see only the totals.{' '}
        <Link to="/account/buyer-profile" className="font-semibold text-brand-700">Change what you buy or turn invitations off</Link>.
      </p>
      <div className="mt-8" aria-live="polite">
        {list.isPending ? (
          <p className="text-slate-500 animate-loading">Loading…</p>
        ) : list.isLoadingError ? (
          <p role="alert" className="text-red-700">{list.error.message}</p>
        ) : list.data.length === 0 ? (
          <p className="rounded-xl border border-dashed border-slate-300 p-12 text-center text-slate-600">
            No invitations yet. A complete <Link to="/account/buyer-profile" className="font-semibold text-brand-700">buyer profile</Link> helps sellers find you.
          </p>
        ) : (
          <ul className="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
            {list.data.map((invitation) => <InvitationItem key={invitation.id} invitation={invitation} />)}
          </ul>
        )}
      </div>
    </div>
  )
}
