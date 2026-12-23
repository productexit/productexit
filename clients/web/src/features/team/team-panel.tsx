import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { FormError } from '../../components/form'
import { longDate } from '../../lib/format'
import { formatMoney } from '../../lib/money'
import { intervalLabel, useBillingCatalog, useCheckout, type BillingProduct } from '../billing/api'
import {
  seatAddOnsOnSale,
  seatsOf,
  useInviteToTeam,
  useLeaveTeam,
  useMyTeam,
  useRemoveTeamMember,
  useRevokeTeamInvite,
  type TeamState,
} from './api'

/** Account → Team: share a Pro buyer membership with colleagues. */
export function TeamPanel() {
  const team = useMyTeam()
  if (team.isPending) return <p className="text-slate-500 animate-loading">Loading…</p>
  if (team.isLoadingError) return <FormError error={team.error} />
  const state = team.data
  switch (state.role) {
    case 'member':
      return <MemberView state={state} />
    case 'owner':
    case 'none':
      return <OwnerView state={state} />
    default: {
      const exhaustive: never = state.role
      return exhaustive
    }
  }
}

function MemberView({ state }: { state: TeamState }) {
  const leave = useLeaveTeam()
  return (
    <section aria-labelledby="team-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="team-heading" className="text-xl font-bold">Your team</h2>
      <p className="mt-2 text-slate-700">
        You're on <strong>{state.ownerName}</strong>'s team{state.joinedAt ? ` since ${longDate(state.joinedAt)}` : ''}.
      </p>
      {state.active ? (
        <p className="mt-2 text-sm text-green-800">Your seat includes the Pro buyer membership's benefits.</p>
      ) : (
        <p role="status" className="mt-2 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
          Your seat isn't covered right now, so free limits apply. Ask {state.ownerName} to check their membership.
        </p>
      )}
      <p className="mt-3 text-sm text-slate-600">
        Your offers, NDAs, watchlist and saved searches are yours alone; the team shares only the membership's benefits.
      </p>
      <FormError error={leave.error} />
      <button
        type="button"
        onClick={() => {
          if (window.confirm('Leave this team? You lose the shared Pro benefits at once.')) leave.mutate()
        }}
        disabled={leave.isPending}
        className="mt-4 rounded-md border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
      >
        {leave.isPending ? 'Leaving…' : 'Leave team'}
      </button>
    </section>
  )
}

