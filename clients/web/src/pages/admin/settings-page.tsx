import { useState, type FormEvent } from 'react'
import { useChannelListingsSetting, useSetChannelListings } from '../../features/admin/channel-reviews-api'
import { ApiError } from '../../lib/api'
import { formatMoney } from '../../lib/money'
import { parseThresholdDollars, useIdentityThreshold, useSetIdentityThreshold, type IdentityThreshold } from '../../features/admin/settings-api'

/** Admin: platform settings that change how buyers are treated and what can be listed. */
export function AdminSettingsPage() {
  const threshold = useIdentityThreshold()
  return (
    <div className="space-y-8">
      <header>
        <h2 className="text-3xl font-bold tracking-tight">Settings</h2>
        <p className="mt-2 max-w-3xl text-slate-600">Platform rules. Every change is written to the audit log.</p>
      </header>
      {threshold.isPending ? (
        <p className="text-slate-500" aria-busy="true">Loading…</p>
      ) : threshold.isError ? (
        <p role="alert" className="text-red-700">{threshold.error.message}</p>
      ) : (
        <ThresholdForm key={threshold.data.amountCents} current={threshold.data} />
      )}
      <ChannelListings />
    </div>
  )
}

/** Whether YouTube channels can be listed. */
function ChannelListings() {
  const setting = useChannelListingsSetting()
  const save = useSetChannelListings()
  const enabled = setting.data?.enabled ?? false
  return (
    <section aria-labelledby="channel-listings-heading" className="max-w-2xl space-y-3 rounded-2xl border border-slate-200 bg-white p-6">
      <h3 id="channel-listings-heading" className="text-lg font-bold">YouTube channel listings</h3>
      <p className="text-sm text-slate-600">
        When on, sellers can list YouTube channels, and staff review their revenue exports. Turning it off refuses new channels and
        publishing. Channels that are already live stay live.
      </p>
      {setting.isPending ? (
        <p className="text-sm text-slate-500" aria-busy="true">Loading…</p>
      ) : setting.isError ? (
        <p role="alert" className="text-sm text-red-700">{setting.error.message}</p>
      ) : (
        <>
          <p role="status" className="text-sm">Current: <strong>{enabled ? 'On' : 'Off'}</strong></p>
          <button
            type="button"
            aria-disabled={save.isPending}
            onClick={() => {
              if (!save.isPending) save.mutate(!enabled)
            }}
            className="rounded-lg bg-ink px-4 py-2 font-semibold text-white aria-disabled:opacity-50"
          >
            {save.isPending ? 'Saving…' : enabled ? 'Turn off channel listings' : 'Turn on channel listings'}
          </button>
        </>
      )}
      {save.error && <p role="alert" className="text-sm text-red-700">{save.error.message}</p>}
    </section>
  )
}

function ThresholdForm({ current }: { current: IdentityThreshold }) {
  const save = useSetIdentityThreshold()
  const [value, setValue] = useState(String(current.amountCents / 100))
  const [saved, setSaved] = useState(false)
  const parsed = parseThresholdDollars(value)
  const error = save.error instanceof ApiError ? save.error.message : save.error ? 'The setting could not be saved.' : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSaved(false)
    if ('error' in parsed) return
    save.mutate(parsed.cents, { onSuccess: () => setSaved(true) })
  }

  return (
    <form onSubmit={submit} noValidate className="max-w-2xl space-y-3 rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-lg font-bold">Identity check threshold</h3>
      <p className="text-sm text-slate-600">
        A bid, offer or accepted counter at or above this amount needs a verified identity. Other currencies are compared in USD.
        Enter 0 to turn the check off.
      </p>
      <p className="text-sm">
        Current: <strong>{current.amountCents === 0 ? 'Off' : formatMoney(current.amountCents, 'USD')}</strong>
      </p>
      <label className="block text-sm font-medium text-slate-700" htmlFor="identity-threshold">Threshold (USD)</label>
      <input
        id="identity-threshold"
        inputMode="numeric"
        value={value}
        onChange={(e) => { setValue(e.target.value); setSaved(false) }}
        aria-invalid={'error' in parsed ? true : undefined}
        className="w-48 rounded-lg border border-slate-300 px-3 py-2"
      />
      {'error' in parsed ? (
        <p role="alert" className="text-sm text-red-700">{parsed.error}</p>
      ) : (
        <p className="text-sm text-slate-500">{parsed.cents === 0 ? 'Identity check off' : formatMoney(parsed.cents, 'USD')}</p>
      )}
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      {saved && <p role="status" className="text-sm text-green-700">Saved.</p>}
      <button
        type="submit"
        disabled={save.isPending || 'error' in parsed}
        className="rounded-lg bg-ink px-4 py-2 font-semibold text-white disabled:opacity-50"
      >
        {save.isPending ? 'Saving…' : 'Save'}
      </button>
    </form>
  )
}
