import { useRef, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import {
  useAdminUser,
  useClearEmailSuppression,
  useReinstateUser,
  useSetPlatformRole,
  useSetReferralReward,
  useSetSuccessFeeWaiver,
  useSuspendUser,
  type AdminUserDetail,
  type SuspensionResult,
} from '../../features/admin/api'
import { auditLabel, roleLabel } from '../../features/admin/labels'
import { useAuth } from '../../features/auth/auth-context'
import { activityTime, longDate, percentFromBps } from '../../lib/format'
import { platformRoleSchema } from '../../lib/schemas'

/** One account: who they are, what they've done, and the controls to suspend or change role. */
export function AdminUserPage() {
  const { userId = '' } = useParams()
  const query = useAdminUser(userId)

  return (
    <div>
      <p><Link to="/admin/users" className="text-sm font-semibold text-brand-700 hover:text-brand-900">← Accounts</Link></p>
      {query.isPending ? (
        <p className="mt-4 text-slate-500 animate-loading">Loading account…</p>
      ) : query.isError ? (
        <p role="alert" className="mt-4 text-red-700">{query.error.message}</p>
      ) : (
        <Detail user={query.data} />
      )}
    </div>
  )
}

function Detail({ user }: { user: AdminUserDetail }) {
  const auth = useAuth()
  const isSelf = auth.status === 'authenticated' && auth.user.id === user.id
  const [notice, setNotice] = useState<SuspensionResult | null>(null)

  return (
    <div className="mt-3 space-y-6">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">
          {user.displayName}
          {user.suspendedAt && (
            <span className="ml-3 rounded-full bg-red-50 px-3 py-1 align-middle text-sm font-semibold text-red-700">Suspended</span>
          )}
          {user.emailSuppressedAt && (
            <span className="ml-3 rounded-full bg-amber-50 px-3 py-1 align-middle text-sm font-semibold text-amber-900">Email suppressed</span>
          )}
        </h2>
        <p className="text-slate-600">{user.email}</p>
      </header>

      {notice && <EmailNotice result={notice} />}

      {user.suspendedAt && (
        <section className="rounded-2xl border border-red-200 bg-red-50 p-5" aria-label="Suspension">
          <p className="font-semibold text-red-900">Suspended {longDate(user.suspendedAt)}</p>
          <p className="mt-1 whitespace-pre-wrap text-red-900">{user.suspensionReason}</p>
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="account-heading">
        <h3 id="account-heading" className="text-xl font-bold">Account</h3>
        <dl className="mt-3 grid gap-x-8 gap-y-3 sm:grid-cols-2">
          <Fact label="Account id" value={user.id} mono />
          <Fact label="Joined" value={longDate(user.createdAt)} />
          <Fact label="Last signed in" value={user.lastSignInAt ? activityTime(user.lastSignInAt) : 'Never'} />
          <Fact label="Identity" value={user.kycStatus === 'verified' ? 'Verified' : user.kycStatus} />
          <Fact label="Background check" value={user.backgroundCheckStatus} />
          <Fact label="Listings" value={String(user.listingCount)} />
          <Fact label="Offers made" value={String(user.offersMade)} />
          <Fact label="Deals" value={`${user.dealsAsBuyer} as buyer, ${user.dealsAsSeller} as seller`} />
        </dl>
      </section>

      <RoleCard user={user} isSelf={isSelf} />
      <SuccessFeeCard user={user} />
      <ReferralRewardCard key={user.id} user={user} />
      <SuppressionCard user={user} />
      <SuspendCard user={user} isSelf={isSelf} onResult={setNotice} />

      <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="activity-heading">
        <h3 id="activity-heading" className="text-xl font-bold">Admin activity</h3>
        <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
          <Link to={`/admin/audit?entity=user&entityId=${user.id}`} className="font-semibold text-brand-700 hover:text-brand-900">
            Search the audit log
          </Link>
          <Link to={`/admin/audit?actorId=${user.id}`} className="font-semibold text-brand-700 hover:text-brand-900">
            Actions by this person
          </Link>
        </p>
        {user.activity.length === 0 ? (
          <p className="mt-2 text-slate-600">Nothing yet.</p>
        ) : (
          <ul className="mt-3 divide-y divide-slate-100">
            {user.activity.map((entry) => (
              <li key={entry.id} className="py-2.5">
                <p>
                  <span className="font-medium">{auditLabel(entry.action)}</span>
                  <span className="text-slate-500"> · {entry.actorName} · {activityTime(entry.createdAt)}</span>
                </p>
                <Detailing data={entry.data} />
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  )
}

function suppressionReason(reason: 'hard_bounce' | 'complaint'): string {
  switch (reason) {
    case 'hard_bounce':
      return 'a hard bounce'
    case 'complaint':
      return 'a spam complaint'
    default: {
      const exhaustive: never = reason
      return exhaustive
    }
  }
}

function SuppressionCard({ user }: { user: AdminUserDetail }) {
  const clear = useClearEmailSuppression()
  if (!user.emailSuppressedAt) return null
  const why = user.emailSuppressedReason ? suppressionReason(user.emailSuppressedReason) : 'a hard bounce or spam complaint'
  return (
    <section className="rounded-2xl border border-amber-200 bg-amber-50 p-6" aria-labelledby="suppression-heading">
      <h3 id="suppression-heading" className="text-xl font-bold text-amber-950">Email suppressed</h3>
      <p className="mt-1 text-amber-950">
        Resend reported {why} on {longDate(user.emailSuppressedAt)}. Outbox mail, the newsletter and other notices are not sent.
        Password reset, address confirmation and suspension notices still go out.
      </p>
      <button
        type="button"
        disabled={clear.isPending}
        onClick={() => clear.mutate(user.id)}
        className="press mt-3 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
      >
        {clear.isPending ? 'Clearing…' : 'Clear suppression'}
      </button>
      <div className="mt-2"><FormError error={clear.error} /></div>
    </section>
  )
}

function SuccessFeeCard({ user }: { user: AdminUserDetail }) {
  const save = useSetSuccessFeeWaiver()
  const waived = user.successFeeWaived
  const standard = percentFromBps(user.successFeeBps)
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="success-fee-heading">
      <h3 id="success-fee-heading" className="text-xl font-bold">Success fee</h3>
      <p className="mt-1 text-slate-600">
        {waived
          ? <>The success fee is <strong>waived</strong>: deals on their listings carry no Product Exit fee on Escrow.com.</>
          : <>Pays the standard {standard} success fee when they sell.</>}
        {' '}A change applies to deals opened from now on. Deals already open keep their fee.
      </p>
      <button
        type="button"
        aria-disabled={save.isPending || undefined}
        onClick={() => {
          // The button stays in place (only its label changes), so focus stays on it.
          if (!save.isPending) save.mutate({ userId: user.id, waived: !waived })
        }}
        className="press mt-3 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-60"
      >
        {save.isPending ? 'Saving…' : waived ? `Charge the ${standard} fee again` : 'Waive the success fee'}
      </button>
      <div className="mt-2"><FormError error={save.error} /></div>
    </section>
  )
}

function shareLabel(bps: unknown): string {
  return typeof bps === 'number' ? percentFromBps(bps) : 'default'
}

/** Percent typed by an admin (up to two decimals) as basis points, or null when it isn't one. */
function bpsFromPercent(raw: string): number | null {
  const text = raw.trim()
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(text)) return null
  const [whole, frac = ''] = text.split('.')
  const bps = Number(whole) * 100 + Number(frac.padEnd(2, '0'))
  return bps <= 10_000 ? bps : null
}

function ReferralRewardCard({ user }: { user: AdminUserDetail }) {
  const save = useSetReferralReward()
  const current = user.referralRewardBps
  const [value, setValue] = useState(current === null ? '' : String(current / 100))
  const [invalid, setInvalid] = useState(false)
  const input = useRef<HTMLInputElement>(null)

  function submit(rewardBps: number | null) {
    save.mutate(
      { userId: user.id, rewardBps },
      {
        onSuccess: (updated) => {
          setValue(updated.referralRewardBps === null ? '' : String(updated.referralRewardBps / 100))
          // "Use the standard share" goes away once it has worked, so keep focus in the form.
          input.current?.focus()
        },
      },
    )
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (save.isPending) return
    const bps = bpsFromPercent(value)
    if (bps === null) {
      setInvalid(true)
      return
    }
    setInvalid(false)
    submit(bps)
  }

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="referral-heading">
      <h3 id="referral-heading" className="text-xl font-bold">Referral share</h3>
      <p className="mt-1 text-slate-600">
        {current === null
          ? <>Earns the standard {percentFromBps(user.referralDefaultBps)} of the success fee on sales by sellers they refer.</>
          : <>Earns a negotiated <strong>{percentFromBps(current)}</strong> of the success fee (standard is {percentFromBps(user.referralDefaultBps)}).</>}
        {' '}A change applies to rewards earned from now on. Rewards already earned keep their amount.
      </p>
      <form onSubmit={onSubmit} className="mt-3 flex flex-wrap items-end gap-3">
        <label className="block text-sm font-medium text-slate-700">
          Share of the success fee (%)
          <input
            ref={input}
            type="text"
            inputMode="decimal"
            value={value}
            placeholder={String(user.referralDefaultBps / 100)}
            onChange={(e) => setValue(e.target.value)}
            aria-invalid={invalid || undefined}
            aria-describedby={invalid ? 'referral-share-error' : undefined}
            className="mt-1 block w-32 rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </label>
        <button
          type="submit"
          aria-disabled={save.isPending || undefined}
          className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft aria-disabled:opacity-60"
        >
          {save.isPending ? 'Saving…' : 'Save share'}
        </button>
        {current !== null && (
          <button
            type="button"
            aria-disabled={save.isPending || undefined}
            onClick={() => {
              if (!save.isPending) submit(null)
            }}
            className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100 aria-disabled:opacity-60"
          >
            Use the standard share
          </button>
        )}
      </form>
      {invalid && (
        <p id="referral-share-error" role="alert" className="mt-2 text-sm text-red-700">
          Enter a percentage from 0 to 100, with up to two decimals.
        </p>
      )}
      <div className="mt-2"><FormError error={save.error} /></div>
    </section>
  )
}

function Detailing({ data }: { data: Record<string, unknown> }) {
  const lines: string[] = []
  if (data.reason === 'hard_bounce') lines.push('Hard bounce')
  else if (data.reason === 'complaint') lines.push('Spam complaint')
  else if (typeof data.reason === 'string') lines.push(data.reason)
  if (typeof data.from === 'string' && typeof data.to === 'string') lines.push(`${data.from} → ${data.to}`)
  if (typeof data.waived === 'boolean') lines.push(data.waived ? 'Success fee waived' : 'Success fee restored')
  if ('toBps' in data) lines.push(`${shareLabel(data.fromBps)} → ${shareLabel(data.toBps)}`)
  if (data.sent === false && typeof data.error === 'string') lines.push(data.error)
  if (data.sent === true) lines.push('Delivered to the mail server')
  if (lines.length === 0) return null
  return <p className="text-sm whitespace-pre-wrap text-slate-600">{lines.join('\n')}</p>
}

function Fact({ label, value, mono = false }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <dt className="text-sm text-slate-500">{label}</dt>
      <dd className={mono ? 'font-mono text-sm break-all' : ''}>{value}</dd>
    </div>
  )
}

function EmailNotice({ result }: { result: SuspensionResult }) {
  return result.emailSent ? (
    <p role="status" className="rounded-xl bg-green-50 px-4 py-3 text-green-900">
      Done. {result.user.displayName} was emailed.
    </p>
  ) : (
    <p role="alert" className="rounded-xl bg-amber-50 px-4 py-3 text-amber-900">
      Done, but {result.user.displayName} was not emailed. {result.emailError}
    </p>
  )
}

function RoleCard({ user, isSelf }: { user: AdminUserDetail; isSelf: boolean }) {
  const auth = useAuth()
  const setRole = useSetPlatformRole()
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="role-heading">
      <h3 id="role-heading" className="text-xl font-bold">Role</h3>
      <p className="mt-1 text-slate-600">Admin opens this portal. Support is for staff who don't grant roles.</p>
      <label htmlFor="role-select" className="sr-only">Role for {user.displayName}</label>
      <select
        id="role-select"
        value={user.platformRole}
        disabled={setRole.isPending}
        onChange={(e) =>
          setRole.mutate(
            { userId: user.id, platformRole: platformRoleSchema.parse(e.target.value) },
            {
              onSuccess: (updated) => {
                if (auth.status === 'authenticated' && auth.user.id === updated.id) {
                  auth.setUser({ ...auth.user, platformRole: updated.platformRole })
                }
              },
            },
          )
        }
        className="mt-3 rounded-lg border border-slate-300 bg-white px-3 py-2 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none disabled:opacity-60"
      >
        {platformRoleSchema.options.map((r) => (
          <option key={r} value={r}>{roleLabel(r)}</option>
        ))}
      </select>
      {isSelf && <p className="mt-2 text-sm text-slate-500">This is your own account.</p>}
      <div className="mt-2"><FormError error={setRole.error} /></div>
    </section>
  )
}

function SuspendCard({ user, isSelf, onResult }: { user: AdminUserDetail; isSelf: boolean; onResult: (r: SuspensionResult) => void }) {
  const [open, setOpen] = useState(false)
  const reinstate = useReinstateUser()

  if (isSelf) return null
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-labelledby="suspend-heading">
      <h3 id="suspend-heading" className="text-xl font-bold">{user.suspendedAt ? 'Reinstate' : 'Suspend'}</h3>
      {user.suspendedAt ? (
        <>
          <p className="mt-1 text-slate-600">Lets them sign in again and emails them that the suspension is lifted.</p>
          <button
            type="button"
            disabled={reinstate.isPending}
            onClick={() => reinstate.mutate(user.id, { onSuccess: onResult })}
            className="press mt-3 rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
          >
            {reinstate.isPending ? 'Reinstating…' : 'Reinstate account'}
          </button>
          <div className="mt-2"><FormError error={reinstate.error} /></div>
        </>
      ) : user.platformRole === 'admin' ? (
        <p className="mt-1 text-slate-600">Remove this person's admin role before suspending them.</p>
      ) : (
        <>
          <p className="mt-1 text-slate-600">
            Signs them out everywhere and blocks sign-in. They get an email with the reason you give.
          </p>
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="press mt-3 rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800"
          >
            Suspend account…
          </button>
        </>
      )}
      {open && <SuspendDialog user={user} onClose={() => setOpen(false)} onResult={onResult} />}
    </section>
  )
}

function SuspendDialog({ user, onClose, onResult }: { user: AdminUserDetail; onClose: () => void; onResult: (r: SuspensionResult) => void }) {
  const [reason, setReason] = useState('')
  const suspend = useSuspendUser()

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    suspend.mutate(
      { userId: user.id, reason: reason.trim() },
      {
        onSuccess: (result) => {
          onResult(result)
          onClose()
        },
      },
    )
  }

  return (
    <Dialog title={`Suspend ${user.displayName}`} onClose={onClose}>
      <form onSubmit={onSubmit} className="mt-4 space-y-4">
        <label className="block text-sm font-medium text-slate-700">
          Reason (sent to {user.email})
          <textarea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            rows={5}
            maxLength={1000}
            required
            className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </label>
        <p className="text-sm text-slate-500">The person sees this word for word, in the email and when they try to sign in.</p>
        <FormError error={suspend.error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
          <button
            type="submit"
            disabled={suspend.isPending || reason.trim() === ''}
            className="press rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 disabled:opacity-60"
          >
            {suspend.isPending ? 'Suspending…' : 'Suspend and email'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
