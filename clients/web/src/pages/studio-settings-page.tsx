import { useId, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { FormError } from '../components/form'
import { useMe } from '../features/auth/api'
import {
  useAccountSettings,
  useUpdateAccountSettings,
  type AccountSettings,
} from '../features/account/api'
import { profileName } from '../features/profile/api'
import { formatBps, usePublicSettings } from '../features/platform/api'

const cardClass = 'mt-8 rounded-2xl border border-slate-200 bg-white p-7'

/** Studio → Settings: notification preferences and payout terms. */
export function StudioSettingsPage() {
  const me = useMe()
  const settings = useAccountSettings()

  if (me.isPending || settings.isPending) {
    return <p className="text-slate-500 animate-loading">Loading your settings…</p>
  }
  if (me.isError || !me.data) {
    return <p role="alert" className="text-red-700">{me.error instanceof Error ? me.error.message : 'Could not load your account.'}</p>
  }
  if (settings.isError || !settings.data) {
    return <p role="alert" className="text-red-700">{settings.error instanceof Error ? settings.error.message : 'Could not load your settings.'}</p>
  }

  const user = me.data
  return (
    <div>
      <h1 className="font-display text-5xl">Settings</h1>
      <p className="mt-2 text-lg text-slate-600">The emails we send you, and how you get paid.</p>

      <section aria-labelledby="account-heading" className={cardClass}>
        <h2 id="account-heading" className="text-2xl font-bold tracking-tight">Account</h2>
        <p className="mt-3 text-lg font-semibold">{profileName(user)}</p>
        <p className="text-slate-600">{user.email}</p>
        <p className="mt-3 text-slate-600">
          Name, photo, and email live on your{' '}
          <Link to="/profile" className="font-semibold text-brand-600 hover:text-brand-800">profile</Link>.{' '}
          <Link to="/profile?tab=password" className="font-semibold text-brand-600 hover:text-brand-800">
            Change your password
          </Link>{' '}
          there too.
        </p>
      </section>

      <NotificationsForm settings={settings.data} />
      <PayoutsCard />
    </div>
  )
}

function NotificationsForm({ settings }: { settings: AccountSettings }) {
  const update = useUpdateAccountSettings()
  const [draft, setDraft] = useState(settings)
  const [saved, setSaved] = useState(false)

  function toggle(key: keyof AccountSettings) {
    setSaved(false)
    setDraft({ ...draft, [key]: !draft[key] })
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSaved(false)
    update.mutate(draft, { onSuccess: () => setSaved(true) })
  }

  return (
    <section aria-labelledby="notifications-heading" className={cardClass}>
      <h2 id="notifications-heading" className="text-2xl font-bold tracking-tight">Email notifications</h2>
      <p className="mt-2 text-slate-600">
        Your choices are saved. Email delivery starts when notifications are turned on.
      </p>
      <form onSubmit={onSubmit} className="mt-4">
        <ul className="divide-y divide-slate-200">
          <Preference
            checked={draft.notifyOffers}
            onChange={() => toggle('notifyOffers')}
            label="Offers"
            detail="When a buyer makes an offer on one of your listings."
          />
          <Preference
            checked={draft.notifyBids}
            onChange={() => toggle('notifyBids')}
            label="Bids"
            detail="When someone bids on one of your auctions."
          />
          <Preference
            checked={draft.notifyDeals}
            onChange={() => toggle('notifyDeals')}
            label="Deal room"
            detail="Messages, signatures, and handover updates on your deals."
          />
        </ul>
        <FormError error={update.error} />
        <div className="mt-4 flex items-center gap-3">
          <button
            type="submit"
            disabled={update.isPending}
            className="rounded-lg bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
          >
            {update.isPending ? 'Saving…' : 'Save notifications'}
          </button>
          {saved && <p role="status" className="text-sm font-medium text-emerald-700">Saved.</p>}
        </div>
      </form>
    </section>
  )
}

function Preference({
  checked,
  onChange,
  label,
  detail,
}: {
  checked: boolean
  onChange: () => void
  label: string
  detail: string
}) {
  const detailId = useId()
  const inputId = useId()
  return (
    <li className="flex gap-3 py-4">
      <input
        id={inputId}
        type="checkbox"
        checked={checked}
        onChange={onChange}
        aria-describedby={detailId}
        className="mt-1 size-4 accent-brand-700"
      />
      <div>
        <label htmlFor={inputId} className="font-semibold">{label}</label>
        <p id={detailId} className="text-sm text-slate-600">{detail}</p>
      </div>
    </li>
  )
}

function PayoutsCard() {
  const settings = usePublicSettings()
  const fee = settings.data ? formatBps(settings.data.successFeeBps, 'en-US') : null
  return (
    <section aria-labelledby="payouts-heading" className={cardClass}>
      <div className="flex items-center gap-3">
        <h2 id="payouts-heading" className="text-2xl font-bold tracking-tight">Payouts</h2>
        <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-sm font-semibold text-slate-500">Soon</span>
      </div>
      <p className="mt-3 max-w-2xl text-slate-600">
        Sale proceeds will go to a Stripe account in your name. Connecting that account is coming soon.
        {fee ? <> The platform keeps a {fee} success fee on a closed deal.</> : null}
      </p>
    </section>
  )
}
