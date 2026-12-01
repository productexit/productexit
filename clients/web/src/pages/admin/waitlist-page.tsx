import { FormError } from '../../components/form'
import { useExportWaitlist, useSetWaitlistMode, useWaitlistStatus } from '../../features/waitlist/api'

/** Admin: the launch waitlist toggle, signup count and CSV export. */
export function AdminWaitlistPage() {
  const status = useWaitlistStatus()
  const setMode = useSetWaitlistMode()
  const exportCsv = useExportWaitlist()
  const enabled = status.data?.enabled ?? false

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Waitlist</h2>
      <p className="mt-1 text-slate-600">
        While waitlist mode is on, the home page and marketplace ask visitors to join the waitlist. Listings, sign-in,
        sign-up and this admin area keep working.
      </p>
      {status.isPending && <p className="mt-6 text-slate-500">Loading…</p>}
      {status.isError && <FormError error={status.error} />}
      {status.data && (
        <div className="mt-6 space-y-6 rounded-xl border border-slate-200 bg-white p-5">
          <label className="flex items-center gap-3 font-medium">
            <input
              type="checkbox"
              checked={enabled}
              disabled={setMode.isPending}
              onChange={(e) => setMode.mutate(e.target.checked)}
              className="size-5"
            />
            Waitlist mode
          </label>
          <p className="text-sm text-slate-600">
            {status.data.count} {status.data.count === 1 ? 'person has' : 'people have'} joined.
          </p>
          <button
            type="button"
            onClick={() => exportCsv.mutate()}
            disabled={exportCsv.isPending || status.data.count === 0}
            className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
          >
            Export CSV
          </button>
          <FormError error={setMode.error} />
          <FormError error={exportCsv.error} />
        </div>
      )}
    </div>
  )
}
