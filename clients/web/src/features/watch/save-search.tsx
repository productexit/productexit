import { useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Dialog } from '../../components/dialog'
import { FormError } from '../../components/form'
import { useAuth } from '../auth/auth-context'
import type { MarketplaceFilters } from '../marketplace/filters'
import { alertFrequencySchema, frequencyLabel, useSaveSearch, type AlertFrequency } from './api'
import { defaultSearchName, toSavedQuery } from './search-query'

/** "Save search": keeps the current filters and emails when a new listing matches. */
export function SaveSearchButton({ filters, label = 'Save search', className }: { filters: MarketplaceFilters; label?: string; className?: string }) {
  const auth = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [open, setOpen] = useState(false)

  return (
    <>
      <button
        type="button"
        onClick={() => (auth.status === 'authenticated' ? setOpen(true) : void navigate('/login', { state: { from: location.pathname + location.search } }))}
        className={className ?? 'rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-medium hover:border-slate-400'}
      >
        {label}
      </button>
      {open && <SaveDialog filters={filters} onClose={() => setOpen(false)} />}
    </>
  )
}

function SaveDialog({ filters, onClose }: { filters: MarketplaceFilters; onClose: () => void }) {
  const save = useSaveSearch()
  const [name, setName] = useState(() => defaultSearchName(filters))
  const [frequency, setFrequency] = useState<AlertFrequency>('daily')

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    save.mutate({ name: name.trim(), query: toSavedQuery(filters), alertFrequency: frequency })
  }

  return (
    <Dialog title="Save this search" onClose={onClose}>
      {save.isSuccess ? (
        <div>
          <p role="status" className="text-slate-700">Saved. We'll tell you when a new listing matches.</p>
          <div className="mt-4 flex gap-3">
            <Link to="/account/saved-searches" className="rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft">Your saved searches</Link>
            <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Close</button>
          </div>
        </div>
      ) : (
        <form onSubmit={onSubmit} className="space-y-4">
          <label className="block text-sm font-medium text-slate-700">
            Name
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
          </label>
          <label className="block text-sm font-medium text-slate-700">
            Email me
            <select
              value={frequency}
              onChange={(e) => {
                const f = alertFrequencySchema.safeParse(e.target.value)
                if (f.success) setFrequency(f.data)
              }}
              className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2"
            >
              {alertFrequencySchema.options.map((f) => (
                <option key={f} value={f}>{frequencyLabel[f]}</option>
              ))}
            </select>
          </label>
          <FormError error={save.error} />
          <div className="flex justify-end gap-2">
            <button type="button" onClick={onClose} className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100">Cancel</button>
            <button type="submit" disabled={save.isPending || name.trim() === ''} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">
              {save.isPending ? 'Saving…' : 'Save search'}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}