function OwnerView({ state }: { state: TeamState }) {
  const invite = useInviteToTeam()
  const revoke = useRevokeTeamInvite()
  const remove = useRemoveTeamMember()
  const catalog = useBillingCatalog()
  const [email, setEmail] = useState('')
  const free = Math.max(state.seats - state.used, 0)
  // Only seats that can be bought now are offered (F-29).
  const addOns = seatAddOnsOnSale(catalog.data ?? [])

  if (!state.proActive) {
    return (
      <section aria-labelledby="team-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
        <h2 id="team-heading" className="text-xl font-bold">Team seats</h2>
        <p className="mt-2 text-slate-700">
          Team seats come with the Pro buyer membership. Members share its benefits, such as early access, while keeping
          their own offers and searches private.
        </p>
        {state.members.length > 0 && (
          <p role="status" className="mt-2 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
            Your membership isn't active, so your team members have lost their shared benefits.
          </p>
        )}
        <Link to="/pricing" className="mt-4 inline-block font-semibold text-brand-700">See the Pro membership</Link>
        <FormError error={remove.error} />
        {state.members.length > 0 && <MemberList state={state} onRemove={(id) => remove.mutate(id)} busy={remove.isPending} />}
      </section>
    )
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    invite.mutate(email.trim(), { onSuccess: () => setEmail('') })
  }

  return (
    <div className="space-y-6">
      <section aria-labelledby="team-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
        <h2 id="team-heading" className="text-xl font-bold">Team seats</h2>
        <p className="mt-2 text-slate-700">
          {state.used} of {state.seats} {state.seats === 1 ? 'seat' : 'seats'} used, including yours.
        </p>
        <p className="mt-1 text-sm text-slate-600">
          Members share your Pro benefits. They never see your billing, and their offers, NDAs, watchlists and saved
          searches stay private to them.
        </p>
        <form onSubmit={submit} className="mt-4 flex flex-wrap items-end gap-2">
          <label className="flex-1 text-sm font-medium">
            Invite by email
            <input
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              disabled={free === 0}
              className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"
            />
          </label>
          <button
            type="submit"
            disabled={invite.isPending || free === 0}
            className="rounded-md bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-60"
          >
            {invite.isPending ? 'Sending…' : 'Send invitation'}
          </button>
        </form>
        {free === 0 && (
          <p className="mt-2 text-sm text-slate-600">
            {addOns.length > 0 ? 'Every seat is taken. Add seats below or remove someone.' : 'Every seat is taken. Remove someone to free a seat.'}
          </p>
        )}
        {invite.isSuccess && <p role="status" className="mt-2 text-sm text-green-800">Invitation sent. The link works for 7 days.</p>}
        <FormError error={invite.error} />
        <FormError error={revoke.error ?? remove.error} />
        <MemberList state={state} onRemove={(id) => remove.mutate(id)} busy={remove.isPending} />
        {state.invites.length > 0 && (
          <>
            <h3 className="mt-6 font-semibold">Pending invitations</h3>
            <ul className="mt-2 divide-y divide-slate-100">
              {state.invites.map((i) => (
                <li key={i.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                  <span>
                    {i.email} <span className="text-sm text-slate-500">· expires {longDate(i.expiresAt)}</span>
                  </span>
                  <button
                    type="button"
                    onClick={() => revoke.mutate(i.id)}
                    disabled={revoke.isPending}
                    className="text-sm font-semibold text-red-700 disabled:opacity-60"
                    aria-label={`Revoke invitation to ${i.email}`}
                  >
                    Revoke
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
      <SeatAddOns addOns={addOns} />
    </div>
  )
}

function MemberList({ state, onRemove, busy }: { state: TeamState; onRemove: (id: string) => void; busy: boolean }) {
  if (state.members.length === 0) return null
  return (
    <>
      <h3 className="mt-6 font-semibold">Members</h3>
      <ul className="mt-2 divide-y divide-slate-100">
        {state.members.map((m) => (
          <li key={m.userId} className="flex flex-wrap items-center justify-between gap-2 py-2">
            <span>
              {m.displayName}{' '}
              <span className="text-sm text-slate-500">
                · joined {longDate(m.joinedAt)}
                {!m.active && ' · no seat covered'}
              </span>
            </span>
            <button
              type="button"
              onClick={() => {
                if (window.confirm(`Remove ${m.displayName}? Their shared benefits end at once.`)) onRemove(m.userId)
              }}
              disabled={busy}
              className="text-sm font-semibold text-red-700 disabled:opacity-60"
              aria-label={`Remove ${m.displayName}`}
            >
              Remove
            </button>
          </li>
        ))}
      </ul>
    </>
  )
}

/** Seat add-ons from the billing catalog; prices are never in code. */
function SeatAddOns({ addOns }: { addOns: BillingProduct[] }) {
  const checkout = useCheckout()
  if (addOns.length === 0) return null
  return (
    <section aria-labelledby="seats-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 id="seats-heading" className="text-xl font-bold">Add seats</h2>
      <ul className="mt-3 divide-y divide-slate-100">
        {addOns.map((p) => (
          <li key={p.key} className="flex flex-wrap items-center justify-between gap-2 py-2">
            <span>
              {p.name} <span className="text-sm text-slate-500">· {seatsOf(p.metadata)} {seatsOf(p.metadata) === 1 ? 'seat' : 'seats'}</span>
            </span>
            <button
              type="button"
              onClick={() => checkout.mutate({ productKey: p.key, returnPath: '/account/team' })}
              disabled={checkout.isPending}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
            >
              {formatMoney(p.amountCents, p.currency.toUpperCase())} {intervalLabel(p)}
            </button>
          </li>
        ))}
      </ul>
      <FormError error={checkout.error} />
    </section>
  )
}
