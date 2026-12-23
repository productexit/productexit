import { useState } from 'react'
import { Link } from 'react-router'
import { EmptyState } from '../components/empty-state'
import { FormError } from '../components/form'
import { writeFilters } from '../features/marketplace/filters'
import {
  alertFrequencySchema,
  frequencyLabel,
  useDeleteSavedSearch,
  useSavedSearches,
  useUpdateSavedSearch,
  type SavedSearch,
} from '../features/watch/api'
import { fromSavedQuery } from '../features/watch/search-query'
import { usePublicSettings } from '../features/platform/api'
import { activityTime } from '../lib/format'

/** Rename, re-time, open or delete saved searches. */
export function SavedSearchesPage() {
  const searches = useSavedSearches()
  const settings = usePublicSettings()
  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-4xl">Saved searches</h1>
      <p className="mt-2 text-slate-600">Save the filters you use on the marketplace and we'll email you when a new listing matches.
        {settings.data && ` The free plan keeps ${settings.data.freeSavedSearchLimit} with daily or weekly alerts.`}{' '}
        <Link to="/pricing" className="font-semibold text-brand-700 hover:underline">Compare plans</Link>
      </p>
      <div className="mt-8" aria-live="polite">
        {searches.isPending ? (
          <p className="text-slate-500 animate-loading">Loading…</p>
        ) : searches.isLoadingError ? (
          <p role="alert" className="text-red-700">{searches.error.message}</p>
        ) : searches.data.length === 0 ? (
          <EmptyState title="No saved searches yet" headingLevel={2} actions={[{ to: '/', label: 'Search the marketplace' }]}>
            <p>Filter the marketplace by category, price or metrics, then choose “Save search”. We'll email you when a new listing matches.</p>
          </EmptyState>
        ) : (
          <ul className="space-y-4">
            {searches.data.map((s) => <Row key={s.id} search={s} />)}
          </ul>
        )}
      </div>
    </div>
  )
}

function Row({ search }: { search: SavedSearch }) {
  const update = useUpdateSavedSearch()
  const remove = useDeleteSavedSearch()
  const [name, setName] = useState(search.name)
  const open = `/?${writeFilters(fromSavedQuery(search.query)).toString()}`

  return (
    <li className="rounded-2xl border border-slate-200 bg-white p-5">
      <div className="flex flex-wrap items-end gap-3">
        <label className="min-w-48 flex-1 text-sm font-medium text-slate-700">
          Name
          <input
            value={name}
            maxLength={100}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => {
              const trimmed = name.trim()
              if (trimmed && trimmed !== search.name) update.mutate({ id: search.id, name: trimmed })
            }}
            className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900"
          />
        </label>
        <label className="text-sm font-medium text-slate-700">
          Alerts
          <select
            value={search.alertFrequency}
            onChange={(e) => {
              const f = alertFrequencySchema.safeParse(e.target.value)
              if (f.success) update.mutate({ id: search.id, alertFrequency: f.data })
            }}
            className="mt-1 block rounded-md border border-slate-300 px-3 py-2 text-slate-900"
          >
            {alertFrequencySchema.options.map((f) => (
              <option key={f} value={f}>{frequencyLabel[f]}</option>
            ))}
          </select>
        </label>
      </div>
      {search.paused && (
        <p className="mt-3 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-800">
          Paused: this search is over the free limit, so it sends no alerts. <Link to="/pricing" className="font-semibold underline">Upgrade to Pro</Link> or delete an older one.
        </p>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-4 text-sm">
        <Link to={open} className="font-semibold text-brand-700 hover:underline">Open search</Link>
        <button type="button" disabled={remove.isPending} onClick={() => remove.mutate(search.id)} className="font-semibold text-red-700 hover:underline">Delete</button>
        <span className="text-slate-500">{search.lastAlertedAt ? `Last alert ${activityTime(search.lastAlertedAt)}` : 'No alerts sent yet'}</span>
      </div>
      <div className="mt-2"><FormError error={update.error ?? remove.error} /></div>
    </li>
  )
}
