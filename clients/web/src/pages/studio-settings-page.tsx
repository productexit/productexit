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
  if (!me.data) {
    return <p role="alert" className="text-red-700">{me.error instanceof Error ? me.error.message : 'Could not load your account.'}</p>
  }
  if (!settings.data) {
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
  const currencySettings = usePublicSettings()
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
        Choose which emails you get. Every email also has an unsubscribe link, and everything shows in the
        bell at the top of the page either way.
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
            label="Deal progress"
            detail="Agreements to sign, funding, handover steps, inspection and completion."
          />
          <Preference
            checked={draft.notifyMessages}
            onChange={() => toggle('notifyMessages')}
            label="Messages"
            detail="One email when you have unread messages, about 10 minutes after the first. Skipped if you read them first."
          />
          <Preference
            checked={draft.notifyWatchlist}
            onChange={() => toggle('notifyWatchlist')}
            label="Watchlist and saved searches"
            detail="Changes to listings you watch (at most one email an hour) and new listings that match your saved searches."
          />
          <Preference
            checked={draft.notifyReports}
            onChange={() => toggle('notifyReports')}
            label="Listing reports and reminders"
            detail="On Mondays, how each published listing did: views, watchers, inquiries and offers, and a tip. Also one reminder if you leave a draft unfinished."
          />
          <Preference
            checked={draft.notifyDigest}
            onChange={() => toggle('notifyDigest')}
            label="Weekly digest"
            detail="On Mondays, the best new listings, recent sales and one guide."
          />
          <Preference
            checked={draft.notifyMarketing}
            onChange={() => toggle('notifyMarketing')}
            label="Product updates"
            detail="News about new Product Exit features. Off unless you turn it on."
          />
        </ul>
        <label className="mt-4 block text-sm font-medium text-slate-700">
          Time zone for saved-search digests (sent at 09:00)
          <select
            value={draft.timezone}
            onChange={(e) => {
              setSaved(false)
              setDraft({ ...draft, timezone: e.target.value })
            }}
            className="mt-1 block w-full max-w-sm rounded-md border border-slate-300 px-3 py-2 text-slate-900"
          >
            {timezoneOptions(draft.timezone).map((tz) => (
              <option key={tz} value={tz}>{tz}</option>
            ))}
          </select>
        </label>
        <label className="mt-4 block text-sm font-medium text-slate-700">
          Show prices in
          <select
            value={draft.displayCurrency}
            onChange={(e) => {
              setSaved(false)
              setDraft({ ...draft, displayCurrency: e.target.value })
            }}
            className="mt-1 block w-full max-w-sm rounded-md border border-slate-300 px-3 py-2 text-slate-900"
          >
            <option value="">Automatic (from your browser)</option>
            {(currencySettings.data?.supportedCurrencies ?? []).map((c) => (
              <option key={c} value={c}>{c}</option>
            ))}
          </select>
          <span className="mt-1 block text-xs font-normal text-slate-500">Other prices are converted at the day's reference rate and marked approximate.</span>
        </label>
        <p className="mt-4 rounded-xl bg-slate-50 px-4 py-3 text-sm text-slate-700">
          <span className="font-semibold">Always sent:</span> your offer being accepted, an auction you won or
          sold, deal cancellations, refunds and disputes, and NDA decisions. These need you to act or tell you
          something you must know, so they ignore the choices above.
        </p>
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

function timezoneOptions(current: string): string[] {
  const zones = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  return zones.includes(current) ? zones : [current, ...zones]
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
    <section id="payouts" aria-labelledby="payouts-heading" className={cardClass}>
      <h2 id="payouts-heading" className="text-2xl font-bold tracking-tight">Payouts</h2>
      <p className="mt-3 max-w-2xl text-slate-600">
        Sale proceeds are disbursed by Escrow.com. After a deal is funded, you and the buyer complete payment,
        handover, and acceptance on Escrow.com; Product Exit is the broker and does not hold the funds.
        {fee ? <> A {fee} success fee applies on a closed deal.</> : null}
      </p>
    </section>
  )
}
